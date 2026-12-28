package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

const archiveRecordLimit = 64 * vaultChunk
const archiveRecordFormat = "memodock.archive.v1"

var errArchiveRecord = errors.New("设备归档内容或附件不完整，请检查来源后重试")
var errArchiveSize = errors.New("单段归档超过512 MiB或单个附件超过200 MiB")
var errArchiveSecret = errors.New("内容含设备、项目或工作台凭据，请移除敏感内容后重试")

// 来源字段仅供备份和识别同一段记录。远端目录、平台编号、会话链接均不作为本机打开或续写的入口。
const archiveSourceTable = `CREATE TABLE IF NOT EXISTS device_archive_sources (
	conversation_id TEXT PRIMARY KEY REFERENCES conversations(id) ON DELETE CASCADE,
	record_id TEXT NOT NULL UNIQUE, origin TEXT NOT NULL, platform TEXT NOT NULL, external_id TEXT NOT NULL,
	project TEXT NOT NULL, cwd TEXT NOT NULL, url TEXT NOT NULL, received TEXT NOT NULL,
	received_title TEXT NOT NULL, received_tags TEXT NOT NULL, received_starred INTEGER NOT NULL);
	CREATE INDEX IF NOT EXISTS idx_device_archive_origin ON device_archive_sources(origin);
	CREATE TABLE IF NOT EXISTS device_archive_marks (
		project TEXT NOT NULL, stamp TEXT NOT NULL, source_stamp TEXT NOT NULL,
		PRIMARY KEY(project,stamp),
		FOREIGN KEY(project,stamp) REFERENCES relay_marks(project,stamp) ON DELETE CASCADE ON UPDATE CASCADE);
	CREATE INDEX IF NOT EXISTS idx_device_archive_mark_source ON device_archive_marks(project,source_stamp)`

type archiveRecord struct {
	Format, Origin, Platform, External, Project, Cwd, URL string
	Title, Model, Created, Updated                        string
	Manual, Starred                                       bool
	Tags                                                  []string
	Messages                                              []archiveMessage
	Refs                                                  []archiveReference
	Cursor                                                int
}

type archiveMessage struct {
	External, Role, Content, Thinking, At string
	Files                                 []archiveFile
}

type archiveFile struct{ Name, MIME, Source, Digest string }

type archiveReference struct {
	Seq                             int
	Type, Kind, Text, At, RetiredBy string
	Stamp                           string `json:",omitempty"`
}

type archiveBuffer struct{ bytes.Buffer }

func (b *archiveBuffer) Write(p []byte) (int, error) {
	if len(p) > archiveRecordLimit-b.Len() {
		return 0, errArchiveSize
	}
	return b.Buffer.Write(p)
}

type deviceSecrets [][]byte

// 手动传输和全库备份均检查实际外发的字节。仅取当前设备的授权值，不备份配置。
func (s *Store) deviceSecrets() (deviceSecrets, error) {
	var secrets [][]byte
	for _, file := range []string{"auth-token", "device-group.json", "device-sync.json"} {
		raw, e := os.ReadFile(filepath.Join(s.Dir, file))
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if file == "auth-token" {
			secrets = append(secrets, bytes.TrimSpace(raw))
		} else {
			var cfg struct {
				Token, Password string
				Key             []byte
			}
			if json.Unmarshal(raw, &cfg) != nil {
				return nil, errArchiveSecret
			}
			secrets = append(secrets, []byte(cfg.Token), cfg.Key,
				[]byte(base64.StdEncoding.EncodeToString(cfg.Key)), []byte(base64.RawURLEncoding.EncodeToString(cfg.Key)))
			if cfg.Password != "" {
				quoted, err := json.Marshal(cfg.Password)
				if err != nil {
					return nil, err
				}
				// 短密码可能就是普通单字或序号。只有完整正文或明确的凭据字段才按短密码处理。
				if len(cfg.Password) < 8 {
					secrets = append(secrets, []byte(`"content":`+string(quoted)), []byte(`"Content":`+string(quoted)), []byte(`"Thinking":`+string(quoted)),
						[]byte(`"Password":`+string(quoted)), []byte(`"password":`+string(quoted)),
						[]byte("password="+cfg.Password), []byte("密码："+cfg.Password), []byte("口令："+cfg.Password))
				} else {
					secrets = append(secrets, []byte(cfg.Password), quoted[1:len(quoted)-1])
				}
			}
		}
	}
	return secrets, nil
}

