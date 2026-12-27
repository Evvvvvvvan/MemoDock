package backend

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var collectMimeFormat = regexp.MustCompile(`^[a-z0-9.+_-]{1,32}/[a-z0-9.+_-]{1,100}$`)

func defaultAntigravityBrain(home, brain string) bool {
	for _, name := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
		if filepath.Clean(brain) == filepath.Join(home, ".gemini", name, "brain") {
			return true
		}
	}
	profile := filepath.Join(home, ".antigravity", "p")
	rel, err := filepath.Rel(profile, brain)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	return len(parts) == 4 && parts[0] != "" && !strings.HasPrefix(parts[0], ".") && parts[1] == ".gemini" && (parts[2] == "antigravity" || parts[2] == "antigravity-cli" || parts[2] == "antigravity-ide") && parts[3] == "brain"
}

func collectDeclaredMime(mime string) string {
	mime = strings.ToLower(strings.TrimSpace(mime))
	if mime == "image/jpg" {
		return "image/jpeg"
	}
	if !collectMimeFormat.MatchString(mime) {
		return "application/octet-stream"
	}
	return mime
}

// 从可信用户目录逐级打开，日志和原件都不能经由符号链接指向其他会话。
func openAgentFile(home, path string) *os.File {
	rel, err := filepath.Rel(home, path)
	if err != nil || !filepath.IsLocal(rel) || filepath.Join(home, rel) != path {
		return nil
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil
	}
	defer func() { root.Close() }()
	for dir := range strings.SplitSeq(filepath.Dir(rel), string(filepath.Separator)) {
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			return nil
		}
		next, err := root.OpenRoot(dir)
		if err != nil {
			return nil
		}
		root.Close()
		root = next
		if opened, err := root.Stat("."); err != nil || !os.SameFile(info, opened) {
			return nil
		}
	}
	name := filepath.Base(rel)
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil
	}
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil
	}
	return f
}

func readAgentMedia(home, log, path string, limit int) []byte {
	if limit <= 0 {
		return nil
	}
	source := openAgentFile(home, log)
	if source == nil {
		return nil
	}
	source.Close()
	return readLocalMedia(home, path, limit)
}

func readLocalMedia(home, path string, limit int) []byte {
	f := openAgentFile(home, path)
	if f == nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() <= 0 || info.Size() > int64(limit) {
		return nil
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(f, data); err != nil {
		return nil
	}
	if after, err := f.Stat(); err != nil || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return nil
	}
	return data
}

// 只识别可归档的格式。压缩容器仅核对目录，不展开其中的文件。
func collectDocumentType(name string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(name))
	detected := http.DetectContentType(data)
	switch ext {
	case ".pdf":
		if detected == "application/pdf" {
			return detected
		}
	case ".mp4":
		if detected == "video/mp4" {
			return detected
		}
	case ".md", ".txt":
		if utf8.Valid(data) && strings.HasPrefix(detected, "text/plain") {
			return importMime(nil, name, "")
		}
	case ".zip", ".docx", ".xlsx", ".pptx":
		if detected != "application/zip" {
			return ""
		}
		reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return ""
		}
		if ext == ".zip" {
			return detected
		}
		main := map[string]string{".docx": "word/document.xml", ".xlsx": "xl/workbook.xml", ".pptx": "ppt/presentation.xml"}[ext]
		types, body := false, false
		for _, file := range reader.File {
			if strings.EqualFold(filepath.Base(file.Name), "vbaProject.bin") {
				return ""
			}
			types = types || file.Name == "[Content_Types].xml"
			body = body || file.Name == main
		}
		if types && body {
			return "application/vnd.openxmlformats-officedocument." + map[string]string{
				".docx": "wordprocessingml.document", ".xlsx": "spreadsheetml.sheet", ".pptx": "presentationml.presentation",
			}[ext]
		}
	}
	return ""
}

