package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"memodock/desktop/internal/filelock"
)

var (
	errSessionLayout   = errors.New("未找到兼容的本地会话库。请先在目标工具里创建一次会话，再重新检查。")
	errSessionMismatch = errors.New("目标会话与待导入的正文不一致，已保留原有文件。")
	errSessionBusy     = errors.New("目标工具仍在运行或会话索引已变化。请完全退出目标工具再重试。")
)

type localSession struct {
	transferTranscript
	target, cwd, id, title, root string
}

func sessionRoot(target string, paths []string) string {
	root := paths[0]
	switch target {
	case "opencode":
		if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) && localTransferDirectory(data) {
			root = filepath.Join(data, "opencode", "storage")
		}
		return filepath.Join(filepath.Dir(root), "opencode.db")
	case "qwen_work":
		db := filepath.Join(root, ".harness", "flash-cli", "qwenwork", "qwenwork.db")
		if collectRegular(db) {
			return db
		}
		return filepath.Join(root, "projects")
	case "antigravity":
		return filepath.Join(filepath.Dir(root), "conversation_summaries.db")
	case "claude_code":
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(dir) && localTransferDirectory(dir) {
			return filepath.Join(dir, "projects")
		}
	}
	return root
}

func sessionCandidateRoots(target string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	var out []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p != "." && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	switch target {
	case "antigravity":
		for _, p := range paths {
			if p != "" {
				add(filepath.Join(filepath.Dir(p), "conversation_summaries.db"))
			}
		}
	case "claude_code":
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(dir) && localTransferDirectory(dir) {
			add(filepath.Join(dir, "projects"))
		}
		for _, p := range paths {
			if p != "" {
				add(p)
			}
		}
	default:
		add(sessionRoot(target, paths))
	}
	return out
}

func sessionTargets(cwd string) (map[string]bool, map[string]string) {
	available, reasons, _ := sessionTargetsFor(nil, cwd, nil)
	return available, reasons
}

func sessionTargetsFor(cfg M, cwd string, selected map[string]string) (map[string]bool, map[string]string, map[string][]string) {
	roots, err := collectRootsFor(cfg)
	if err != nil {
		return nil, nil, nil
	}
	available := map[string]bool{}
	reasons := map[string]string{}
	targetRoots := map[string][]string{}
	for target, paths := range roots {
		if target == "codex" || target == "grok_bot" || target == "trae_cn" {
			continue
		}
		candidates := sessionCandidateRoots(target, paths)
		if target == "antigravity" || target == "claude_code" {
			var valid, matched []string
			for _, candidate := range candidates {
				if (localSession{target: target, root: candidate}).checkSessionStore() != nil {
					continue
				}
				valid = append(valid, candidate)
				if cwd != "" && (localSession{target: target, root: candidate, cwd: cwd}).checkSessionStore() == nil {
					matched = append(matched, candidate)
				}
			}
			ordered := append(slices.Clone(matched), valid...)
			dedup := make([]string, 0, len(valid))
			for _, candidate := range ordered {
				if !slices.Contains(dedup, candidate) {
					dedup = append(dedup, candidate)
				}
			}
			if len(dedup) > 0 {
				targetRoots[target] = dedup
			}
			chosen := sessionRoot(target, paths)
			if len(dedup) > 0 {
				chosen = dedup[0]
			}
			if want := filepath.Clean(selected[target]); selected[target] != "" && slices.Contains(dedup, want) {
				chosen = want
			}
			err := (localSession{target: target, root: chosen, cwd: cwd}).checkSessionStore()
			available[target] = err == nil
			if err != nil {
				reasons[target] = errSessionLayout.Error()
				if errors.Is(err, errProjectSession) || errors.Is(err, errAccount) {
					reasons[target] = err.Error()
				}
			}
			continue
		}
		e := localSession{target: target, root: sessionRoot(target, paths), cwd: cwd}
		err := e.checkSessionStore()
		available[target] = err == nil
		if err != nil {
			reasons[target] = errSessionLayout.Error()
			if errors.Is(err, errProjectSession) || errors.Is(err, errAccount) {
				reasons[target] = err.Error()
			}
		}
	}
	return available, reasons, targetRoots
}

var agLogAccountRE = regexp.MustCompile(`(?:applyAuthResult:\s*email=|authenticated successfully as\s+)([A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,})`)