func (secrets deviceSecrets) check(data []byte) error {
	// 附件原件和来源字段不能通过替换字节脱敏。发现完整邀请时拒绝交付整段。
	if (bytes.Contains(data, []byte("MD1/")) || bytes.Contains(data, []byte("MD2/")) || bytes.Contains(data, []byte("MD3/")) || bytes.Contains(data, []byte("MD4/"))) &&
		memoryRE(deviceInvitePattern).Match(data) {
		return errArchiveSecret
	}
	if (bytes.Contains(data, []byte("mdw")) || bytes.Contains(data, []byte("mdp1."))) && memoryRE(memoCredentialPattern).Match(data) {
		return errArchiveSecret
	}
	for _, secret := range secrets {
		if len(secret) > 0 && bytes.Contains(data, secret) {
			return errArchiveSecret
		}
	}
	return nil
}

func (s *Store) archiveRecords(ctx context.Context, emit func(id string, data []byte) error) error {
	return s.walkArchiveRecords(ctx, func(id string, _ M, data []byte) error {
		return emit(id, data)
	}, nil)
}

func (s *Store) walkArchiveRecords(ctx context.Context, emit func(id string, source M, data []byte) error, progress func(int, int)) (err error) {
	if err = ctx.Err(); err != nil {
		return err
	}
	snap, err := OpenSnapshot(s.Dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, snap.Close()) }()
	scope, err := loadRelayScope(snap, M{})
	if err != nil {
		return err
	}
	sources := map[string]M{}
	table, err := snap.One("SELECT 1 FROM sqlite_schema WHERE type='table' AND name='device_archive_sources'")
	if err != nil {
		return err
	}
	if table != nil {
		rows, err := snap.Query("SELECT * FROM device_archive_sources")
		if err != nil {
			return err
		}
		for _, row := range rows {
			sources[str(row["conversation_id"])] = row
		}
	}
	secrets, err := s.deviceSecrets()
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(scope.all))
	for id := range scope.all {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var first error
	for i, id := range ids {
		if err = ctx.Err(); err != nil {
			return err
		}
		source := sources[id]
		key := storeFirst(str(source["record_id"]), id)
		// 导入后本机也可能开始采集该会话。原始编号留给本机，副本采用稳定的独立编号。
		if key != id && scope.all[key] != nil {
			key = id
		}
		// 一段对话缺少附件或含有凭据时，仅跳过该段，绝不将未校验的内容交给传输层。
		record, files, e := snap.archiveConversation(id, scope, source)
		var data []byte
		if e == nil {
			data, e = record.pack(ctx, s.Dir, files)
		}
		if e == nil {
			e = secrets.check(data)
		}
		if e == nil {
			e = emit(key, source, data)
		}
		if e != nil && first == nil {
			first = e
		}
		if progress != nil {
			progress(i+1, len(ids))
		}
	}
	return errors.Join(first, ctx.Err())
}

func archiveText(raw string) string {
	return deviceInvitation.ReplaceAllString(raw, "〔已遮盖〕")
}

func archiveURL(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return archiveText(raw)
	}
	return ""
}

