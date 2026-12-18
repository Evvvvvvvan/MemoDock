package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// AttachmentHTML 供桌面预览和本地下载共用，任一类型标记为网页即按主动内容处理。
func AttachmentHTML(name, mime string) bool {
	typ, _, _ := strings.Cut(mime, ";")
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case "text/html", "application/xhtml+xml":
		return true
	}
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(name))) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

// 旧版反重力消息可能包含上传路径。只允许当前会话中同名附件路径改为显示名的差异。
func sameAgentAttachmentBody(platform, source string, old, msg M) bool {
	if old["content"] == msg["content"] {
		return true
	}
	if platform != "antigravity" || msg["role"] != "user" || !filepath.IsAbs(source) {
		return false
	}
	dir := filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(source))), ".user_uploaded")
	body := str(old["content"])
	for _, file := range maps(msg["attachments"]) {
		name := str(file["filename"])
		if name != "" && name == collectFilename(name) {
			body = strings.ReplaceAll(body, filepath.Join(dir, name), name)
		}
	}
	return body == msg["content"]
}

// 仅处理明确选定的单个占位项，文件路径与校验值均由调用方确认，不从消息正文推导。
func (s *Store) recoverAttachment(id, path string, size int64, digest string) error {
	if size <= 0 || size > collectMessageLimit || !zipDigest.MatchString(digest) {
		return errors.New("请选择不超过 32 MiB 且已核对摘要的本地文件")
	}
	return s.recoverLocalFile(id, path, size, digest)
}

func (s *Store) recoverSelectedAttachment(id, path string) (M, error) {
	if err := s.recoverLocalFile(id, path, 0, ""); err != nil {
		return nil, err
	}
	return s.Attachment(id)
}

func (s *Store) recoverLocalFile(id, path string, expectedSize int64, expectedDigest string) error {
	if !filepath.IsAbs(path) || path != filepath.Clean(path) {
		return errors.New("请选择本地文件")
	}
	a, err := s.Attachment(id)
	if err != nil {
		return err
	}
	if a == nil || str(a["localPath"]) != "" || integer(a["sizeBytes"]) != 0 {
		return errors.New("附件不存在或已补全")
	}
	name := str(a["filename"])
	if name == "" || name != collectFilename(name) || filepath.Base(path) != name {
		return errors.New("请选择与附件同名的文件")
	}
	limit := collectMessageLimit
	if expectedSize > 0 {
		limit = int(expectedSize)
	}
	data := readLocalMedia(filepath.VolumeName(path)+string(filepath.Separator), path, limit)
	size := int64(len(data))
	if size == 0 || expectedSize > 0 && size != expectedSize {
		return errors.New("文件无法读取、大小不符或路径包含符号链接，请选择 32 MiB 内的非空原件")
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if expectedDigest != "" && digest != expectedDigest {
		return errors.New("所选文件内容已变化，请重新核对")
	}
	// 缺失附件的占位摘要按来源、名称和消息生成，不能当作原件的内容摘要。
	placeholder := hash(str(a["sourceUrl"]) + ":" + name + ":" + str(a["messageId"]))
	if a["sha256"] != placeholder && a["sha256"] != digest {
		return errors.New("所选文件与已知的附件摘要不一致")
	}
	ext := strings.ToLower(filepath.Ext(name))
	detected, _, _ := strings.Cut(http.DetectContentType(data), ";")
	switch ext {
	case ".html", ".htm":
		if detected != "text/html" {
			return errors.New("文件与 HTML 类型不符")
		}
		ext = ".bin"
	case ".zip":
		if detected != "application/zip" {
			return errors.New("文件与 ZIP 类型不符")
		}
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif":
		detected = collectImageType(data)
		if detected == "" || importMime(nil, name, "") != detected {
			return errors.New("图片格式与文件名不符")
		}
	default:
		detected = collectDocumentType(name, data)
		if detected == "" {
			return errors.New("文件类型不支持或与文件名不符")
		}
	}
	dir := filepath.Join(s.Dir, "attachments")
	dest := filepath.Join(dir, digest+ext)
	return s.Transaction(func(tx *Store) error {
		changed, err := tx.Changes(`UPDATE attachments SET sha256=?,size_bytes=?,mime_type=?,local_path=?
			WHERE id=? AND message_id=? AND filename=? AND sha256=? AND local_path='' AND size_bytes=0`,
			digest, size, detected, dest, id, a["messageId"], name, a["sha256"])
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("附件已变化，请刷新后重试")
		}
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			return errors.New("附件目录无效")
		}
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			existing := readLocalMedia(dir, dest, int(size))
			if int64(len(existing)) != size || sha256.Sum256(existing) != sum {
				return errors.New("归档中已有同名但内容不同的文件")
			}
			return nil
		}
		return writeAtomic(dest, data)
	})
}
