package backend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var errLocalCommit = errors.New("工作树含暂存、特殊或敏感文件，或变更超出预览范围，请在独立目录核对并提交")

// 仅使用临时索引预览普通源码变更，新文件也必须完整出现在确认页面。用户已暂存的内容交由用户自行提交。
func (s *service) commitPreview(ctx context.Context, p string, task M) (M, error) {
	if task["stage"] != "code" || truth(task["running"]) {
		return nil, errTask
	}
	head, e := verifyTree(ctx, p, task)
	if e != nil {
		return nil, e
	}
	dir := str(task["directory"])
	staged, e := gitText(ctx, dir, "diff", "--cached", "--name-only", "-z", head, "--")
	if e != nil || staged != "" {
		return nil, errLocalCommit
	}
	tmp, e := os.MkdirTemp(s.Dir, ".task-preview-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(tmp)
	git := func(args ...string) (string, error) {
		return repositoryCommandWithIndex(ctx, dir, "git", "", 1<<20, filepath.Join(tmp, "index"), args...)
	}
	if _, e = git("read-tree", head); e != nil {
		return nil, e
	}
	paths, e := git("ls-files", "-z", "--modified", "--others", "--exclude-standard", "--")
	if e != nil || paths == "" {
		return nil, errLocalCommit
	}
	names := strings.Split(strings.TrimSuffix(paths, "\x00"), "\x00")
	if len(names) > 100 || len(paths) > 12000 {
		return nil, errLocalCommit
	}
	for _, name := range names {
		if !codeFile(name) || !filepath.IsLocal(name) || !utf8.ValidString(name) || strings.ContainsAny(name, "\r\n\t") {
			return nil, errLocalCommit
		}
		st, err := os.Lstat(filepath.Join(dir, name))
		if err == nil && (!st.Mode().IsRegular() || st.Size() > 1<<20) || err != nil && !os.IsNotExist(err) {
			return nil, errLocalCommit
		}
	}
	args := append([]string{"--literal-pathspecs", "add", "--intent-to-add", "--all", "--"}, names...)
	if _, e = git(args...); e != nil {
		return nil, e
	}
	diff, e := git(commitDiffArgs(head, false)...)
	if e != nil || diff == "" || !utf8.ValidString(diff) || strings.Contains(diff, "GIT binary patch") ||
		strings.Contains(diff, "mode 120000") || strings.Contains(diff, "mode 160000") {
		return nil, errLocalCommit
	}
	if _, n := maskSecrets(diff); n != 0 {
		return nil, errLocalCommit
	}
	return M{"head": head, "diff": diff, "paths": names, "snapshot": hash(head + "\n" + diff)}, nil
}

func commitDiffArgs(head string, cached bool) []string {
	args := []string{"diff", "--full-index", "--binary", "--no-color", "--no-renames", "--no-textconv", "--no-ext-diff"}
	if cached {
		args = append(args, "--cached")
	}
	return append(args, head, "--")
}

// 提交前重新核对预览和暂存区内容。任何并行编辑都需要重新检查，绝不重置用户的暂存区。
func (s *service) commitTask(ctx context.Context, p string, task, input M, message string) (string, error) {
	if input["localCommit"] != true || message == "" || memoryLen(message) > 500 {
		return "", errTask
	}
	preview, e := s.commitPreview(ctx, p, task)
	if e != nil {
		return "", e
	}
	dir, head := str(task["directory"]), str(preview["head"])
	if head != input["head"] || preview["snapshot"] != input["snapshot"] {
		return "", errTask
	}
	args := append([]string{"--literal-pathspecs", "add", "--all", "--"}, texts(preview["paths"])...)
	if _, e = gitText(ctx, dir, args...); e != nil {
		return "", e
	}
	staged, e := repositoryCommand(ctx, dir, "git", "", 1<<20, commitDiffArgs(head, true)...)
	if e != nil || staged != preview["diff"] {
		return "", errLocalCommit
	}
	if current, e := verifyTree(ctx, p, task); e != nil || current != head {
		return "", errTask
	}
	if _, e = repositoryCommand(ctx, dir, "git", message, 1<<20, "commit", "--file=-"); e != nil {
		return "", errors.New("本地提交未完成，请在独立目录检查暂存区、Git身份和提交钩子")
	}
	return verifyTree(ctx, p, task)
}