func (s *Store) archiveConversation(id string, scope *relayScope, source M) (archiveRecord, []zipAsset, error) {
	var rec archiveRecord
	c, err := s.Conversation(id)
	if err != nil {
		return rec, nil, err
	}
	manual, err := s.One("SELECT 1 FROM manual_titles WHERE conversation_id=?", id)
	if err != nil {
		return rec, nil, err
	}
	rec = archiveRecord{Format: archiveRecordFormat, Origin: id, Platform: str(c["platform"]), External: str(c["externalId"]),
		Cwd: str(c["workspaceCwd"]), URL: str(c["url"]), Manual: manual != nil, Starred: truth(c["starred"]),
		Title: archiveText(str(c["title"])), Model: str(c["model"]), Created: str(c["createdAt"]), Updated: str(c["updatedAt"]), Tags: texts(c["tags"]), Cursor: -1}
	project, folder := str(scope.all[id]["project"]), scope.origins[id]
	rec.Project = project
	if source != nil {
		rec.Origin, rec.Platform, rec.External = str(source["origin"]), str(source["platform"]), str(source["external_id"])
		rec.Project, rec.Cwd, rec.URL = storeFirst(str(source["project"]), project), str(source["cwd"]), str(source["url"])
	}
	var assets []zipAsset
	packed := map[string]bool{}
	remaining := archiveRecordLimit
	messages := maps(c["messages"])
	for _, m := range messages {
		msg := archiveMessage{External: str(m["externalId"]), Role: str(m["role"]), Content: archiveText(str(m["content"])), Thinking: archiveText(str(m["thinking"])), At: str(m["createdAt"])}
		for _, f := range maps(m["attachments"]) {
			item := archiveFile{Name: str(f["filename"]), MIME: str(f["mimeType"]), Source: archiveURL(str(f["sourceUrl"]))}
			if path := str(f["localPath"]); path != "" {
				rel, e := filepath.Rel(filepath.Join(s.Dir, "attachments"), path)
				item.Digest = str(f["sha256"])
				if e != nil || !filepath.IsLocal(rel) || !zipDigest.MatchString(item.Digest) {
					return rec, nil, errArchiveRecord
				}
				if integer(f["sizeBytes"]) > 200<<20 {
					return rec, nil, errArchiveSize
				}
				if !packed[item.Digest] {
					remaining -= integer(f["sizeBytes"])
					if remaining < 0 {
						return rec, nil, errArchiveSize
					}
					packed[item.Digest] = true
					assets = append(assets, zipAsset{"attachments/" + item.Digest, rel, item.Digest})
				}
			}
			msg.Files = append(msg.Files, item)
		}
		rec.Messages = append(rec.Messages, msg)
	}
	if project == "" {
		return rec, assets, nil
	}
	row, err := s.One("SELECT seq FROM relay_cursor WHERE project=? AND conversation_id=?", project, id)
	if err != nil {
		return rec, nil, err
	}
	if row != nil {
		rec.Cursor = integer(row["seq"])
	}
	// 再次备份时使用同一套来源指纹，避免本地消息编号改变替代关系和归档摘要。
	projection, joins := "x.stamp source_stamp,x.retired_by source_retired", ""
	if source != nil {
		table, err := s.One("SELECT 1 FROM sqlite_schema WHERE type='table' AND name='device_archive_marks'")
		if err != nil {
			return rec, nil, err
		}
		if table != nil {
			projection = "COALESCE(a.source_stamp,x.stamp) source_stamp,COALESCE(b.source_stamp,x.retired_by) source_retired"
			joins = ` LEFT JOIN device_archive_marks a ON a.project=x.project AND a.stamp=x.stamp
				LEFT JOIN device_archive_marks b ON b.project=x.project AND b.stamp=x.retired_by`
		}
	}
	refs, err := s.Query(`SELECT m.seq,x.*,`+projection+` FROM messages m JOIN (
		SELECT message_id,stamp,'mark' type,kind,summary text,changed_at at,retired_by,project FROM relay_marks WHERE conversation_id=? AND project=?
		UNION ALL SELECT message_id,stamp,'proposal',kind,summary,created_at,'',project FROM relay_proposals WHERE conversation_id=? AND project=?
		UNION ALL SELECT i.message_id,i.stamp,'progress',i.kind,p.goal,p.created_at,'',p.project FROM relay_items i JOIN relay_progress p ON p.id=i.progress_id WHERE p.project=?
	) x ON m.id=x.message_id`+joins+` WHERE m.conversation_id=? ORDER BY m.seq,type,at,kind,text`, id, folder, id, folder, project, id)
	if err != nil {
		return rec, nil, err
	}
	for _, ref := range refs {
		seq := integer(ref["seq"])
		// 不能让失效的标记或旧接力引用在另一台设备上重新指向不同正文。
		if seq >= 0 && seq < len(messages) && memoryStamp(messages[seq]) == ref["stamp"] {
			item := archiveReference{Seq: seq, Type: str(ref["type"]), Kind: str(ref["kind"]), Text: archiveText(str(ref["text"])), At: str(ref["at"])}
			if item.Type == "mark" {
				item.Stamp, item.RetiredBy = str(ref["source_stamp"]), str(ref["source_retired"])
			}
			rec.Refs = append(rec.Refs, item)
		}
	}
	return rec, assets, nil
}

