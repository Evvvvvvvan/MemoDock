package backend

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var zipForbidden = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)
var zipWhitespace = regexp.MustCompile(`\s+`)
var zipDigest = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)

func zipMarkdownName(c M) string {
	slug := zipWhitespace.ReplaceAllString(zipForbidden.ReplaceAllString(pickText(c["title"], "untitled"), "-"), "-")
	slug = importPrefix(slug, 60)
	date := importPrefix(pickText(c["updatedAt"], "unknown"), 10)
	platform := str(c["platform"])
	if platform == "." || platform == ".." || platform == "" || zipForbidden.MatchString(platform) {
		platform = "custom"
	}
	return "markdown/" + platform + "/" + zipForbidden.ReplaceAllString(date+"-"+slug+"-"+importPrefix(str(c["id"]), 6), "-") + ".md"
}
func zipAssetName(a M) string {
	ext := pickText(strings.TrimPrefix(filepath.Ext(str(a["localPath"])), "."), strings.TrimPrefix(filepath.Ext(str(a["filename"])), "."), storeExtensions[str(a["mimeType"])])
	ext = strings.ToLower(ext)
	if !safeStoreExt.MatchString(ext) {
		ext = "bin"
	}
	return "attachments/" + str(a["sha256"]) + "." + ext
}

type zipContextWriter struct {
	context.Context
	dest io.Writer
}

func (w zipContextWriter) Write(p []byte) (int, error) {
	if err := w.Err(); err != nil {
		return 0, err
	}
	return w.dest.Write(p)
}

type zipAsset struct{ name, path, digest string }

func (a zipAsset) write(ctx context.Context, root *os.Root, archive *zip.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	file, err := root.Open(a.path)
	if err != nil {
		return fmt.Errorf("本地附件缺失或无法读取，请检查附件后重新导出。%w", err)
	}
	defer file.Close()
	if st, e := file.Stat(); e != nil || !st.Mode().IsRegular() {
		return errors.New("本地附件不是可读取的文件")
	}
	out, err := archive.CreateHeader(&zip.FileHeader{Name: a.name, Method: zip.Store})
	if err != nil {
		return err
	}
	digest := sha256.New()
	if _, err = io.Copy(zipContextWriter{ctx, io.MultiWriter(out, digest)}, file); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != a.digest {
		return errors.New("附件内容已变更，请重新同步后导出。")
	}
	return nil
}

// 导出期间保持独立只读快照。正文逐篇写入，常驻内存只保存 ID 和去重后的附件索引。
func (s *Store) ExportZIP(ctx context.Context, ids []string, w io.Writer) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	snap, err := OpenSnapshot(s.Dir)
	if err != nil {
		return err
	}
	defer func() {
		if snap != nil {
			err = errors.Join(err, snap.Close())
		}
		if errors.Is(err, diskFull) {
			err = errors.New("导出临时空间不足，请分批导出或释放空间。")
		}
	}()
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	rows, err := snap.Query("SELECT id FROM conversations ORDER BY updated_at DESC")
	if err != nil {
		return err
	}
	var ordered []string
	var assets []zipAsset
	packed := map[string]bool{}
	estimate := int64(1024)
	base := filepath.Join(s.Dir, "attachments")
	for _, row := range rows {
		if e := ctx.Err(); e != nil {
			return e
		}
		id := str(row["id"])
		if len(selected) > 0 && !selected[id] {
			continue
		}
		c, e := snap.Conversation(id)
		if e != nil {
			return e
		}
		ordered = append(ordered, id)
		estimate += int64(len(jsonText(c)) + len(ExportMarkdown(c)) + 128 + 2*len(zipMarkdownName(c)))
		for _, msg := range maps(c["messages"]) {
			for _, a := range maps(msg["attachments"]) {
				file := str(a["localPath"])
				if file == "" {
					continue
				}
				digest := str(a["sha256"])
				rel, e := filepath.Rel(base, file)
				if e != nil || !filepath.IsLocal(rel) || !zipDigest.MatchString(digest) {
					return errors.New("附件路径或摘要无效，请重新同步后导出")
				}
				name := zipAssetName(a)
				estimate += int64(len(name) + 16)
				if packed[name] {
					continue
				}
				packed[name] = true
				estimate += int64(integer(a["sizeBytes"]) + 128 + 2*len(name))
				assets = append(assets, zipAsset{name, rel, digest})
			}
		}
	}
	if file, ok := w.(*os.File); ok {
		available, e := zipAvailableSpace(file)
		if e != nil {
			return e
		}
		if uint64(estimate) > available {
			return fmt.Errorf("导出临时空间不足，预计需要 %d MB，请分批导出或释放空间。", (estimate+1048575)/1048576)
		}
	}
	archive := zip.NewWriter(zipContextWriter{ctx, w})
	backup, err := archive.Create("backup.json")
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(backup, `{"format":"memodock-backup","version":2,"exportedAt":%q,"count":%d,"attachmentCount":%d,"conversations":[`, now(), len(ordered), len(assets)); err != nil {
		return err
	}
	enc := json.NewEncoder(backup)
	enc.SetEscapeHTML(false)
	for i, id := range ordered {
		if e := ctx.Err(); e != nil {
			return e
		}
		c, e := snap.Conversation(id)
		if e != nil {
			return e
		}
		for _, msg := range maps(c["messages"]) {
			for _, a := range maps(msg["attachments"]) {
				if str(a["localPath"]) != "" {
					a["zipPath"] = zipAssetName(a)
				}
			}
		}
		if i > 0 {
			if _, e = io.WriteString(backup, ","); e != nil {
				return e
			}
		}
		if e = enc.Encode(c); e != nil {
			return e
		}
	}
	if _, err = io.WriteString(backup, "]}"); err != nil {
		return err
	}
	for _, id := range ordered {
		if e := ctx.Err(); e != nil {
			return e
		}
		c, e := snap.Conversation(id)
		if e != nil {
			return e
		}
		out, e := archive.Create(zipMarkdownName(c))
		if e != nil {
			return e
		}
		if _, e = io.WriteString(out, ExportMarkdown(c)); e != nil {
			return e
		}
	}
	err = snap.Close()
	snap = nil
	if err != nil {
		return err
	}
	if len(assets) > 0 {
		root, e := os.OpenRoot(base)
		if e != nil {
			return e
		}
		defer root.Close()
		for _, a := range assets {
			if e = a.write(ctx, root, archive); e != nil {
				return e
			}
		}
	}
	if err = archive.Close(); err != nil {
		return err
	}
	return ctx.Err()
}
