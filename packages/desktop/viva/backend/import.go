package backend

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

func importPrefix(text string, units int) string {
	for i, r := range text {
		units -= utf16.RuneLen(r)
		if units < 0 {
			return text[:i]
		}
	}
	return text
}

type importAssets struct {
	ctx     context.Context
	dir     string
	staged  []string
	entries []*zip.File
	exact   map[string]*zip.File
	names   map[string]*zip.File
	fileIDs map[string]*zip.File
}

var importShard = regexp.MustCompile(`^conversations-(\d+)\.json$`)
var importFileID = regexp.MustCompile(`^file[-_][a-z0-9]+`)

func importZip(source io.ReaderAt, size int64) (*importAssets, []*zip.File, error) {
	reader, err := zip.NewReader(source, size)
	if err != nil {
		return nil, nil, err
	}
	assets := &importAssets{exact: map[string]*zip.File{}, names: map[string]*zip.File{}, fileIDs: map[string]*zip.File{}}
	var target *zip.File
	var parts []*zip.File
	order := map[*zip.File]uint64{}
	priority := 5
	for _, f := range reader.File {
		key := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if strings.Contains("/"+key, "/__MACOSX/") || strings.HasSuffix(key, "/") {
			continue
		}
		assets.entries = append(assets.entries, f)
		assets.exact[key] = f
		base := strings.ToLower(path.Base(key))
		if assets.names[base] == nil {
			assets.names[base] = f
		}
		if id := importFileID.FindString(base); id != "" && assets.fileIDs[id] == nil {
			assets.fileIDs[id] = f
		}
		if !strings.HasSuffix(base, ".json") {
			continue
		}
		if match := importShard.FindStringSubmatch(base); match != nil {
			n, err := strconv.ParseUint(match[1], 10, 63)
			if err != nil {
				return nil, nil, errors.New("对话分片编号无效")
			}
			parts = append(parts, f)
			order[f] = n + 1
			continue
		}
		if base == "conversations.json" {
			parts = append(parts, f)
			continue
		}
		rank := 4
		switch {
		case strings.HasSuffix(base, "backup.json"):
			rank = 1
		case strings.HasSuffix(base, "conversations.json"):
			rank = 2
		case strings.Contains(strings.ToLower(key), "myactivity"):
			rank = 3
		}
		if rank < priority {
			priority = rank
			target = f
		}
	}
	// 标准备份优先。编号分片按数值而非压缩包内顺序读取，所有分片共用同一份附件索引。
	if len(parts) == 0 || priority == 1 && len(order) == 0 {
		if target == nil {
			return nil, nil, errors.New("ZIP 压缩包内未找到可识别的 JSON 数据文件")
		}
		parts = []*zip.File{target}
	} else {
		sort.SliceStable(parts, func(i, j int) bool { return order[parts[i]] < order[parts[j]] })
	}
	remaining := uint64(4 << 30)
	for _, f := range parts {
		if f.UncompressedSize64 > remaining {
			return nil, nil, errors.New("ZIP 内对话 JSON 解压后合计超过 4 GiB，请分包导入")
		}
		remaining -= f.UncompressedSize64
	}
	return assets, parts, nil
}

func (assets *importAssets) lookup(a M) *zip.File {
	if assets == nil {
		return nil
	}
	key := strings.TrimLeft(strings.ReplaceAll(str(a["zipPath"]), "\\", "/"), "/")
	if key != "" {
		if f := assets.exact[key]; f != nil {
			return f
		}
		for _, f := range assets.entries {
			if strings.HasSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/"+key) {
				return f
			}
		}
	}
	if digest := str(a["sha256"]); digest != "" {
		prefix := "/attachments/" + digest + "."
		for _, f := range assets.entries {
			if strings.Contains("/"+strings.ReplaceAll(f.Name, "\\", "/"), prefix) {
				return f
			}
		}
	}
	return nil
}

var importAssetPrefix = regexp.MustCompile(`(?i)^(?:file-service|sediment|attachment)://`)