// 反重力可能将用户上传的 PNG 转存为 JPEG，实际图片类型以文件头为准。
func (m *collectMedia) antigravityUpload(log, text string, item M, allowedRoots ...string) string {
	raw := str(item["uri"])
	if raw == "" {
		return text
	}
	path := raw
	local := filepath.IsAbs(path)
	if !local {
		u, err := url.Parse(raw)
		if err != nil {
			return strings.ReplaceAll(text, raw, "[附件]")
		}
		path = u.Path
		local = u.Scheme == "file" && u.Host == "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
	}
	if local {
		path = collectFilePath(path)
	}
	name := collectFilename(path)
	if name == "" {
		name = "attachment-" + strconv.Itoa(len(m.files)+1)
	}
	text = strings.ReplaceAll(text, raw, name)
	if local && path != raw && filepath.IsAbs(path) {
		text = strings.ReplaceAll(text, path, name)
	}
	if len(m.files) >= collectFileCount {
		return text
	}
	session := filepath.Dir(filepath.Dir(filepath.Dir(log)))
	home, err := os.UserHomeDir()
	brain := filepath.Dir(session)
	allowed := ""
	if len(allowedRoots) > 0 {
		allowed = allowedRoots[0]
	}
	if allowed == "" {
		if !defaultAntigravityBrain(home, brain) {
			allowed = ""
		} else {
			allowed = brain
		}
	}
	if !local || err != nil || brain != filepath.Clean(allowed) ||
		filepath.Dir(log) != filepath.Join(session, ".system_generated/logs") ||
		path != filepath.Join(session, ".user_uploaded", name) {
		m.reference(name, collectDeclaredMime(str(item["mime_type"])))
		return text
	}
	var data []byte
	var mime string
	limit := min(collectFileLimit, collectMessageLimit-m.size)
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif":
		data = readAgentMedia(allowed, log, path, limit)
		mime = collectImageType(data)
	case ".pdf", ".mp4", ".md", ".txt", ".zip", ".xlsx", ".docx", ".pptx":
		data = readAgentMedia(allowed, log, path, limit)
		mime = collectDocumentType(name, data)
	}
	if len(data) > 0 && mime != "" {
		m.local(name, mime, data)
	} else {
		m.reference(name, collectDeclaredMime(str(item["mime_type"])))
	}
	return text
}

// DSH 用户事件引用内容寻址的共享对象，绝不按附件显示名拼接本机路径。
func readDSHUpload(log, session string, item M, limit int) []byte {
	digest, ok := strings.CutPrefix(str(item["attachmentId"]), "sha256:")
	size := integer(item["bytes"])
	if !ok || !zipDigest.MatchString(digest) || !dshInt(item["bytes"]) || size <= 0 || size > limit {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil || !dshSession.MatchString(filepath.Base(log)) || filepath.Base(filepath.Dir(log)) != session {
		return nil
	}
	rel, err := filepath.Rel(filepath.Join(home, ".dsh/sessions"), log)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	path := filepath.Join(home, ".dsh/attachments/v1/objects", digest[:2], digest)
	data := readAgentMedia(home, log, path, size)
	if len(data) != size {
		return nil
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != digest {
		return nil
	}
	return data
}

func (m *collectMedia) dshUpload(log, session, kind string, item M) {
	if len(m.files) >= collectFileCount || item == nil {
		return
	}
	name := collectFilename(str(item["name"]))
	if name == "" {
		name = "attachment-" + strconv.Itoa(len(m.files)+1)
	}
	mime := collectDeclaredMime(str(item["mediaType"]))
	data := readDSHUpload(log, session, item, min(collectFileLimit, collectMessageLimit-m.size))
	var detected string
	if kind == "image" {
		detected = collectImageType(data)
	} else {
		detected = collectDocumentType(name, data)
	}
	if len(data) > 0 && detected == mime {
		if kind == "image" && importMime(nil, name, "") != detected {
			name = strings.TrimSuffix(name, filepath.Ext(name)) + "." + storeExtensions[detected]
		}
		m.local(name, mime, data)
	} else {
		m.reference(name, mime)
	}
}