func (r *archiveRecord) pack(ctx context.Context, dir string, assets []zipAsset) ([]byte, error) {
	var b archiveBuffer
	z := zip.NewWriter(&b)
	meta, err := z.CreateHeader(&zip.FileHeader{Name: "record.json", Method: zip.Store})
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	if _, err = meta.Write(raw); err != nil {
		return nil, err
	}
	if len(assets) != 0 {
		root, err := os.OpenRoot(filepath.Join(dir, "attachments"))
		if err != nil {
			return nil, err
		}
		defer root.Close()
		for _, file := range assets {
			info, err := root.Stat(file.path)
			if err != nil || !info.Mode().IsRegular() {
				return nil, errArchiveRecord
			}
			if info.Size() > 200<<20 {
				return nil, errArchiveSize
			}
			if err = file.write(ctx, root, z); err != nil {
				return nil, err
			}
		}
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), ctx.Err()
}

func unpackRecord(data []byte) (*archiveRecord, map[string]*zip.File, error) {
	if len(data) > archiveRecordLimit {
		return nil, nil, errArchiveSize
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) == 0 || z.File[0].Name != "record.json" {
		return nil, nil, errArchiveRecord
	}
	files := map[string]*zip.File{}
	for i, f := range z.File {
		if f.Method != zip.Store || f.CompressedSize64 != f.UncompressedSize64 || f.UncompressedSize64 > uint64(len(data)) {
			return nil, nil, errArchiveRecord
		}
		if i != 0 {
			if f.UncompressedSize64 > 200<<20 {
				return nil, nil, errArchiveSize
			}
			digest, ok := strings.CutPrefix(f.Name, "attachments/")
			if !ok || !zipDigest.MatchString(digest) || files[digest] != nil {
				return nil, nil, errArchiveRecord
			}
			files[digest] = f
		}
	}
	raw, err := z.File[0].Open()
	if err != nil {
		return nil, nil, err
	}
	defer raw.Close()
	var r archiveRecord
	decoder := json.NewDecoder(raw)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&r) != nil || decoder.Decode(new(json.RawMessage)) != io.EOF || r.Format != archiveRecordFormat ||
		!memoryMatch(`^[0-9a-f]{24}$`, r.Origin) || r.Platform == "" || r.External == "" {
		return nil, nil, errArchiveRecord
	}
	for _, m := range r.Messages {
		if m.Role == "" || strings.TrimSpace(m.Content) == "" && len(m.Files) == 0 {
			return nil, nil, errArchiveRecord
		}
		for _, f := range m.Files {
			if f.Digest != "" && files[f.Digest] == nil {
				return nil, nil, errArchiveRecord
			}
		}
	}
	for _, ref := range r.Refs {
		if ref.Type != "mark" && ref.Type != "proposal" && ref.Type != "progress" || r.Project == "" || ref.Seq < 0 ||
			ref.Seq >= len(r.Messages) || memoryLabels[ref.Kind] == "" || memoryLen(ref.Text) > 2000 ||
			ref.Stamp != "" && !zipDigest.MatchString(ref.Stamp) || ref.RetiredBy != "" && !zipDigest.MatchString(ref.RetiredBy) {
			return nil, nil, errArchiveRecord
		}
	}
	return &r, files, nil
}

// 按来源项目隔离接力记录，目录仅作逻辑分组，不创建文件夹或授权本机目录。
func (r *archiveRecord) isolatedProject(dir string) string {
	if r.Project == "" {
		return ""
	}
	name := filepath.Base(strings.ReplaceAll(r.Project, "\\", "/"))
	name = storeClip(zipForbidden.ReplaceAllString(name, "_"), 72)
	return filepath.Join(dir, "device-projects", name+"-"+StableID("archive", r.Project))
}

func (r *archiveRecord) stage(ctx context.Context, assets *importAssets, files map[string]*zip.File) ([]M, error) {
	originals := map[string]stagedAttachment{}
	messages := make([]M, 0, len(r.Messages))
	for _, msg := range r.Messages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var attachments []M
		for _, file := range msg.Files {
			f := M{"filename": file.Name, "mimeType": file.MIME, "sourceUrl": archiveURL(file.Source), "saved": savedAttachment{}}
			if file.Digest != "" {
				staged, exists := originals[file.Digest]
				if !exists {
					a, err := assets.importAsset(files[file.Digest], file.Name, file.MIME, "", file.Digest)
					if err != nil {
						return nil, err
					}
					staged = a["staged"].(stagedAttachment)
					originals[file.Digest] = staged
				} else {
					// 同一份原件由首条引用落盘，之后仅复用已校验的本地目标。
					staged.verified = false
				}
				f["staged"] = staged
			}
			attachments = append(attachments, f)
		}
		messages = append(messages, M{"externalId": msg.External, "role": msg.Role, "content": msg.Content, "thinking": msg.Thinking, "createdAt": msg.At, "attachments": attachments})
	}
	if len(originals) != len(files) {
		return nil, errArchiveRecord
	}
	return messages, nil
}