func sessionTargetAccounts(targetRoots map[string][]string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for target, roots := range targetRoots {
		for _, root := range roots {
			if account := sessionTargetAccount(target, root); account != "" {
				if out[target] == nil {
					out[target] = map[string]string{}
				}
				out[target][root] = account
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sessionTargetAccount(target, root string) string {
	switch target {
	case "claude_code":
		configDir := filepath.Dir(filepath.Clean(root))
		candidates := []string{filepath.Join(configDir, ".claude.json")}
		if filepath.Base(configDir) == ".claude" {
			candidates = append(candidates, filepath.Join(filepath.Dir(configDir), ".claude.json"))
		}
		for _, path := range candidates {
			if account := claudeConfigAccount(path); account != "" {
				return account
			}
		}
	case "antigravity":
		agDir := filepath.Dir(filepath.Clean(root))
		if account := googleAccountsActive(filepath.Join(filepath.Dir(agDir), "google_accounts.json")); account != "" {
			return account
		}
		return antigravityLogAccount(agDir)
	}
	return ""
}

func readBoundedRegular(path string, limit int64) []byte {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return data
}

func sanitizeAccountLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	if runes := []rune(s); len(runes) > 120 {
		return string(runes[:120])
	}
	return s
}

func claudeConfigAccount(path string) string {
	data := readBoundedRegular(path, 8<<20)
	if len(data) == 0 {
		return ""
	}
	var cfg struct {
		OAuthAccount struct {
			EmailAddress string `json:"emailAddress"`
			DisplayName  string `json:"displayName"`
		} `json:"oauthAccount"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	if email := sanitizeAccountLabel(cfg.OAuthAccount.EmailAddress); email != "" {
		return email
	}
	return sanitizeAccountLabel(cfg.OAuthAccount.DisplayName)
}

func googleAccountsActive(path string) string {
	data := readBoundedRegular(path, 64<<10)
	if len(data) == 0 {
		return ""
	}
	var cfg struct {
		Active string `json:"active"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	return sanitizeAccountLabel(cfg.Active)
}

func antigravityLogAccount(agDir string) string {
	baseReal, err := filepath.EvalSymlinks(agDir)
	if err != nil {
		return ""
	}
	logReal, err := filepath.EvalSymlinks(filepath.Join(agDir, "cli.log"))
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(baseReal, logReal)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return ""
	}
	info, err := os.Lstat(logReal)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(logReal)
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 512<<10))
	if err != nil || len(data) == 0 {
		return ""
	}
	matches := agLogAccountRE.FindAllStringSubmatch(string(data), -1)
	if len(matches) == 0 {
		return ""
	}
	return sanitizeAccountLabel(matches[len(matches)-1][1])
}

var (
	errProjectSession = errors.New("请先在目标工具里打开这个项目并创建一条对话，再重试。")
	errAccount        = errors.New("无法唯一确定 WorkBuddy 的本机账号，已停止写入。")
)

// 预览阶段不建目录或改动索引；实际写入仍在事务内检查，避免选完项目后目标库发生变化。
func (e localSession) checkSessionStore() error {
	path := e.root
	switch e.target {
	case "deepseek_harness":
		if !localTransferDirectory(path) {
			return errSessionLayout
		}
		index, _, err := sessionIndex(filepath.Join(filepath.Dir(path), "storages", "workspace.json"))
		if err != nil || !validDSHRegistry(index) {
			return errSessionLayout
		}
		return nil
	case "workbuddy":
		path = filepath.Join(filepath.Dir(path), "workbuddy.db")
	case "cursor":
		if !localTransferDirectory(path) || !collectRegular(filepath.Join(filepath.Dir(path), "globalStorage", "state.vscdb")) {
			return errSessionLayout
		}
		if e.cwd == "" {
			return nil
		}
		var err error
		path, err = e.cursorWorkspace()
		if err != nil {
			return err
		}
	case "pi", "omp":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		_, flat := piSessionDirectory(home, e.target)
		if !localTransferDirectory(path) && (flat || !localTransferDirectory(filepath.Dir(path)) && !piInstalled(home, e.target)) {
			return errSessionLayout
		}
		return nil
	case "claude_code", "gemini_cli":
		if !localTransferDirectory(path) {
			return errSessionLayout
		}
		return nil
	case "qwen_work":
		if localTransferDirectory(path) {
			return nil
		}
	}
	if !collectRegular(path) {
		return errSessionLayout
	}
	db, err := OpenSourceDB(path)
	if err != nil {
		return err
	}
	defer db.Close()
	switch e.target {
	case "hermes":
		_, _, err := hermesColumns(db, true)
		return err
	case "cursor":
		item, err := db.One("SELECT 1 AS found FROM ItemTable WHERE key='composer.composerData'")
		if err != nil || item == nil {
			return errProjectSession
		}
	case "workbuddy":
		_, _, err := workBuddyOwner(db)
		return err
	case "antigravity":
		if e.cwd != "" {
			_, err = e.antigravityProject(db, sessionURI(e.cwd))
			return err
		}
		_, err = sessionColumns(db, "conversation_summaries", "workspace_uris", "project_id", "raw_summary")
		return err
	default:
		cols, err := sessionColumns(db, "session", "directory", "title", "time_created", "time_updated")
		if err != nil {
			return err
		}
		if _, err = sessionColumns(db, "message", "id", "session_id", "time_created", "data"); err != nil {
			return err
		}
		if _, err = sessionColumns(db, "part", "id", "session_id", "message_id", "data"); err != nil {
			return err
		}
		if e.requiresSessionModel() && e.cwd != "" {
			_, err = e.sessionModel(db, cols)
			return err
		}
		if e.cwd != "" && (cols["project_id"] || cols["workspace_id"] || cols["version"]) {
			row, err := db.One("SELECT 1 AS found FROM session WHERE directory=? LIMIT 1", e.cwd)
			if err != nil || row == nil {
				return errProjectSession
			}
		}
	}
	return nil
}

// 这些桌面端会缓存会话索引，退出时可能把新会话覆盖掉。只检查当前登录用户实际使用的目录。
func (e localSession) checkWriter() error {
	if e.target != "deepseek_harness" && e.target != "antigravity" && e.target != "cursor" {
		return nil
	}
	account, err := user.Current()
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(account.HomeDir, e.root); err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	running, err := sessionAppRunning(platformName(e.target))
	if err != nil {
		return err
	}
	if running {
		return errSessionBusy
	}
	return nil
}

func (s *service) importSession(ctx context.Context, opts M) (M, error) {
	target := str(opts["target"])
	if target == "codex" {
		return s.importCodex(ctx, opts)
	}
	if !s.importMu.TryLock() {
		return nil, errors.New("正在导入另一条会话")
	}
	defer s.importMu.Unlock()
	source, err := s.transferSource(opts)
	if err != nil {
		return nil, err
	}
	cwd, err := transferDirectory(opts)
	if err != nil {
		return nil, err
	}
	// DSH 和 WorkBuddy 按真实目录归属工作区，其他客户端按打开项目时登记的路径查找，必须保留目录别名。
	if target == "deepseek_harness" || target == "workbuddy" || target == "omp" {
		cwd, err = filepath.EvalSymlinks(cwd)
		if err != nil {
			return nil, err
		}
	}
	roots, err := collectRootsFor(s.Config())
	if err != nil {
		return nil, err
	}
	if len(roots[target]) == 0 {
		return nil, errSessionLayout
	}
	root := sessionRoot(target, roots[target])
	if target == "antigravity" || target == "claude_code" {
		candidates := sessionCandidateRoots(target, roots[target])
		if want := str(opts["targetRoot"]); want != "" {
			clean := filepath.Clean(want)
			if !slices.Contains(candidates, clean) {
				return nil, errSessionLayout
			}
			root = clean
		} else {
			picked := ""
			for _, candidate := range candidates {
				if (localSession{target: target, root: candidate, cwd: cwd}).checkSessionStore() == nil {
					picked = candidate
					break
				}
			}
			if picked == "" {
				for _, candidate := range candidates {
					if (localSession{target: target, root: candidate}).checkSessionStore() == nil {
						picked = candidate
						break
					}
				}
			}
			if picked != "" {
				root = picked
			}
		}
	}
	if target != "pi" && target != "omp" && !localTransferDirectory(root) && !collectRegular(root) {
		return nil, errSessionLayout
	}
	// 同一来源、正文和工作区只分配一个会话，复用前仍须逐条核验目标历史。
	id := sessionUUID(target + "\x00" + cwd + "\x00" + source.origin)
	title, _ := maskSecrets(str(source.conv["title"]))
	title = "MemoDock · " + platformName(str(source.conv["platform"])) + " · " + collectTitle(title, "Chat")
	entry := localSession{source, target, cwd, id, title, root}
	lock, err := filelock.Open(filepath.Join(s.Dir, "session-import.lock"))
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if ok, err := filelock.Try(lock); err != nil {
		return nil, err
	} else if !ok {
		return nil, errors.New("正在导入另一条会话")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err := entry.checkWriter(); err != nil {
		return nil, err
	}
	switch target {
	case "deepseek_harness":
		return entry.installDSH()
	case "antigravity":
		return entry.installAntigravity()
	case "gemini_cli":
		return entry.installGemini()
	case "workbuddy":
		return entry.installWorkBuddy()
	case "cursor":
		return entry.installCursor()
	case "pi", "omp":
		return entry.installPi()
	case "hermes":
		return entry.installHermes()
	case "opencode", "zcode":
		return entry.installParts()
	case "qwen_work", "claude_code":
		if target == "qwen_work" && collectRegular(root) {
			return entry.installParts()
		}
		name := projectSlug(cwd)
		if len(name) > 200 {
			return nil, errSessionLayout
		}
		data, err := claudeFile(source, cwd, id)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(root, name, id+".jsonl")
		if target == "claude_code" {
			return entry.installClaude(path, data["data"].([]byte))
		}
		return entry.installFile(path, data["data"].([]byte), source.lines, nil)
	}
	return nil, errSessionLayout
}

func sessionUUID(key string) string {
	sum := hash(key)
	return fmt.Sprintf("%s-%s-4%s-a%s-%s", sum[:8], sum[8:12], sum[13:16], sum[17:20], sum[20:32])
}

func projectSlug(cwd string) string {
	var b strings.Builder
	for _, c := range utf16.Encode([]rune(cwd)) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteByte(byte(c))
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func sessionTime(stamp string) int64 {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil || t.UnixMilli() < 0 {
		return 0
	}
	return t.UnixMilli()
}

func (e localSession) receipt(path string, existing bool) M {
	title, _ := maskSecrets(e.title)
	return M{"id": e.id, "count": len(e.lines), "existing": existing, "path": path, "title": title}
}

func sameTranscript(rows []M, lines []codexText) bool {
	if len(rows) < len(lines) {
		return false
	}
	for i, l := range lines {
		if rows[i]["role"] != l.role || strings.TrimSpace(str(rows[i]["content"])) != strings.TrimSpace(l.text) {
			return false
		}
	}
	return true
}

// 文件先在同目录写完，再以不覆盖已有文件的方式发布。索引登记失败时只撤回本次新建且未被续写的文件。
func (e localSession) installFile(path string, data []byte, lines []codexText, register func() error) (M, error) {
	check := func(raw []byte, existing bool) error {
		c := collectChat{agent: e.target, path: path}
		if err := c.parse(raw); err != nil {
			return err
		}
		if c.bad || c.id != e.id || c.cwd != e.cwd || !sameTranscript(c.messages, lines) || (!existing && len(c.messages) != len(lines)) {
			return errSessionMismatch
		}
		if existing && c.title != "" {
			e.title = c.title
		}
		return nil
	}
	if err := check(data, false); err != nil {
		return nil, err
	}
	if err := sessionDir(e.root, filepath.Dir(path)); err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	existing := err == nil
	if existing && !st.Mode().IsRegular() {
		return nil, errSessionLayout
	}
	if !existing {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err = publishSession(path, data); err != nil {
			return nil, err
		}
	}
	stored, err := os.ReadFile(path)
	if err == nil {
		err = check(stored, existing)
	}
	if err == nil && register != nil {
		err = register()
	}
	if err != nil {
		if !existing {
			if current, readErr := os.ReadFile(path); readErr == nil && bytes.Equal(current, data) {
				err = errors.Join(err, os.Remove(path))
			}
		}
		return nil, err
	}
	return e.receipt(path, existing), nil
}

func sessionDir(root, dir string) error {
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return errSessionLayout
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		root = filepath.Join(root, part)
		if err = os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		if st, err := os.Lstat(root); err != nil || !st.IsDir() {
			return errSessionLayout
		}
	}
	return nil
}

func publishSession(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".memodock-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func sessionIndex(path string) (M, []byte, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 32<<20 {
		return nil, nil, errSessionLayout
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var record M
	if json.Unmarshal(old, &record) != nil || record == nil {
		return nil, nil, errSessionLayout
	}
	return record, old, nil
}

func commitSessionIndex(path string, old []byte, record M) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, old) {
		return errSessionBusy
	}
	if err = writeAtomic(path+".memodock-backup", old); err != nil {
		return err
	}
	if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, old) {
		return errSessionBusy
	}
	if err = writeAtomic(path, data); err != nil {
		return err
	}
	if current, err := os.ReadFile(path); err != nil || !bytes.Equal(current, data) {
		return errSessionBusy
	}
	return nil
}
