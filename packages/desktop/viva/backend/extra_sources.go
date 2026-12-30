package backend

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// 多个副本只在正常采集的写入事务中比较，未改动的日志仍命中来源缓存。
func extendsSourceHistory(old, next []M) bool {
	if len(next) < len(old) {
		return false
	}
	better := len(next) > len(old)
	for i, prev := range old {
		msg := next[i]
		if prev["externalId"] != msg["externalId"] || prev["role"] != msg["role"] ||
			!strings.HasPrefix(str(msg["content"]), str(prev["content"])) {
			return false
		}
		if msg["content"] != prev["content"] || len(maps(msg["attachments"])) > len(maps(prev["attachments"])) {
			better = true
		}
	}
	return better
}

// 目标可能还未创建。先解析最近的现存上级，再拼回缺失的目录段。
func sourcePath(dir string) (string, error) {
	dir = filepath.Clean(dir)
	tail := ""
	for {
		if _, err := os.Lstat(dir); !os.IsNotExist(err) || filepath.Dir(dir) == dir {
			real, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return "", err
			}
			if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
				real, tail = strings.ToLower(real), strings.ToLower(tail)
			}
			return filepath.Join(real, tail), nil
		}
		tail = filepath.Join(filepath.Base(dir), tail)
		dir = filepath.Dir(dir)
	}
}

func checkSourceDir(dir, dataDir string) error {
	invalid := bad("请在本机选择有效的额外来源目录")
	if !filepath.IsAbs(dir) || strings.IndexByte(dir, 0) >= 0 || runtime.GOOS == "windows" && len(filepath.VolumeName(dir)) != 2 {
		return invalid
	}
	if st, err := os.Lstat(filepath.Clean(dir)); err == nil && !st.IsDir() {
		return invalid
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return invalid
	}
	real, err := sourcePath(dir)
	if err != nil || filepath.Dir(real) == real {
		return invalid
	}
	user, err := sourcePath(home)
	if err != nil {
		return invalid
	}
	if rel, err := filepath.Rel(real, user); err == nil && filepath.IsLocal(rel) {
		return invalid
	}
	slash := strings.ToLower(filepath.ToSlash(real)) + "/"
	if strings.Contains(slash, ".app/") || strings.Contains(slash, "/contents/resources/") {
		return invalid
	}
	if dataDir != "" {
		data, err := sourcePath(dataDir)
		if err != nil {
			return invalid
		}
		inside, e1 := filepath.Rel(real, data)
		outside, e2 := filepath.Rel(data, real)
		if e1 == nil && filepath.IsLocal(inside) || e2 == nil && filepath.IsLocal(outside) {
			return bad("额外来源目录不得与记忆坞资料目录重叠")
		}
	}
	return nil
}

func validateSourceDirs(value any, dataDir string) error {
	if obj(value) == nil {
		return bad("请在本机选择有效的额外来源目录")
	}
	for agent, raw := range obj(value) {
		switch raw.(type) {
		case []string, []any:
		default:
			return bad("请在本机选择有效的额外来源目录")
		}
		dirs := texts(raw)
		if !supportsExtraSourceDirs(agent) || len(dirs) != len(array(raw)) {
			return bad("请在本机选择有效的额外来源目录")
		}
		if len(dirs) > 20 {
			return bad("每个来源最多添加20个目录")
		}
		for _, dir := range dirs {
			if !filepath.IsAbs(dir) || strings.IndexByte(dir, 0) >= 0 {
				return bad("请在本机选择有效的额外来源目录")
			}
			if dataDir != "" {
				if err := checkSourceDir(dir, dataDir); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func appendRoot(roots []string, path string) []string {
	path = filepath.Clean(path)
	if !slices.ContainsFunc(roots, func(dir string) bool { return sameDirectory(dir, path) }) {
		roots = append(roots, path)
	}
	return roots
}

func sourceRegular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}

func sourceFolder(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func accountFolder(entry os.DirEntry) bool {
	return entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") &&
		!slices.Contains([]string{"backup", "backups", "node_modules", "file-history", "session-env"}, strings.ToLower(entry.Name()))
}

// 仅查找工具约定的会话目录，不将任意包含 JSONL 的普通目录视为可写账号。
func expandClaudeRoots(roots []string, dir string, depth int) []string {
	if !sourceFolder(dir) {
		return roots
	}
	if filepath.Base(dir) == "projects" {
		return appendRoot(roots, dir)
	}
	if projects := filepath.Join(dir, "projects"); sourceFolder(projects) {
		return appendRoot(roots, projects)
	}
	if depth < 3 {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			if accountFolder(entry) {
				roots = expandClaudeRoots(roots, filepath.Join(dir, entry.Name()), depth+1)
			}
		}
	}
	return roots
}

func antigravityBrains(home string) []string {
	return []string{filepath.Join(home, ".gemini/antigravity/brain"), filepath.Join(home, ".gemini/antigravity-cli/brain"), filepath.Join(home, ".gemini/antigravity-ide/brain")}
}

func expandAntigravityRoots(roots []string, dir string) []string {
	if !sourceFolder(dir) {
		return roots
	}
	if filepath.Base(dir) == "brain" {
		return appendRoot(roots, dir)
	}
	// Orca每段会话可能独占一个目录。用已规范化的路径去重，避免逐个扫描此前所有会话。
	seen := make(map[string]bool, len(roots))
	key := func(path string) string {
		if runtime.GOOS == "windows" {
			return strings.ToLower(path)
		}
		return path
	}
	for _, path := range roots {
		seen[key(path)] = true
	}
	addBrain := func(path string) {
		id := key(path)
		if !seen[id] && sourceFolder(path) {
			roots = append(roots, path)
			seen[id] = true
		}
	}
	visit := func(profile string) {
		addBrain(filepath.Join(profile, "brain"))
		if sourceFolder(filepath.Join(profile, ".gemini")) {
			for _, brain := range antigravityBrains(profile) {
				if sourceFolder(filepath.Dir(brain)) {
					addBrain(brain)
				}
			}
		}
	}
	visit(dir)
	// Orca的托管聊天分别使用独立的ACP目录和按会话隔离的工作目录。
	for _, name := range []string{"antigravity-chat", "antigravity-agy-chat"} {
		home := filepath.Join(dir, name)
		if sourceFolder(home) && sourceFolder(filepath.Join(home, "antigravity-acp")) {
			visit(filepath.Join(home, "antigravity-acp"))
		}
	}
	for _, slots := range []string{filepath.Join(dir, "agy-sessions"), filepath.Join(dir, ".gemini", "sessions")} {
		if !sourceFolder(filepath.Dir(slots)) || !sourceFolder(slots) {
			continue
		}
		items, _ := os.ReadDir(slots)
		for _, slot := range items {
			if slot.IsDir() && orcaSlot.MatchString(slot.Name()) {
				addBrain(filepath.Join(slots, slot.Name(), "brain"))
			}
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if accountFolder(entry) {
			visit(filepath.Join(dir, entry.Name()))
		}
	}
	return roots
}
