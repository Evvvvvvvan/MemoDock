package backend

import (
	"encoding/base64"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	collectFileLimit    = 10 << 20
	collectMessageLimit = 32 << 20
	collectFileCount    = 32
)

type collectMedia struct {
	files []M
	size  int
}

// 日志中的路径只能用来提取显示名，不能作为本机文件路径或下载地址。
func collectFilename(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "://") || strings.HasPrefix(raw, "data:") {
		return ""
	}
	name := strings.TrimSpace(raw[strings.LastIndexAny(raw, "/\\")+1:])
	if name == "" || name == "." || name == ".." || len(name) > 255 || strings.ContainsAny(name, `:*?"<>|`) {
		return ""
	}
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return ""
		}
	}
	return strings.Clone(name)
}

var codexImagePath = regexp.MustCompile(`[ \t]path="([^"\r\n<>]+)"`)

func (m *collectMedia) codexText(text string) string {
	if strings.HasPrefix(text, "<image ") && strings.HasSuffix(text, ">") {
		if match := codexImagePath.FindStringSubmatch(text); match != nil {
			return collectFilename(match[1])
		}
	}
	if !strings.HasPrefix(text, "# Files mentioned by the user:") {
		return ""
	}
	head, rest, ok := strings.Cut(text, "\n")
	if !ok || strings.TrimSpace(head) != "# Files mentioned by the user:" {
		return ""
	}
	// 文件清单只承认「## 文件名: 绝对路径」且两边同名，正文内的路径不参与采集。
	for line := range strings.SplitSeq(rest, "\n") {
		line = strings.TrimSpace(line)
		if len(m.files) >= collectFileCount || strings.HasPrefix(line, "## My request:") {
			break
		}
		entry, ok := strings.CutPrefix(line, "## ")
		if !ok {
			continue
		}
		name, location, ok := strings.Cut(entry, ": ")
		location = strings.TrimSpace(location)
		if !ok || name == "" || (!path.IsAbs(location) && !filepath.IsAbs(location)) || name != collectFilename(location) {
			continue
		}
		mime := importMime(nil, name, "")
		if strings.EqualFold(path.Ext(name), ".zip") {
			mime = "application/zip"
		}
		m.reference(name, mime)
	}
	return ""
}

func (m *collectMedia) codexImage(name, raw string) {
	header, payload, ok := strings.Cut(raw, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") {
		return
	}
	if name == "" {
		for _, f := range m.files {
			if f["dataUrl"] == nil && strings.HasPrefix(str(f["mimeType"]), "image/") {
				name = str(f["filename"])
				break
			}
		}
	}
	m.inline(name, strings.TrimSuffix(header[len("data:"):], ";base64"), payload)
}

func (m *collectMedia) claudeBlock(b M) {
	source := obj(b["source"])
	mime := str(source["media_type"])
	if source["type"] != "base64" || (b["type"] == "image") != strings.HasPrefix(mime, "image/") {
		return
	}
	name := pickText(b["filename"], b["file_name"], b["name"], source["filename"], source["file_name"], source["name"], b["title"])
	m.inline(name, mime, str(source["data"]))
}

func (m *collectMedia) reference(name, mime string) {
	name = collectFilename(name)
	if name == "" || len(m.files) >= collectFileCount {
		return
	}
	for _, f := range m.files {
		if f["filename"] == name {
			return
		}
	}
	m.files = append(m.files, M{"filename": name, "mimeType": mime})
}

func collectImageType(data []byte) string {
	if len(data) > 12 && string(data[4:12]) == "ftypavif" {
		return "image/avif"
	}
	switch mime := http.DetectContentType(data); mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return mime
	}
	return ""
}

// 单个坏块不能破坏同一条消息或同一会话中的其他附件。
func (m *collectMedia) inline(name, mime, payload string) {
	if mime == "image/jpg" {
		mime = "image/jpeg"
	}
	limit := min(collectFileLimit, collectMessageLimit-m.size)
	if payload == "" || storeExtensions[mime] == "" || mime == "image/svg+xml" || len(payload) > base64.StdEncoding.EncodedLen(limit) {
		return
	}
	if len(m.files) >= collectFileCount && !slices.ContainsFunc(m.files, func(f M) bool {
		return f["filename"] == name && f["dataUrl"] == nil
	}) {
		return
	}
	encoding := base64.StdEncoding
	if len(payload)%4 != 0 {
		encoding = base64.RawStdEncoding
	}
	data, err := encoding.Strict().DecodeString(payload)
	if err != nil {
		return
	}
	switch mime {
	case "application/pdf":
		if http.DetectContentType(data) != mime {
			return
		}
	case "text/plain", "text/markdown":
		if !utf8.Valid(data) || !strings.HasPrefix(http.DetectContentType(data), "text/plain") {
			return
		}
	default:
		if collectImageType(data) != mime {
			return
		}
	}
	m.local(name, mime, data)
}

// 调用方负责核对来源和文件类型，各本地采集器在这里共用限额和去重规则。
func (m *collectMedia) local(name, mime string, data []byte) {
	if len(data) == 0 || len(data) > collectFileLimit || len(data)+m.size > collectMessageLimit {
		return
	}
	name = collectFilename(name)
	base := name
	ext := storeFirst(storeExtensions[mime], "bin")
	if name != "" && path.Ext(name) == "" {
		name += "." + ext
	}
	file := importDataURL(name, mime, data)
	_, encoded, _ := strings.Cut(str(file["dataUrl"]), ",")
	for i, f := range m.files {
		if name != "" && f["filename"] != name && f["filename"] != base {
			continue
		}
		// 落库标识由消息、文件名和原始内容决定，同一文件的不同 MIME 声明不能重复插入。
		if _, prev, ok := strings.Cut(str(f["dataUrl"]), ","); ok && prev == encoded {
			return
		}
		// 用同名的内联内容补齐清单中的占位项，避免一张图显示两次。
		if f["dataUrl"] == nil && name != "" {
			m.files[i] = file
			m.size += len(data)
			return
		}
	}
	if len(m.files) >= collectFileCount {
		return
	}
	if name == "" {
		prefix := "document-"
		if strings.HasPrefix(mime, "image/") {
			prefix = "image-"
		}
		file["filename"] = prefix + strconv.Itoa(len(m.files)+1) + "." + ext
	}
	m.size += len(data)
	m.files = append(m.files, file)
}

func (m *collectMedia) placeholder() string {
	for _, f := range m.files {
		if !strings.HasPrefix(str(f["mimeType"]), "image/") {
			return "[附件消息]"
		}
	}
	return "[图片消息]"
}
