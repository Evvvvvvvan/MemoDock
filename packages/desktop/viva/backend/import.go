package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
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
	entries []*zip.File
	exact   map[string]*zip.File
	names   map[string]*zip.File
}

func importZip(data []byte) (*importAssets, *zip.File, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, err
	}
	assets := &importAssets{exact: map[string]*zip.File{}, names: map[string]*zip.File{}}
	var target *zip.File
	priority := 5
	for _, f := range reader.File {
		key := strings.TrimLeft(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if strings.HasPrefix(key, "__MACOSX/") || strings.HasSuffix(key, "/") {
			continue
		}
		assets.entries = append(assets.entries, f)
		assets.exact[key] = f
		base := strings.ToLower(path.Base(key))
		if assets.names[base] == nil {
			assets.names[base] = f
		}
		if !strings.HasSuffix(base, ".json") {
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
	if target == nil {
		return nil, nil, errors.New("ZIP 压缩包内未找到可识别的 JSON 数据文件")
	}
	return assets, target, nil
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
		for _, f := range assets.entries {
			base := strings.ToLower(path.Base(strings.ReplaceAll(f.Name, "\\", "/")))
			if strings.HasSuffix(base, ".json") {
				continue
			}
			if base == prefix || strings.HasPrefix(base, prefix+".") || strings.HasPrefix(base, prefix+"-") || strings.HasPrefix(base, prefix+"_") {
				return f
			}
			if fallback == nil && strings.Contains(base, prefix) {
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

func importAsset(file *zip.File, name, mime, fallback, hashExpected string) (M, error) {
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
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("单个附件超过 200 MiB")
	}
	if zipDigest.MatchString(hashExpected) {
		digest := sha256.Sum256(data)
		if !strings.EqualFold(hex.EncodeToString(digest[:]), hashExpected) {
			return nil, errors.New("附件内容与归档摘要不一致")
		}
	}
	if mime == "" {
		mime = importMime(data, name, fallback)
	}
	return importDataURL(name, mime, data), nil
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
				file, err = importAsset(f, name, mime, "", str(a["sha256"]))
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
func importWalk(r io.Reader, visit func(i int, raw json.RawMessage) error) (bool, error) {
	decoder := json.NewDecoder(r)
	root, err := decoder.Token()
	if err != nil {
		return false, err
	}
	readItems := func() error {
		var raw json.RawMessage
		for i := 0; decoder.More(); i++ {
			if err := decoder.Decode(&raw); err != nil {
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
				if e = decoder.Decode(&ignored); e != nil {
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
func importDetect(samples []M) string {
	chat, deep, gemini := false, false, false
	for _, c := range samples {
		if array(c["chat_messages"]) != nil {
			return "claude"
		}
		if importGeminiEntry(c) {
			gemini = true
		}
		if _, ok := c["chat_session_id"]; ok {
			deep = true
		}
		if mapping := obj(c["mapping"]); mapping != nil {
			chat = true
			for _, node := range mapping {
				if obj(obj(node)["message"])["fragments"] != nil {
					deep = true
					break
				}
			}
		}
	}
	switch {
	case gemini:
		return "gemini"
	case deep:
		return "deepseek"
	case chat:
		return "chatgpt"
	default:
		return "generic"
	}
}

func (s *Store) Import(name, format string, data []byte) (M, error) {
	if format == "" {
		format = "auto"
	}
	summary := M{"detectedFormat": format, "imported": 0, "updated": 0, "skipped": 0, "errors": []string{}}
	fail := func(e error) (M, error) { summary["errors"] = []string{e.Error()}; return summary, nil }
	var assets *importAssets
	var target *zip.File
	if strings.HasSuffix(strings.ToLower(name), ".zip") || bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		var err error
		assets, target, err = importZip(data)
		if err != nil {
			return fail(fmt.Errorf("ZIP 解压失败：%w", err))
		}
	}
	walk := func(fn func(int, json.RawMessage) error) (bool, error) {
		if target == nil {
			return importWalk(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))), fn)
		}
		file, e := target.Open()
		if e != nil {
			return false, e
		}
		defer file.Close()
		return importWalk(file, fn)
	}
	// 先验证完整 JSON 和 ZIP 校验和，避免在损坏尾部以前写入部分会话。
	var samples []M
	backup, err := walk(func(i int, raw json.RawMessage) error {
		if format == "auto" && i < 5 {
			var sample M
			if json.Unmarshal(raw, &sample) == nil {
				samples = append(samples, sample)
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
		format = importDetect(samples)
	}
	samples = nil
	summary["detectedFormat"] = format
	count := 0
	problems := []string{}
	_, err = walk(func(i int, raw json.RawMessage) error {
		var c M
		if json.Unmarshal(raw, &c) != nil || c == nil {
			return nil
		}
		var input M
		var parseErr error
		switch format {
		case "memodock":
			input, parseErr = assets.backup(c, count)
		case "claude":
			input, parseErr = assets.claude(c, count)
		case "gemini":
			input = importGemini(c, i)
		case "chatgpt":
			input, parseErr = assets.chatGPTEntry(c, raw, count)
		default:
			input = importDeepSeek(c, raw, count, format == "generic")
		}
		if parseErr == nil && len(maps(input["messages"])) == 0 {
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
			problems = append(problems, pickText(input["title"], c["title"], c["name"], fmt.Sprintf("第 %d 条", i+1))+": "+parseErr.Error())
		}
		return nil
	})
	summary["errors"] = problems
	return summary, err
}