func (assets *importAssets) chatGPT(pointer string) *zip.File {
	if assets == nil {
		return nil
	}
	id, _, _ := strings.Cut(importAssetPrefix.ReplaceAllString(pointer, ""), "?")
	id, _, _ = strings.Cut(id, "#")
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" {
		return nil
	}
	alt := id
	if strings.HasPrefix(id, "file_") {
		alt = "file-" + id[5:]
	} else if strings.HasPrefix(id, "file-") {
		alt = "file_" + id[5:]
	}
	var fallback *zip.File
	for _, prefix := range []string{id, alt} {
		if f := assets.fileIDs[prefix]; f != nil {
			return f
		}
	}
	for _, prefix := range []string{id, alt} {
		for _, f := range assets.entries {
			base := strings.ToLower(path.Base(strings.ReplaceAll(f.Name, "\\", "/")))
			if strings.HasSuffix(base, ".json") && !importFileID.MatchString(base) {
				continue
			}
			if base == prefix || strings.HasPrefix(base, prefix+".") || strings.HasPrefix(base, prefix+"-") || strings.HasPrefix(base, prefix+"_") {
				return f
			}
			// 导出路径可能在文件ID前附加目录标识，不能把 file_10 当作 file_1。
			if before, after, ok := strings.Cut(base, prefix); ok && fallback == nil &&
				(before == "" || strings.ContainsAny(before[len(before)-1:], "._-")) &&
				(after == "" || strings.ContainsAny(after[:1], "._-")) {
				fallback = f
			}
		}
	}
	return fallback
}

func importMime(data []byte, name, fallback string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	if ext == "jpeg" || ext == "jpg" {
		return "image/jpeg"
	}
	for mime, suffix := range storeExtensions {
		if suffix == ext {
			return mime
		}
	}
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		return "image/png"
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF8")):
		return "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "image/webp"
	case bytes.HasPrefix(data, []byte("%PDF")):
		return "application/pdf"
	}
	return pickText(fallback, "application/octet-stream")
}

// 原件先留在数据目录，等到会话写事务内再放入附件目录，避免被并发清理当成孤立文件。
type stagedAttachment struct {
	temp, dest, digest string
	size               int
	verified           bool
}

func (assets *importAssets) discardStaged() error {
	var err error
	for _, path := range assets.staged {
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			err = errors.Join(err, e)
		}
	}
	assets.staged = nil
	return err
}

func (assets *importAssets) importAsset(file *zip.File, name, mime, fallback, hashExpected string) (M, error) {
	// 仅解压实际被消息引用的附件，永远不把 ZIP 内给出的路径作为本机路径打开。
	const limit = 200 << 20
	if file.UncompressedSize64 > limit {
		return nil, errors.New("单个附件超过 200 MiB")
	}
	r, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	reader := bufio.NewReader(r)
	if mime == "" {
		header, err := reader.Peek(12)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		mime = importMime(header, name, fallback)
	}
	// 边解压边核对摘要，避免同一条消息的多个附件及其Base64副本同时驻留内存。
	tmp, err := os.CreateTemp(assets.dir, ".memodock-import-*")
	if err != nil {
		return nil, err
	}
	assets.staged = append(assets.staged, tmp.Name())
	sum := sha256.New()
	n, err := io.Copy(zipContextWriter{assets.ctx, io.MultiWriter(tmp, sum)}, io.LimitReader(reader, limit+1))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	if n > limit {
		return nil, errors.New("单个附件超过 200 MiB")
	}
	digest := hex.EncodeToString(sum.Sum(nil))
	verified := zipDigest.MatchString(hashExpected)
	if verified && !strings.EqualFold(digest, hashExpected) {
		return nil, fmt.Errorf("附件内容与归档摘要不一致：%s", name)
	}
	name, dest := attachmentTarget(assets.dir, name, mime, digest)
	return M{"filename": name, "mimeType": mime, "staged": stagedAttachment{tmp.Name(), dest, digest, int(n), verified}}, nil
}

func importDataURL(name, mime string, data []byte) M {
	return M{"filename": name, "mimeType": mime, "dataUrl": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)}
}

