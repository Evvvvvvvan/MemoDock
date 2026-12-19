package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeProbeRequiresArchive(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "MemoDock.app")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	exe := binaryPath(target)
	dir := filepath.Join(root, "MemoDock.app-data")
	db := filepath.Join(dir, "memodock.db")
	if err := CheckProbe(exe, dir); err == nil {
		t.Fatal("探测启动不能初始化缺失的归档")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("缺失的外部数据目录不应被创建")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(db, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckProbe(exe, dir); err == nil {
		t.Fatal("探测启动不能使用空数据库")
	}
	if err := os.WriteFile(db, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckProbe(exe, dir); err != nil {
		t.Fatal(err)
	}
}

func TestUpgradeRollbackMessages(t *testing.T) {
	fallback := RollbackMessage("rollback")
	if RollbackMessage("unexpected/path") != fallback {
		t.Fatal("未知原因只能显示通用回退提示")
	}
	seen := map[string]bool{fallback: true}
	for _, status := range []string{rollbackPackage, rollbackSync, rollbackBackup, rollbackReplace, rollbackStartup} {
		if note := RollbackMessage(status); note == "" || seen[note] {
			t.Fatalf("回退原因 %s 缺少独立提示", status)
		} else {
			seen[note] = true
		}
	}
}
