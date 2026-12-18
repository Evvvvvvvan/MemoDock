package backend

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

var errCodexFolder = errors.New("请先在本机 Codex 创建会话，并确认目录位于本地磁盘且不含链接")
var errCodexHistory = errors.New("Codex 会话已变更或不完整，请先检查已有记录")

// 从盘符逐层打开目录，排除网络盘、设备路径、目录链接和挂载点。
func openCodexDirectory(path string, createDate string) (*os.Root, error) {
	path = filepath.Clean(path)
	volume := filepath.VolumeName(path)
	if !filepath.IsAbs(path) || len(volume) != 2 || strings.Contains(path[2:], ":") {
		return nil, errCodexFolder
	}
	drive, err := windows.UTF16PtrFromString(path[:3])
	if err != nil || windows.GetDriveType(drive) != windows.DRIVE_FIXED {
		return nil, errCodexFolder
	}
	root, err := os.OpenRoot(path[:3])
	if err != nil {
		return nil, err
	}
	for index, part := range []string{path[3:], createDate} {
		if part == "" {
			continue
		}
		for name := range strings.SplitSeq(part, string(filepath.Separator)) {
			if index == 1 {
				if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
					root.Close()
					return nil, err
				}
			}
			info, err := root.Lstat(name)
			if err != nil || !info.IsDir() || isReparsePoint(info) {
				root.Close()
				return nil, errCodexFolder
			}
			next, err := root.OpenRoot(name)
			root.Close()
			if err != nil {
				return nil, err
			}
			root = next
			if opened, err := root.Stat("."); err != nil || !os.SameFile(info, opened) {
				root.Close()
				return nil, errCodexFolder
			}
		}
	}
	return root, nil
}

func isReparsePoint(st os.FileInfo) bool {
	info, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return !ok || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func localTransferDirectory(path string) bool {
	dir, err := openCodexDirectory(path, "")
	if err != nil {
		return false
	}
	return dir.Close() == nil
}

func codexHome() string {
	if dir := customCodexHome(); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

func codexAvailable() bool {
	return localTransferDirectory(filepath.Join(codexHome(), "sessions"))
}

var providerLine = regexp.MustCompile(`^model_provider\s*=\s*(?:"([A-Za-z0-9_.-]+)"|'([A-Za-z0-9_.-]+)')\s*(?:#.*)?$`)

// Codex的索引列表按当前提供方过滤。只取本机顶层的提供方标识，不拷贝配置内容。
func codexProvider(home string) (string, error) {
	root, err := openCodexDirectory(home, "")
	if err != nil {
		return "", err
	}
	defer root.Close()
	const name = "config.toml"
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return "openai", nil
	}
	if err != nil || !info.Mode().IsRegular() || isReparsePoint(info) {
		return "", errCodexFolder
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		return "", errCodexFolder
	}
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(lines.Text(), "\ufeff"))
		if strings.HasPrefix(line, "[") {
			break
		}
		if match := providerLine.FindStringSubmatch(line); match != nil {
			return match[1] + match[2], nil
		}
	}
	return "openai", lines.Err()
}

// 回读时核对模型上下文和可见消息，已有会话允许在导入段之后继续追加用户对话。
func verifyCodexRollout(dir *os.Root, name, id, cwd, provider string, source transferTranscript) error {
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || isReparsePoint(info) {
		return errCodexHistory
	}
	f, err := dir.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return errCodexHistory
	}
	dec := json.NewDecoder(f)
	read := func(kind string) M {
		var row M
		if dec.Decode(&row) != nil || row["type"] != kind {
			return nil
		}
		return obj(row["payload"])
	}
	meta := read("session_meta")
	if meta["id"] != id || meta["session_id"] != id || meta["originator"] != source.origin ||
		meta["memodock_import"] != true || !strings.EqualFold(str(meta["cwd"]), cwd) {
		return errCodexHistory
	}
	if meta["model_provider"] != provider {
		return errors.New("已有会话的模型提供方不同，请在原 Codex 配置下打开")
	}
	for i, line := range source.lines {
		event := "agent_message"
		if line.role == "user" {
			event = "user_message"
			if i > 0 && read("event_msg")["type"] != "task_complete" {
				return errCodexHistory
			}
			if read("event_msg")["type"] != "task_started" {
				return errCodexHistory
			}
		}
		item, visible := read("response_item"), read("event_msg")
		if item["type"] != "message" || item["role"] != line.role || collectText(item["content"]) != line.text ||
			visible["type"] != event || visible["message"] != line.text {
			return errCodexHistory
		}
	}
	if read("event_msg")["type"] != "task_complete" {
		return errCodexHistory
	}
	return nil
}

// 不启动客户端或修改索引。Codex读取会话列表时自行扫描本地记录并维护索引。
func importLocalCodex(ctx context.Context, cwd string, source transferTranscript) (M, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cwd = filepath.Clean(cwd)
	created, err := time.Parse(time.RFC3339Nano, str(source.conv["createdAt"]))
	if err != nil {
		return nil, errors.New("无法识别原会话的创建时间")
	}
	// 文件名固定在原始会话日期，同一项目和正文即使跨日重试也只对应一个目标。
	key := hash(source.origin + "\x00" + strings.ToUpper(cwd))
	id := key[:8] + "-" + key[8:12] + "-8" + key[13:16] + "-8" + key[17:20] + "-" + key[20:32]
	name := "rollout-" + created.UTC().Format("2006-01-02T15-04-05-") + id + ".jsonl"
	home := codexHome()
	provider, err := codexProvider(home)
	if err != nil {
		return nil, err
	}
	dir, err := openCodexDirectory(filepath.Join(home, "sessions"), filepath.FromSlash(created.UTC().Format("2006/01/02")))
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	archive := filepath.Join(home, "archived_sessions")
	if info, err := os.Lstat(archive); err == nil {
		if !info.IsDir() || isReparsePoint(info) {
			return nil, errCodexFolder
		}
		if _, err := os.Lstat(filepath.Join(archive, name)); !errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("Codex 中已存在归档记录，请先检查归档会话")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	// 临时文件在同一目录写完后才建立正式文件名。硬链接不会覆盖并发创建的会话。
	tmp := ".memodock-" + importUUID() + ".tmp"
	f, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	defer dir.Remove(tmp)
	meta := M{"id": id, "session_id": id, "timestamp": now(), "cwd": cwd, "originator": source.origin,
		"source": "cli", "model_provider": provider, "cli_version": version, "history_mode": "legacy", "memodock_import": true}
	err = encodeRollout(f, meta, source.lines)
	if err = errors.Join(err, f.Sync(), f.Close(), ctx.Err()); err != nil {
		return nil, err
	}
	err = dir.Link(tmp, name)
	existing := errors.Is(err, os.ErrExist)
	if err != nil && !existing {
		return nil, err
	}
	if err = verifyCodexRollout(dir, name, id, cwd, provider, source); err != nil {
		return nil, err
	}
	return M{"id": id, "count": len(source.lines), "masked": source.masked, "existing": existing, "named": false}, nil
}
