package backend

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Pi 和 omp 共用 session/message 结构。omp 还会在会话头前写入标题，
// 并在同目录存放变更日志；不能把工具回执或旁路日志当作对话。
func piSessionDirectory(home, agent string) (string, bool) {
	if agent == "omp" {
		return filepath.Join(home, ".omp", "agent", "sessions"), false
	}
	return piDirectory(home)
}

func readOmpArchive(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	r, err := gzip.NewReader(file)
	if err != nil {
		return nil, errLogGap
	}
	defer r.Close()
	const limit = 256 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(data) > limit {
		return nil, errLogGap
	}
	return data, nil
}

// omp 优先按临时目录、用户目录的相对路径定位项目，其他目录沿用绝对路径编码。
func piProjectDir(cwd, home, agent string) string {
	encode := strings.NewReplacer("/", "-", "\\", "-", ":", "-")
	if agent == "omp" {
		for _, base := range []string{os.TempDir(), home} {
			root, err := filepath.EvalSymlinks(base)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(root, cwd)
			if err != nil || !filepath.IsLocal(rel) || strings.HasPrefix(rel, "..") {
				continue
			}
			if rel == "." {
				rel = ""
			}
			if base == os.TempDir() {
				if rel == "" {
					return "-tmp"
				}
				return "-tmp-" + encode.Replace(rel)
			}
			return "-" + encode.Replace(rel)
		}
	}
	return "--" + encode.Replace(strings.TrimLeft(cwd, "/\\")) + "--"
}

// omp 会在原位改写标题，首行必须连换行恰好占 256 字节。按序列化后的长度截断，保留完整字符。
func ompTitleLine(title, stamp string) ([]byte, error) {
	slot := M{"type": "title", "v": 1, "source": "user", "updatedAt": stamp, "pad": ""}
	for {
		slot["title"] = title
		line, err := json.Marshal(slot)
		if err != nil {
			return nil, err
		}
		if len(line) < 256 {
			slot["pad"] = strings.Repeat(" ", 255-len(line))
			return json.Marshal(slot)
		}
		_, size := utf8.DecodeLastRuneInString(title)
		if size == 0 {
			return nil, errSessionLayout
		}
		title = title[:len(title)-size]
	}
}
