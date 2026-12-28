package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type taskPR struct {
	Number                                                        int
	HeadRefName, HeadRefOid, BaseRefName, State, MergeStateStatus string
	IsCrossRepository                                             bool
}

func (v taskPR) matches(t M) bool {
	return !v.IsCrossRepository && v.Number > 0 && v.HeadRefName == taskBranch(t) && v.BaseRefName == t["target"] && v.HeadRefOid == t["reviewed"]
}

var errPR = errors.New("远端仓库、分支或PR状态与批准的版本不一致")

func taskPullRequest(ctx context.Context, p string, t M, n int) (taskPR, error) {
	slug := repoSlug(ctx, p)
	if slug == "" || slug != t["repository"] || n <= 0 {
		return taskPR{}, errPR
	}
	raw, e := repositoryCommand(ctx, p, "gh", "", 1<<20, "pr", "view", strconv.Itoa(n), "--repo", slug, "--json", "number,state,headRefName,baseRefName,headRefOid,isCrossRepository,mergeStateStatus")
	if e != nil {
		return taskPR{}, e
	}
	var pr taskPR
	if json.Unmarshal([]byte(raw), &pr) != nil || !pr.matches(t) || pr.Number != n {
		return taskPR{}, errPR
	}
	return pr, nil
}

// 在用户分别确认后仅推送已评审的提交。遇到已存在的PR先按仓库、分支和提交核对，不重复创建。
func openTaskPR(ctx context.Context, p string, t M, description string) (int, error) {
	slug := repoSlug(ctx, p)
	if slug == "" || slug != t["repository"] || !gitOID.MatchString(str(t["reviewed"])) {
		return 0, errPR
	}
	pushURL, e := gitText(ctx, p, "remote", "get-url", "--push", "--all", "origin")
	if e != nil || !githubRepo.MatchString(pushURL) || strings.TrimSuffix(githubRepo.FindStringSubmatch(pushURL)[1], ".git") != slug {
		return 0, errPR
	}
	if _, e = exec.LookPath("gh"); e != nil {
		return 0, errors.New("请先在服务端安装并登录GitHub CLI")
	}
	branch := taskBranch(t)
	raw, e := repositoryCommand(ctx, p, "gh", "", 1<<20, "pr", "list", "--repo", slug, "--head", branch, "--state", "open", "--json", "number,headRefName,baseRefName,headRefOid,isCrossRepository")
	if e != nil {
		return 0, e
	}
	var current []taskPR
	if json.Unmarshal([]byte(raw), &current) != nil || len(current) > 1 {
		return 0, errPR
	}
	if len(current) == 1 {
		if !current[0].matches(t) {
			return 0, errPR
		}
		return current[0].Number, nil
	}
	if _, e = gitText(ctx, str(t["directory"]), "push", "--no-follow-tags", pushURL, str(t["reviewed"])+":refs/heads/"+branch); e != nil {
		return 0, e
	}
	value, e := repositoryCommand(ctx, p, "gh", description, 1<<20, "pr", "create", "--repo", slug, "--base", str(t["target"]), "--head", branch, "--title", str(t["title"]), "--body-file", "-")
	if e != nil {
		return 0, errors.New("分支已推送，请核对GitHub上的PR状态再重试")
	}
	number, e := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(value), "https://github.com/"+slug+"/pull/"))
	if e != nil {
		return 0, errPR
	}
	pr, e := taskPullRequest(ctx, p, t, number)
	return pr.Number, e
}

func mergeTaskPR(ctx context.Context, p string, t M) error {
	number := integer(t["pr"])
	pr, e := taskPullRequest(ctx, p, t, number)
	if e != nil {
		return e
	}
	if pr.State == "MERGED" {
		return nil
	}
	if pr.State != "OPEN" || pr.MergeStateStatus != "CLEAN" {
		return errors.New("PR尚未可合并，请核对必需检查和审批")
	}
	_, e = repositoryCommand(ctx, p, "gh", "", 1<<20, "pr", "merge", strconv.Itoa(number), "--repo", str(t["repository"]), "--squash", "--match-head-commit", pr.HeadRefOid)
	if e != nil {
		return e
	}
	receipt, e := taskPullRequest(ctx, p, t, number)
	if e != nil || receipt.State != "MERGED" {
		return fmt.Errorf("尚未确认PR #%d合并，请在GitHub核对", number)
	}
	return nil
}
