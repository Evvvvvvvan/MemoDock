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
		{"WALHardLink", TestSourceHardLinkWAL},
		{"WebIdentity", TestWebControlIdentity},
		{"RecoveredOriginal", TestAttachmentRecoverySurvivesRecollection},
		{"RecoveredPath", TestAttachmentRecoveryChecksBeforeWriting},
		{"AntigravityUpload", TestCollectAntigravityUploads},
		{"AntigravityLink", TestCollectAntigravityUntrustedMedia},
		{"BackupRoundTrip", TestStoreSearchRecoveryAndRestore},
		{"BackupSearch", TestStoreRestoreChecksSearch},
		{"ProjectEvidence", TestProjectEvidenceAfterRedaction},
		{"ConfirmedMemory", TestProjectConfirmedFiltersBeforeLimit},
		{"MixedSearch", TestSearchMixedLiterals},
		{"LiteralRecall", TestRecallLiteral},
		{"ContinuationSelection", TestContinuePromptSelection},
		{"WebSyncAndAttachments", TestWebSyncKeepsLocalEditsAndFiles},
		{"WebHistoryReferences", TestWebHistoryKeepsRelayEvidence},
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
	const cases = "recalls literal|keeps symbol|摘要优先展示|组合搜索保留|重同步等待|孤立附件清理|网页同步保留|附件列表按原名|续聊先遮盖|多标签并发暂存|备份ZIP缺件|缺少会话编号时|重复导入时缺件|反重力按全部工作区|外部WAL来源|Codex索引不可读|备份恢复|恢复快照再导入|网页局部加载时|Gemini活动重排|同进程WAL|桌面桥读取活动WAL|网页控件重新编号|不同问题的相同回复|旧版顺序编号"
	cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-reporter=tap", "--test-timeout=30000", "--test-name-pattern="+cases,
		"tests/core.test.mjs", "tests/extension.test.mjs", "tests/importers-collectors.test.mjs", "tests/source-reliability.test.mjs", "tests/relay.test.mjs", "tests/desktop-backend.test.mjs")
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
	if passed, err := strconv.Atoi(string(match[1])); err != nil || passed < 27 {
		t.Fatal("Windows未执行全部新增用例")
	}
}

// 独立进程只观察字节，在同一 Node 进程中直接对照 SQLite 的原始读写行为。
func TestWindowsNodeSharedIndexControl(t *testing.T) {
	const script = `
import { DatabaseSync } from 'node:sqlite';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import assert from 'node:assert/strict';
const dir = mkdtempSync(join(tmpdir(), 'md-wal-control-'));
const file = join(dir, 'local.db');
const writer = new DatabaseSync(file);
const observe = () => execFileSync(process.execPath, ['-e',
  "process.stdout.write(require('node:fs').readFileSync(process.argv[1]))", file + '-shm'], { windowsHide: true });
try {
  writer.exec('PRAGMA journal_mode=WAL; PRAGMA wal_autocheckpoint=0; CREATE TABLE items(k); PRAGMA wal_checkpoint(TRUNCATE)');
  const changes = [];
  for (let n = 1; n <= 3; n++) {
    writer.prepare('INSERT INTO items VALUES(?)').run(n);
    const before = observe();
    const reader = new DatabaseSync(pathToFileURL(file).href + '?readonly_shm=1', { readOnly: true });
    try {
      reader.exec('PRAGMA query_only=ON; BEGIN');
      assert.equal(reader.prepare('SELECT count(*) AS n FROM items').get().n, n);
    } finally {
      reader.close();
    }
    const after = observe();
    const offsets = [];
    for (let k = 0; k < Math.max(before.length, after.length); k++) {
      if (before[k] !== after[k]) offsets.push(k);
    }
    changes.push(offsets.slice(0, 8));
  }
  console.log('WAL_CONTROL', process.platform, process.version, writer.prepare('select sqlite_version() AS v').get().v, JSON.stringify(changes));
} finally {
  writer.close();
  rmSync(dir, { recursive: true, force: true });
}
`
	cmd := exec.CommandContext(t.Context(), "node", "--no-warnings", "--input-type=module", "-e", script)
	cmd.Dir = t.TempDir()
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
}