// 没有来源编号时按原始记录去重。jsonText会按键排序，分片顺序和跳过的记录不能改变归属。
func importIdentity(kind, base string, c M, values ...any) (string, string) {
	for _, value := range values {
		if id := strings.TrimSpace(collectID(value)); id != "" {
			if base == "" {
				return id, ""
			}
			return id, base + id
		}
	}
	return kind + "-" + StableID(kind, jsonText(c)), ""
}

func (assets *importAssets) backup(c M) (M, error) {
	var messages []M
	for j, m := range maps(c["messages"]) {
		var files []M
		for _, a := range maps(m["attachments"]) {
			name := pickText(a["filename"], "attachment")
			mime := str(a["mimeType"])
			file := M{"filename": name, "mimeType": pickText(mime, "application/octet-stream")}
			if raw := str(a["dataUrl"]); strings.HasPrefix(raw, "data:") {
				file["dataUrl"] = raw
			} else if f := assets.lookup(a); f != nil {
				var err error
				file, err = assets.importAsset(f, name, mime, "", str(a["sha256"]))
				if err != nil {
					return nil, err
				}
			} else if assets != nil && str(a["zipPath"]) != "" {
				return nil, fmt.Errorf("归档缺少附件 %s", name)
			} else if str(a["zipPath"]) != "" || str(a["localPath"]) != "" {
				// JSON里的路径只能说明导出时有原件，不能在导入端按该路径读取。
				file["backupDigest"] = strings.ToLower(str(a["sha256"]))
			}
			if src := str(a["sourceUrl"]); src != "" {
				file["sourceUrl"] = src
			}
			files = append(files, file)
		}
		role := str(m["role"])
		if role != "assistant" && role != "system" {
			role = "user"
		}
		if strings.TrimSpace(str(m["content"])) == "" && len(files) == 0 {
			continue
		}
		item := collectMessage(collectID(m["externalId"], j), role, str(m["content"]), str(m["thinking"]), str(m["createdAt"]))
		if len(files) > 0 {
			item["attachments"] = files
		}
		messages = append(messages, item)
	}
	if len(messages) == 0 {
		return nil, errors.New("对话没有有效正文或附件，已跳过。")
	}
	id, _ := importIdentity("backup", "", c, c["externalId"], c["id"])
	input := M{"externalId": id,
		"platform": pickText(c["platform"], "custom"), "title": pickText(c["title"], "导入对话"), "url": str(c["url"]), "model": str(c["model"]),
		"workspaceCwd": str(c["workspaceCwd"]), "createdAt": str(c["createdAt"]), "updatedAt": str(c["updatedAt"]), "messages": messages}
	if _, ok := c["tags"].([]any); ok {
		input["tags"] = texts(c["tags"])
	}
	if starred, ok := c["starred"].(bool); ok {
		input["starred"] = starred
	}
	return input, nil
}

// 元数据与消息分开解码，保留每个 mapping 的原始节点顺序，并限制同时驻留的对话数量。
func importWalk(r io.Reader, visit func(i int, raw json.RawMessage) error) (bool, error) {
	reader := bufio.NewReader(r)
	if p, _ := reader.Peek(3); bytes.Equal(p, []byte("\xef\xbb\xbf")) {
		reader.Discard(3)
	}
	// 每条记录单独计量，分片可包含大量会话，不能让单个异常值耗尽进程内存。
	const recordLimit = 200 << 20
	budget := &io.LimitedReader{R: reader, N: recordLimit + 1}
	decoder := json.NewDecoder(budget)
	decode := func(raw *json.RawMessage) error {
		err := decoder.Decode(raw)
		if len(*raw) > recordLimit || err != nil && budget.N == 0 {
			return errors.New("单条对话超过 200 MiB，请拆分后导入")
		}
		budget.N = recordLimit + 1
		return err
	}
	root, err := decoder.Token()
	if err != nil {
		return false, err
	}
	readItems := func() error {
		var raw json.RawMessage
		for i := 0; decoder.More(); i++ {
			if err := decode(&raw); err != nil {
				return err
			}
			if err := visit(i, raw); err != nil {
				return err
			}
		}
		_, err := decoder.Token()
		return err
	}
	backup := false
	switch root {
	case json.Delim('['):
		err = readItems()
	case json.Delim('{'):
		for decoder.More() {
			key, e := decoder.Token()
			if e != nil {
				return false, e
			}
			if key == "conversations" {
				if backup {
					return false, errors.New("重复的 conversations 字段")
				}
				opening, e := decoder.Token()
				if e != nil {
					return false, e
				}
				if opening != json.Delim('[') {
					return false, errors.New("备份中的 conversations 不是数组")
				}
				backup = true
				if e = readItems(); e != nil {
					return false, e
				}
			} else {
				var ignored json.RawMessage
				if e = decode(&ignored); e != nil {
					return false, e
				}
			}
		}
		_, err = decoder.Token()
		if !backup {
			return false, errors.New("不支持的 JSON 根结构，请确认导出文件来源")
		}
	default:
		return false, errors.New("不支持的 JSON 根结构，请确认导出文件来源")
	}
	if err != nil {
		return false, err
	}
	if _, err = decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("JSON 结束后存在额外内容")
		}
		return false, err
	}
	return backup, nil
}