// 本机采集已领先时，其他端暂存的旧前缀不能回流成一份副本。旧包独有的标记和原件仍须保留。
func (r archiveRecord) covers(in *archiveRecord) bool {
	if len(r.Messages) < len(in.Messages) || r.Cursor < in.Cursor || !r.Starred && in.Starred {
		return false
	}
	for _, tag := range in.Tags {
		if !slices.Contains(r.Tags, tag) {
			return false
		}
	}
	known := map[archiveReference]bool{}
	for _, ref := range r.Refs {
		known[ref] = true
	}
	for _, ref := range in.Refs {
		if !known[ref] {
			return false
		}
	}
	r.Messages = r.Messages[:len(in.Messages)]
	r.Cursor, r.Starred, r.Tags, r.Refs, r.Updated = in.Cursor, in.Starred, in.Tags, in.Refs, in.Updated
	if !in.Manual {
		r.Manual, r.Title = false, in.Title
	}
	return reflect.DeepEqual(&r, in)
}

// 同一条原文只能落一份标记，且保存标记会清除该原文的待审提案。
func (r *archiveRecord) conflicts(in *archiveRecord, independent bool) bool {
	if independent && r.Manual && in.Manual && r.Title != in.Title {
		return true
	}
	if len(r.Refs) == 0 || len(in.Refs) == 0 {
		return false
	}
	refs := map[int]archiveReference{}
	for _, ref := range r.Refs {
		if ref.Type != "progress" {
			refs[ref.Seq] = ref
		}
	}
	for _, ref := range in.Refs {
		cur, ok := refs[ref.Seq]
		if !ok || cur == ref || ref.Type == "progress" || cur.Type != "mark" && ref.Type != "mark" {
			continue
		}
		if independent || cur.Stamp != "" && ref.Stamp != "" && cur.Stamp != ref.Stamp {
			return true
		}
	}
	return false
}

func (s *Store) mergeRecord(ctx context.Context, id string, data []byte) (bool, error) {
	return s.mergeRecordVersion(ctx, id, data, nil, "")
}

