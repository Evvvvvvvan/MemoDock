package backend

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

// 验证分支通过现有Windows入口执行与Mac相同的功能回归，所有数据来自独立测试目录。
func TestWindowsFunctionalReview(t *testing.T) {
	for _, check := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"ColdWAL", TestStoreColdWALStartupAndExternalRead},
		{"BackupRoundTrip", TestStoreSearchRecoveryAndRestore},
		{"BackupSearch", TestStoreRestoreChecksSearch},
		{"ProjectEvidence", TestProjectEvidenceAfterRedaction},
		{"ConfirmedMemory", TestProjectConfirmedFiltersBeforeLimit},
		{"MixedSearch", TestSearchMixedLiterals},
		{"LiteralRecall", TestRecallLiteral},
		{"ContinuationSelection", TestContinuePromptSelection},
		{"WebSyncAndAttachments", TestWebSyncKeepsLocalEditsAndFiles},
		{"CleanupDuringImport", TestCleanupDuringZipImport},
		{"RecallPaging", TestRecallDeliveryWindow},
		{"ProjectFolders", TestProjectFolders},
		{"AntigravityFolders", TestProjectAntigravityFolders},
		{"AntigravityHook", TestProjectAntigravityStart},
	} {
		t.Run(check.name, check.run)
	}
}

func TestWindowsReviewNode(t *testing.T) {
	root := os.Getenv("GITHUB_WORKSPACE")
	if root == "" {
		t.Skip("需要已构建桌面和扩展的Windows运行器")
	}
	if _, err := os.Stat(filepath.Join(root, "packages", "extension", "dist", "background.js")); err != nil {
		t.Fatal(err)
	}
	const cases = "recalls literal|keeps symbol|摘要优先展示|组合搜索保留|重同步等待|孤立附件清理|网页同步保留|续聊先遮盖|多标签并发暂存|备份ZIP缺件|缺少会话编号时|重复导入时缺件|反重力按全部工作区|外部WAL来源|Codex索引不可读|备份恢复|恢复快照再导入|网页局部加载时|Gemini活动重排"
	cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-reporter=tap", "--test-timeout=30000", "--test-name-pattern="+cases,
		"tests/core.test.mjs", "tests/extension.test.mjs", "tests/importers-collectors.test.mjs", "tests/source-reliability.test.mjs", "tests/relay.test.mjs")
	cmd.Dir = root
	report, err := cmd.CombinedOutput()
	t.Log(string(report))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile("(?m)^# pass ([0-9]+)").FindSubmatch(report)
	if len(match) != 2 {
		t.Fatal("未收到Node通过数量")
	}
	if passed, err := strconv.Atoi(string(match[1])); err != nil || passed < 21 {
		t.Fatal("Windows未执行全部新增用例")
	}
}