func importDetect(c M, detected string) string {
	if array(c["chat_messages"]) != nil || detected == "claude" {
		return "claude"
	}
	if importGeminiEntry(c) || detected == "gemini" {
		return "gemini"
	}
	if _, ok := c["chat_session_id"]; ok || detected == "deepseek" {
		return "deepseek"
	}
	if mapping := obj(c["mapping"]); mapping != nil {
		for _, node := range mapping {
			if obj(obj(node)["message"])["fragments"] != nil {
				return "deepseek"
			}
		}
		return "chatgpt"
	}
	return detected
}

// 旧导出缺少来源编号时，序号只用于缩小候选，不能单独证明是同一条记录。
func legacyImportPrefix(format string, row, input M) string {
	switch format {
	case "memodock":
		if collectID(row["externalId"], row["id"]) == "" {
			return "backup"
		}
	case "generic":
		if collectID(row["id"], row["chat_session_id"]) == "" {
			return "deepseek"
		}
	case "gemini":
		if str(input["createdAt"]) == "" {
			return "gemini-takeout"
		}
	case "chatgpt", "claude", "deepseek":
		if str(input["url"]) == "" {
			return format
		}
	}
	return ""
}

func sameLegacyImport(old, input M, prefix string) bool {
	prev, messages := maps(old["messages"]), maps(input["messages"])
	if prefix == "backup" && (str(input["url"]) != str(old["url"]) || str(input["model"]) != str(old["model"])) {
		return false
	}
	if len(prev) != len(messages) || str(input["createdAt"]) != "" && input["createdAt"] != old["createdAt"] ||
		str(input["workspaceCwd"]) != "" && input["workspaceCwd"] != old["workspaceCwd"] {
		return false
	}
	for i, msg := range messages {
		saved := prev[i]
		if saved["role"] != msg["role"] || saved["content"] != msg["content"] || str(saved["thinking"]) != str(msg["thinking"]) ||
			str(msg["createdAt"]) != "" && msg["createdAt"] != saved["createdAt"] ||
			prefix != "gemini-takeout" && str(msg["externalId"]) != "" && msg["externalId"] != saved["externalId"] {
			return false
		}
		if prefix == "gemini-takeout" {
			index, _, _ := strings.Cut(strings.TrimPrefix(str(old["externalId"]), prefix+"-"), "-")
			if str(saved["externalId"]) != str(msg["role"])[:1]+"-"+index {
				return false
			}
		}
		files, originals := maps(msg["attachments"]), maps(saved["attachments"])
		if len(files) != len(originals) {
			return false
		}
		for j, file := range files {
			digest := str(file["backupDigest"])
			if staged, ok := file["staged"].(stagedAttachment); ok {
				digest = staged.digest
			} else if raw := str(file["dataUrl"]); raw != "" {
				_, data, err := storeDataURL(raw)
				if err != nil || data == nil {
					return false
				}
				sum := sha256.Sum256(data)
				digest = hex.EncodeToString(sum[:])
			}
			if digest == "" || digest != originals[j]["sha256"] || file["filename"] != originals[j]["filename"] {
				return false
			}
		}
	}
	return true
}