func (s *Store) mergeRecordVersion(ctx context.Context, id string, data []byte, known map[string]bool, parent string) (changed bool, err error) {
	if err = ctx.Err(); err != nil {
		return false, err
	}
	if !memoryMatch(`^[a-f0-9]{24}$`, id) {
		return false, errArchiveRecord
	}
	r, files, err := unpackRecord(data)
	if err != nil {
		return false, err
	}
	if len(files) != 0 {
		dir, e := os.Lstat(filepath.Join(s.Dir, "attachments"))
		if e != nil || !dir.IsDir() {
			return false, errArchiveRecord
		}
	}
	assets := &importAssets{ctx: ctx, dir: s.Dir}
	defer func() { err = errors.Join(err, assets.discardStaged()) }()
	messages, err := r.stage(ctx, assets, files)
	if err != nil {
		return false, err
	}
	digest := vaultDigest(data)
	err = s.Transaction(func(tx *Store) error {
		if err := tx.Exec(archiveSourceTable); err != nil {
			return err
		}
		branches, err := tx.Query("SELECT * FROM device_archive_sources WHERE origin=? ORDER BY record_id=?", r.Origin, id)
		if err != nil {
			return err
		}
		local, err := tx.One("SELECT id FROM conversations WHERE id=?", r.Origin)
		if err != nil {
			return err
		}
		for _, branch := range branches {
			if branch["received"] == digest {
				return nil
			}
		}
		project := r.isolatedProject(tx.Dir)
		if project != "" {
			conflict, err := tx.One(`SELECT 1 FROM project_folders WHERE folder=? OR project=?
				UNION ALL SELECT 1 FROM relay_links WHERE project=?
				UNION ALL SELECT 1 FROM conversations c LEFT JOIN device_archive_sources s ON c.id=s.conversation_id
				WHERE c.workspace_cwd=? AND s.conversation_id IS NULL LIMIT 1`, project, project, project, project)
			if err != nil {
				return err
			}
			if conflict != nil {
				return errFolderConflict
			}
		}
		external := "memodock-exchange-archive-" + r.Origin + "-" + digest[:24]
		var dest M
		keepManual, keepMetadata := false, false
		longest := -1
		if local != nil || len(branches) != 0 {
			scope, err := loadRelayScope(tx, M{})
			if err != nil {
				return err
			}
			covered := false
			if local != nil {
				cur, _, err := tx.archiveConversation(r.Origin, scope, nil)
				if err != nil {
					return err
				}
				covered = cur.covers(r)
			}
			for _, branch := range branches {
				cid := str(branch["conversation_id"])
				if scope.origins[cid] != project || branch["project"] != r.Project {
					continue
				}
				cur, _, err := tx.archiveConversation(cid, scope, branch)
				if err != nil {
					return err
				}
				n := min(len(cur.Messages), len(r.Messages))
				if n > 0 && !reflect.DeepEqual(cur.Messages[:n], r.Messages[:n]) {
					continue
				}
				// 恢复快照后备份编号会变化。仍在清单中且不是本次父版的同源记录，不能仅凭版本号覆盖。
				received := str(branch["received"])
				independent := known[received] && received != parent
				if covered && independent {
					continue
				}
				if len(cur.Messages) > n || cur.conflicts(r, independent) || independent && len(r.Messages) == n && !r.covers(&cur) {
					// 同一段前文也可能在离线端有独立标记或手工标题。不能用短版本截断长分支。
					// 分支编号保留了首次接收的摘要。原包已被此分支追加过，不能再次用同一编号建副本。
					if cur.covers(r) || cid == StableID("custom", external) {
						return nil
					}
					continue
				}
				// 已收到过手工命名时，仍用自动标题的另一端只能补充正文，不能撤销离线整理。
				manual := cur.Manual && !r.Manual && cur.Title == branch["received_title"]
				if reflect.DeepEqual(&cur, r) || manual && cur.covers(r) {
					return nil
				}
				if n > longest {
					dest, longest, keepManual = branch, n, manual
					keepMetadata = manual || independent
				}
			}
			// 撤销收藏或标签后，来件可能与采集原件相同。仍要更新已有副本，避免把旧状态重新发布。
			if covered && dest == nil {
				return nil
			}
		}
		tags, starred := r.Tags, r.Starred
		rename := false
		if dest != nil {
			c, err := tx.One("SELECT external_id,title,tags_json,starred FROM conversations WHERE id=?", dest["conversation_id"])
			if err != nil {
				return err
			}
			external = str(c["external_id"])
			rename = !keepManual && c["title"] == dest["received_title"] && c["title"] != r.Title
			if keepMetadata || hash(str(c["tags_json"])) != dest["received_tags"] {
				tags = storeUnique(append(storeTags(c["tags_json"]), tags...))
			}
			if truth(c["starred"]) != truth(dest["received_starred"]) || keepMetadata && truth(c["starred"]) {
				starred = truth(c["starred"])
			}
			id = str(dest["record_id"])
		} else {
			used, err := tx.One("SELECT 1 FROM device_archive_sources WHERE record_id=? UNION ALL SELECT 1 FROM conversations WHERE id=? LIMIT 1", id, id)
			if err != nil {
				return err
			}
			if used != nil {
				id = StableID("custom", external)
			}
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		out, err := tx.Upsert(M{"sourceKind": "import", "externalId": external, "platform": "custom", "workspaceCwd": project,
			"title": r.Title, "model": r.Model, "createdAt": r.Created, "updatedAt": r.Updated, "messages": messages, "starred": starred, "tags": tags})
		if err != nil {
			return err
		}
		cid := str(out["id"])
		if dest == nil && !truth(out["created"]) || dest != nil && cid != dest["conversation_id"] {
			return errArchiveRecord
		}
		if rename {
			if err = tx.Exec("UPDATE conversations SET title=? WHERE id=?", r.Title, cid); err != nil {
				return err
			}
			if err = tx.rebuildOne(cid, true); err != nil {
				return err
			}
		}
		if r.Manual {
			if err = tx.Exec("INSERT OR IGNORE INTO manual_titles VALUES(?)", cid); err != nil {
				return err
			}
		}
		if err = tx.Exec(`INSERT INTO device_archive_sources VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(conversation_id) DO UPDATE SET received=excluded.received,received_title=excluded.received_title,
			received_tags=excluded.received_tags,received_starred=excluded.received_starred`,
			cid, id, r.Origin, r.Platform, r.External, r.Project, r.Cwd, r.URL, digest, r.Title, hash(jsonText(r.Tags)), r.Starred); err != nil {
			return err
		}
		if err = r.restoreReferences(tx, project, cid); err != nil {
			return err
		}
		changed = true
		return ctx.Err()
	})
	return changed && err == nil, err
}

func (r *archiveRecord) restoreReferences(tx *Store, project, cid string) error {
	if project == "" {
		return nil
	}
	if err := tx.Exec("INSERT OR IGNORE INTO project_options(project,automatic,personal) VALUES(?,0,0)", project); err != nil {
		return err
	}
	if r.Cursor >= 0 {
		if err := tx.Exec(`INSERT INTO relay_cursor VALUES(?,?,?) ON CONFLICT(project,conversation_id)
			DO UPDATE SET seq=max(seq,excluded.seq)`, project, cid, r.Cursor); err != nil {
			return err
		}
	}
	hasMarks := false
	for _, ref := range r.Refs {
		m, err := tx.One(memoryOriginal+" WHERE c.id=? AND m.seq=?", cid, ref.Seq)
		if err != nil {
			return err
		}
		if m == nil {
			return errArchiveRecord
		}
		stamp := memoryStamp(m)
		switch ref.Type {
		case "mark":
			hasMarks = true
			err = tx.Exec(`INSERT INTO relay_marks VALUES(?,?,?,?,?,?,?,?)
				ON CONFLICT(project,stamp) DO UPDATE SET kind=excluded.kind,summary=excluded.summary,
				retired_by=excluded.retired_by,changed_at=excluded.changed_at WHERE excluded.changed_at>changed_at`,
				project, stamp, cid, m["id"], ref.Kind, ref.Text, ref.RetiredBy, ref.At)
			if err == nil && ref.Stamp != "" {
				err = tx.Exec("INSERT OR IGNORE INTO device_archive_marks VALUES(?,?,?)", project, stamp, ref.Stamp)
			}
			if err == nil {
				err = tx.Exec("DELETE FROM relay_proposals WHERE project=? AND stamp=?", project, stamp)
			}
		case "proposal":
			id := hash(memoryJSON([]string{project, stamp, ref.Kind, ref.Text}))
			err = tx.Exec(`INSERT OR IGNORE INTO relay_proposals SELECT ?,?,?,?,?,?,?,?
				WHERE NOT EXISTS(SELECT 1 FROM relay_marks WHERE project=? AND stamp=?)`, id, project, cid, m["id"], stamp, ref.Kind, ref.Text, ref.At, project, stamp)
		case "progress":
			row, e := tx.One("SELECT id FROM relay_progress WHERE project=? AND created_at=? AND goal=? LIMIT 1", project, ref.At, ref.Text)
			if e != nil {
				return e
			}
			if row == nil {
				if err = tx.Exec("INSERT INTO relay_progress(project,goal,created_at) VALUES(?,?,?)", project, ref.Text, ref.At); err != nil {
					return err
				}
				row, err = tx.One("SELECT last_insert_rowid() id")
				if err != nil {
					return err
				}
			}
			err = tx.Exec("INSERT OR IGNORE INTO relay_items VALUES(?,?,?,?)", row["id"], m["id"], stamp, ref.Kind)
		default:
			return errArchiveRecord
		}
		if err != nil {
			return err
		}
	}
	if hasMarks {
		// 替代决定可能来自另一段尚未收到的对话。到齐后再换成本地指纹，分叉时优先选择同一分支。
		return tx.Exec(`UPDATE relay_marks AS old SET retired_by=(
			SELECT COALESCE(min(CASE WHEN target.conversation_id=old.conversation_id THEN a.stamp END),min(a.stamp))
			FROM device_archive_marks a JOIN relay_marks target ON target.project=a.project AND target.stamp=a.stamp
			WHERE a.project=old.project AND a.source_stamp=old.retired_by)
			WHERE old.project=? AND old.retired_by<>'' AND EXISTS(
				SELECT 1 FROM device_archive_marks WHERE project=old.project AND source_stamp=old.retired_by)`, project)
	}
	return nil
}
