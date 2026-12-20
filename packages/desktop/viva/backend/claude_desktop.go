package backend

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var errClaudeIndex = errors.New("无法核对 Claude 桌面端会话列表。请在 Claude 的 Code 页确认当前项目，再重试。")

// 桌面端按账号和工作区区分 Code 列表。命令行的自定义目录不能自动关联到默认账号。
func claudeDesktopDir(projects string) string {
	home, err := os.UserHomeDir()
	if err != nil || !sameProject(projects, filepath.Join(home, ".claude", "projects")) {
		return ""
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	var selected string
	for _, app := range []string{"Claude", "Claude-3p"} {
		base := filepath.Join(config, app)
		settings, _, err := sessionIndex(filepath.Join(base, "config.json"))
		if err != nil {
			continue
		}
		account := str(settings["lastKnownAccountUuid"])
		if !threadUUID.MatchString(account) {
			continue
		}
		root := filepath.Join(base, "claude-code-sessions", account)
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		var folders []string
		for _, entry := range entries {
			if entry.IsDir() && threadUUID.MatchString(entry.Name()) {
				folders = append(folders, filepath.Join(root, entry.Name()))
			}
		}
		if len(folders) == 0 {
			continue
		}
		if selected != "" {
			return ""
		}
		selected = folders[0]
		if len(folders) > 1 {
			log := filepath.Join(base, "logs", "main.log")
			if runtime.GOOS == "darwin" {
				log = filepath.Join(home, "Library", "Logs", app, "main.log")
			}
			selected = loadedClaudeFolder(log, folders)
			if selected == "" {
				return ""
			}
		}
		// 索引目录必须已经存在，不能跟随目录链接把标题写到其他位置。
		for dir := selected; dir != config; dir = filepath.Dir(dir) {
			if st, err := os.Lstat(dir); err != nil || !st.IsDir() || dir == filepath.Dir(dir) {
				return ""
			}
		}
	}
	return selected
}

// 多工作区只接受桌面端最近一次明确加载的目录。只与已验证的候选路径比对，不按文件数量或修改时间猜测。
func loadedClaudeFolder(log string, folders []string) string {
	st, err := os.Lstat(log)
	if err != nil || !st.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(log)
	if err != nil {
		return ""
	}
	defer f.Close()
	n := min(st.Size(), 4<<20)
	tail, err := io.ReadAll(io.NewSectionReader(f, st.Size()-n, n))
	if err != nil {
		return ""
	}
	const marker = " persisted sessions from "
	for len(tail) > 0 {
		i := bytes.LastIndex(tail, []byte(marker))
		if i < 0 {
			break
		}
		line, _, _ := bytes.Cut(tail[i+len(marker):], []byte("\n"))
		tail = tail[:i]
		// Cowork 和 Code 共用日志，只有 Code 目录能证明当前会话列表归属。
		path := strings.TrimSpace(string(line))
		if !strings.Contains(filepath.ToSlash(path), "/claude-code-sessions/") {
			continue
		}
		for _, folder := range folders {
			if len(path) >= len(folder) && sameProject(path[:len(folder)], folder) &&
				(len(path) == len(folder) || strings.HasPrefix(path[len(folder):], " (")) {
				return folder
			}
		}
		return ""
	}
	return ""
}

func (e localSession) installClaude(path string, data []byte) (M, error) {
	dir := claudeDesktopDir(e.root)
	var desktop M
	var register func() error
	if dir != "" {
		register = func() error {
			var err error
			desktop, err = e.registerClaudeSession(dir)
			return err
		}
	}
	result, err := e.installFile(path, data, e.lines, register)
	if err != nil {
		return nil, err
	}
	result["desktopId"] = str(desktop["sessionId"])
	if desktop != nil {
		result["title"], _ = maskSecrets(pickText(desktop["title"], e.title))
		result["desktopNeedsRefresh"] = claudeNeedsRefresh(desktop)
	}
	return result, nil
}

// 运行中的 Claude 会沿用启动时的列表。已被它实际选中过的记录可直接定位。
func claudeNeedsRefresh(desktop M) bool {
	if integer(desktop["lastFocusedAt"]) > 0 {
		return false
	}
	running, err := sessionAppRunning("Claude")
	return err != nil || running
}

// 从导入到点击打开期间可能切换账号，重新核对桌面项与正文的对应关系。
func claudeDesktopReady(id, cli string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil || !strings.HasPrefix(id, "local_") || !threadUUID.MatchString(strings.TrimPrefix(id, "local_")) || !threadUUID.MatchString(cli) {
		return false, errClaudeIndex
	}
	dir := claudeDesktopDir(filepath.Join(home, ".claude", "projects"))
	if dir == "" {
		return false, errClaudeIndex
	}
	m, _, err := sessionIndex(filepath.Join(dir, id+".json"))
	if err != nil || m["sessionId"] != id || m["cliSessionId"] != cli || m["isArchived"] == true {
		return false, errClaudeIndex
	}
	return !claudeNeedsRefresh(m), nil
}

// 列表项只引用已经读回核对过的正文。旧版导入缺少这一项，重试时可原地补齐，保留已续写的消息。
func (e localSession) registerClaudeSession(dir string) (M, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errClaudeIndex
	}
	id := "local_" + sessionUUID("claude-desktop\x00"+e.id)
	var model string
	var latest int
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "local_") || !strings.HasSuffix(name, ".json") || !threadUUID.MatchString(name[6:len(name)-5]) {
			continue
		}
		m, _, err := sessionIndex(filepath.Join(dir, name))
		if err != nil || m["sessionId"] != strings.TrimSuffix(name, ".json") {
			return nil, errClaudeIndex
		}
		if m["cliSessionId"] == e.id {
			if !sameProject(str(m["cwd"]), e.cwd) || m["isArchived"] == true {
				return nil, errClaudeIndex
			}
			return m, nil
		}
		if name == id+".json" {
			return nil, errClaudeIndex
		}
		if t := integer(m["lastActivityAt"]); t > latest && m["isArchived"] != true && str(m["model"]) != "" && threadUUID.MatchString(str(m["cliSessionId"])) {
			latest, model = t, str(m["model"])
		}
	}
	// 没有可识别的 Code 历史时仅保存命令行会话，不创建账号、工作区或客户端配置。
	if model == "" {
		return nil, nil
	}
	if claudeDesktopDir(e.root) != dir {
		return nil, errClaudeIndex
	}
	stamp := time.Now().UnixMilli()
	record := M{
		"sessionId": id, "cliSessionId": e.id, "title": e.title, "titleSource": "user",
		"cwd": e.cwd, "originCwd": e.cwd, "createdAt": stamp, "lastActivityAt": stamp,
		"model": model, "permissionMode": "ask", "isArchived": false,
	}
	data, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, id+".json")
	if err := publishSession(path, data); err != nil {
		return nil, errClaudeIndex
	}
	current, _, err := sessionIndex(path)
	if err != nil || current["cliSessionId"] != e.id || current["sessionId"] != id || current["cwd"] != e.cwd {
		return nil, errClaudeIndex
	}
	return current, nil
}