func legacyBodyKey(messages []M) string {
	sum := sha256.New()
	for _, msg := range messages {
		io.WriteString(sum, str(msg["role"]))
		io.WriteString(sum, str(msg["content"]))
		io.WriteString(sum, str(msg["thinking"]))
	}
	return hex.EncodeToString(sum.Sum(nil))
}

type legacyImports struct {
	groups  map[string]map[string][]string
	claimed map[string]string
}

func (index *legacyImports) matches(s *Store, prefix string, input M) (bool, error) {
	platform, external := str(input["platform"]), str(input["externalId"])
	group := platform + ":" + prefix
	ids := index.groups[group]
	if ids == nil {
		rows, err := s.Query(`SELECT id,external_id,message_count,substr(preview,1,32) AS start
			FROM conversations WHERE platform=? AND source_path='' AND external_id GLOB ?`, platform, prefix+"-[0-9]*")
		if err != nil {
			return false, err
		}
		ids = map[string][]string{}
		for _, row := range rows {
			tail := strings.TrimPrefix(str(row["external_id"]), prefix+"-")
			if prefix == "gemini-takeout" {
				tail, _, _ = strings.Cut(tail, "-")
			}
			if _, err := strconv.Atoi(tail); err != nil {
				continue
			}
			key := strconv.Itoa(integer(row["message_count"])) + ":" + str(row["start"])
			ids[key] = append(ids[key], str(row["id"]))
		}
		index.groups[group] = ids
	}
	if len(ids) == 0 {
		return false, nil
	}
	msgs := maps(input["messages"])
	preview := []rune(storeNorm(str(msgs[0]["content"])))
	key := strconv.Itoa(len(msgs)) + ":" + string(preview[:min(32, len(preview))])
	candidates, exists := ids[key]
	if !exists {
		return false, nil
	}
	if row, err := s.One("SELECT 1 FROM conversations WHERE id=?", StableID(platform, external)); err != nil || row != nil {
		return false, err
	}
	// 同一预览对应多条旧记录时，按正文分组一次，避免每次导入都读取整组详情。
	if len(candidates) != 1 {
		for _, id := range candidates {
			old, err := s.Conversation(id)
			if err != nil {
				return false, err
			}
			if old != nil {
				bucket := key + "\n" + legacyBodyKey(maps(old["messages"]))
				ids[bucket] = append(ids[bucket], id)
			}
		}
		ids[key] = nil
		candidates = ids[key+"\n"+legacyBodyKey(msgs)]
	}
	var match M
	for _, id := range candidates {
		old, err := s.Conversation(id)
		if err != nil {
			return false, err
		}
		if old == nil || !sameLegacyImport(old, input, prefix) {
			continue
		}
		if match != nil {
			return false, nil
		}
		match = old
	}
	id := str(match["id"])
	if match == nil || index.claimed[id] != "" && index.claimed[id] != external {
		return false, nil
	}
	index.claimed[id] = external
	// 已知摘要对应的磁盘原件丢失时，沿用旧编号修复原件，保留用户在本机做的修改。
	for _, msg := range maps(match["messages"]) {
		for _, file := range maps(msg["attachments"]) {
			if !storeFileExists(str(file["localPath"])) {
				input["externalId"], input["title"] = match["externalId"], match["title"]
				delete(input, "starred")
				delete(input, "tags")
				return false, nil
			}
		}
	}
	return true, nil
}

func (s *Store) Import(name, format string, data []byte) (M, error) {
	zipped := strings.HasSuffix(strings.ToLower(name), ".zip") || bytes.HasPrefix(data, []byte("PK\x03\x04"))
	return s.importReader(context.Background(), format, bytes.NewReader(data), int64(len(data)), zipped)
}

// 桌面选择的文件只通过进程内调用读取。HTTP导入不接受本机路径，仍受原请求体限制。
func (s *service) importLocalZip(ctx context.Context, name, format string) (M, error) {
	if !filepath.IsAbs(name) || !strings.EqualFold(filepath.Ext(name), ".zip") {
		return nil, errors.New("请选择本机 ZIP 文件")
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("请选择普通文件")
	}
	summary, err := s.importReader(ctx, format, file, info.Size(), true)
	if count := integer(summary["imported"]) + integer(summary["updated"]); count > 0 {
		s.broadcast(M{"type": "sync_completed", "totalSynced": count})
	}
	return summary, err
}

