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
	entries []*zip.File
	exact   map[string]*zip.File
	names   map[string]*zip.File
	fileIDs map[string]*zip.File
}

var importShard = regexp.MustCompile(`^conversations-(\d+)\.json$`)
var importFileID = regexp.MustCompile(`^file[-_][a-z0-9]+`)

func importZip(source io.ReaderAt, size int64, format string) (*importAssets, []*zip.File, error) {
	reader, err := zip.NewReader(source, size)
	if err != nil {
		return nil, nil, err
	}
	assets := &importAssets{exact: map[string]*zip.File{}, names: map[string]*zip.File{}, fileIDs: map[string]*zip.File{}}
	var target *zip.File
	var parts, threads []*zip.File
	order := map[*zip.File]uint64{}
	priority := 5
	for _, f := range reader.File {
		key := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if strings.Contains("/"+key, "/__MACOSX/") || strings.HasSuffix(key, "/") {
			continue
		}
		base := strings.ToLower(path.Base(key))
		if base == "threads.json" {
			threads = append(threads, f)
		}
		if format == "alma" {
			continue
		}
		assets.entries = append(assets.entries, f)
		assets.exact[key] = f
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
	// 手选 Alma 时不回退到其他归档；自动识别仍优先使用标准备份及编号分片。
	if format == "alma" || format == "auto" && len(threads) > 0 && len(parts) == 0 && priority > 3 {
		if len(threads) != 1 {
			return nil, nil, fmt.Errorf("Alma ZIP 必须包含唯一的 threads.json（找到 %d 个） / Expected exactly one threads.json", len(threads))
		}
		parts = threads
	} else if len(parts) == 0 || priority == 1 && len(order) == 0 {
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
	tmp, err := os.CreateTemp(filepath.Join(assets.dir, "attachments"), ".memodock-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	sum := sha256.New()
	n, err := io.Copy(zipContextWriter{assets.ctx, io.MultiWriter(tmp, sum)}, io.LimitReader(reader, limit+1))
	if err = errors.Join(err, tmp.Close()); err != nil {
		return nil, err
	}
	if n > limit {
		return nil, errors.New("单个附件超过 200 MiB")
	}
	digest := hex.EncodeToString(sum.Sum(nil))
	if zipDigest.MatchString(hashExpected) && !strings.EqualFold(digest, hashExpected) {
		return nil, errors.New("附件内容与归档摘要不一致")
	}
	name, dest := attachmentTarget(assets.dir, name, mime, digest)
	if !storeFileExists(dest) {
		if err := os.Rename(tmp.Name(), dest); err != nil {
			return nil, err
		}
	}
	return M{"filename": name, "mimeType": mime, "saved": savedAttachment{M{
		"localPath": dest, "sha256": digest, "sizeBytes": n, "mimeType": mime,
	}}}, nil
}

func importDataURL(name, mime string, data []byte) M {
	return M{"filename": name, "mimeType": mime, "dataUrl": "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)}
}

func (assets *importAssets) backup(c M, i int) (M, error) {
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
		if str(m["content"]) == "" && len(files) == 0 {
			continue
		}
		item := collectMessage(collectID(m["externalId"], j), role, str(m["content"]), str(m["thinking"]), str(m["createdAt"]))
		if len(files) > 0 {
			item["attachments"] = files
		}
		messages = append(messages, item)
	}
	return M{"externalId": collectID(c["externalId"], c["id"], fmt.Sprintf("backup-%d", i)),
		"platform": pickText(c["platform"], "custom"), "title": pickText(c["title"], "导入对话"), "url": str(c["url"]), "model": str(c["model"]),
		"workspaceCwd": str(c["workspaceCwd"]), "tags": texts(c["tags"]), "starred": truth(c["starred"]),
		"createdAt": str(c["createdAt"]), "updatedAt": str(c["updatedAt"]), "messages": messages}, nil
}

// 元数据与消息分开解码，保留每个 mapping 的原始节点顺序，并限制同时驻留的对话数量。
func importWalk(r io.Reader, visit func(raw json.RawMessage, single M) error) (bool, error) {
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
		for decoder.More() {
			if err := decode(&raw); err != nil {
				return err
			}
			if err := visit(raw, nil); err != nil {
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
		// MemoDock 备份仍逐条读取；单线程只保留导入所需字段。
		single := M{}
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
				var raw json.RawMessage
				if e = decode(&raw); e != nil {
					return false, e
				}
				switch key {
				case "id", "title", "model", "createdAt", "updatedAt", "messages", "mapping", "chat_session_id", "chat_messages":
					if !backup && decoder.InputOffset() <= recordLimit {
						var value any
						if e = json.Unmarshal(raw, &value); e != nil {
							return false, e
						}
						single[str(key)] = value
					}
				}
			}
		}
		_, err = decoder.Token()
		if !backup && err == nil {
			if decoder.InputOffset() > recordLimit {
				return false, errors.New("单条对话超过 200 MiB，请拆分后导入")
			}
			err = visit(nil, single)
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
	if detected == "alma" || isAlmaThread(c) {
		return "alma"
	}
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
	linkAlma := format == "alma-link"
	if linkAlma {
		format = "alma"
	}
	summary := M{"detectedFormat": format, "imported": 0, "updated": 0, "skipped": 0, "errors": []string{}}
	fail := func(e error) (M, error) { summary["errors"] = []string{e.Error()}; return summary, nil }
	var assets *importAssets
	var targets []*zip.File
	if zipped {
		var err error
		assets, targets, err = importZip(source, size, format)
		if err != nil {
			return fail(fmt.Errorf("ZIP 解压失败：%w", err))
		}
		if format == "auto" && len(targets) == 1 && targets[0] == assets.names["threads.json"] {
			format = "alma"
			summary["detectedFormat"] = format
		}
		assets.ctx, assets.dir = ctx, s.Dir
	}
	walk := func(fn func(int, json.RawMessage, M) error) (bool, error) {
		total := 0
		visit := func(raw json.RawMessage, single M) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if single != nil && format != "alma" && !isAlmaThread(single) {
				return errors.New("不支持的 JSON 根结构，请确认导出文件来源")
			}
			if single != nil && len(targets) > 1 {
				return errors.New("对话分片必须是 JSON 数组")
			}
			total++
			return fn(total-1, raw, single)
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
	backup, err := walk(func(i int, raw json.RawMessage, sample M) error {
		if format != "auto" {
			if sample != nil && format != "alma" {
				return errors.New("请选择 Alma 或自动识别 / Choose Alma or Auto-detect")
			}
			return nil
		}
		// Alma 备份开头可能有多条空线程，不扩大其他来源的抽样范围。
		if detected == "alma" || i >= 5 && !bytes.Contains(raw, []byte(`"messages"`)) {
			return nil
		}
		if sample == nil && json.Unmarshal(raw, &sample) != nil {
			return nil
		}
		if i < 5 || isAlmaThread(sample) {
			detected = importDetect(sample, detected)
		}
		return nil
	})
	if err != nil {
		return fail(fmt.Errorf("JSON 解析失败：%w", err))
	}
	if backup && format == "alma" {
		return fail(errors.New("所选文件是 MemoDock 备份，不是 Alma 线程 / Expected Alma threads, not a MemoDock backup"))
	}
	if backup {
		format = "memodock"
	} else if format == "auto" {
		format = detected
	}
	summary["detectedFormat"] = format
	count := 0
	var skipped []string
	problems := []string{}
	_, err = walk(func(i int, raw json.RawMessage, c M) error {
		if c == nil && (json.Unmarshal(raw, &c) != nil || c == nil) {
			if format == "alma" {
				skipped = append(skipped, almaItemLabel(nil, i))
			}
			return nil
		}
		var input M
		var parseErr error
		switch format {
		case "memodock":
			input, parseErr = assets.backup(c, count)
			// ZIP 中的来源只用于标记待核对的记录，不授权写入已有对话。
			if zipped && c["platform"] == "custom" && strings.HasPrefix(strings.TrimSpace(str(input["externalId"])), "alma:") &&
				(c["importOrigin"] == "alma" || c["importOrigin"] == "alma-pending") {
				input["importOrigin"] = trustedImportOrigin("alma-pending")
			}
		case "alma":
			input = importAlma(c, linkAlma)
		case "claude":
			input, parseErr = assets.claude(c, count)
		case "gemini":
			input = importGemini(c, i)
		case "chatgpt":
			input, parseErr = assets.chatGPTEntry(c, raw, count)
		default:
			input = importDeepSeek(c, raw, count, format == "generic")
			if format == "generic" && strings.HasPrefix(strings.TrimSpace(str(input["externalId"])), "alma:") {
				input["importOrigin"] = trustedImportOrigin("custom")
			}
		}
		if parseErr == nil && len(maps(input["messages"])) == 0 {
			if format == "alma" {
				skipped = append(skipped, almaItemLabel(c, i))
			}
			return nil
		}
		if parseErr == nil {
			count++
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
			label := pickText(input["title"], c["title"], c["name"], fmt.Sprintf("第 %d 条", i+1))
			if format == "alma" {
				label = almaItemLabel(c, i)
			}
			problems = append(problems, label+": "+parseErr.Error())
		}
		return nil
	})
	// 写入冲突已单独计数，此处只统计解析阶段跳过的项。
	if len(skipped) > 0 {
		summary["skipped"] = integer(summary["skipped"]) + len(skipped)
		problems = append(problems, fmt.Sprintf("跳过 %d 项（非 Alma 线程或缺少有效消息） / Skipped invalid or non-Alma items: %s", len(skipped), strings.Join(skipped, "、")))
	} else if format == "alma" && count == 0 && err == nil {
		problems = append(problems, "未找到 Alma 用户或助手正文 / No Alma user or assistant text found")
	}
	summary["errors"] = problems
	return summary, err
}