func (s *Store) importReader(ctx context.Context, format string, source io.ReaderAt, size int64, zipped bool) (M, error) {
	if format == "" {
		format = "auto"
	}
	summary := M{"detectedFormat": format, "imported": 0, "updated": 0, "skipped": 0, "errors": []string{}}
	fail := func(e error) (M, error) { summary["errors"] = []string{e.Error()}; return summary, nil }
	var assets *importAssets
	var targets []*zip.File
	if zipped {
		var err error
		assets, targets, err = importZip(source, size)
		if err != nil {
			return fail(fmt.Errorf("ZIP 解压失败：%w", err))
		}
		assets.ctx, assets.dir = ctx, s.Dir
	}
	walk := func(fn func(int, json.RawMessage) error) (bool, error) {
		total := 0
		visit := func(_ int, raw json.RawMessage) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			total++
			return fn(total-1, raw)
		}
		if !zipped {
			return importWalk(io.NewSectionReader(source, 0, size), visit)
		}
		backup := false
		for _, target := range targets {
			file, err := target.Open()
			if err != nil {
				return false, err
			}
			isBackup, readErr := importWalk(file, visit)
			if err := errors.Join(readErr, file.Close()); err != nil {
				return false, fmt.Errorf("%s: %w", path.Base(target.Name), err)
			}
			if isBackup && len(targets) != 1 {
				return false, errors.New("对话分片必须是 JSON 数组")
			}
			backup = isBackup
		}
		return backup, nil
	}
	// 先验证完整 JSON 和 ZIP 校验和，避免在损坏尾部以前写入部分会话。
	detected := "generic"
	backup, err := walk(func(i int, raw json.RawMessage) error {
		if format == "auto" && i < 5 {
			var sample M
			if json.Unmarshal(raw, &sample) == nil {
				detected = importDetect(sample, detected)
			}
		}
		return nil
	})
	if err != nil {
		return fail(fmt.Errorf("JSON 解析失败：%w", err))
	}
	if backup {
		format = "memodock"
	} else if format == "auto" {
		format = detected
	}
	summary["detectedFormat"] = format
	legacy := legacyImports{groups: map[string]map[string][]string{}, claimed: map[string]string{}}
	problems := []string{}
	_, err = walk(func(i int, raw json.RawMessage) (entryErr error) {
		if assets != nil {
			defer func() { entryErr = errors.Join(entryErr, assets.discardStaged()) }()
		}
		var c M
		if json.Unmarshal(raw, &c) != nil || c == nil {
			return nil
		}
		var input M
		var parseErr error
		switch format {
		case "memodock":
			input, parseErr = assets.backup(c)
		case "claude":
			input, parseErr = assets.claude(c)
		case "gemini":
			input, parseErr = s.importGemini(c)
		case "chatgpt":
			input, parseErr = assets.chatGPTEntry(c, raw)
		default:
			input = importDeepSeek(c, raw, format == "generic")
		}
		if parseErr == nil && len(maps(input["messages"])) == 0 {
			return nil
		}
		if parseErr == nil {
			if prefix := legacyImportPrefix(format, c, input); prefix != "" {
				matched, err := legacy.matches(s, prefix, input)
				if err != nil {
					return err
				}
				if matched {
					// 同一旧记录已经完整保存，保留本机标题、收藏、附件及项目引用。
					summary["updated"] = integer(summary["updated"]) + 1
					return nil
				}
			}
			input["sourceKind"] = "import"
			input["forceReplace"] = true
			var result M
			result, parseErr = s.Upsert(input)
			if parseErr == nil {
				key := "updated"
				if result["created"] == true {
					key = "imported"
				}
				summary[key] = integer(summary[key]) + 1
			}
		}
		if parseErr != nil {
			summary["skipped"] = integer(summary["skipped"]) + 1
			problems = append(problems, pickText(input["title"], c["title"], c["name"], fmt.Sprintf("第 %d 条", i+1))+": "+parseErr.Error())
		}
		return nil
	})
	summary["errors"] = problems
	return summary, err
}
