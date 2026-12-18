package filelock

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestSingleOwnerAndReadablePID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "desktop.lock")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if ok, err := Try(first); err != nil || !ok {
		t.Fatalf("首个实例未取得锁 %v", err)
	}
	if _, err := fmt.Fprintln(first, 12345); err != nil {
		t.Fatal(err)
	}
	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if ok, err := Try(second); err != nil || ok {
		t.Fatalf("锁冲突未正确识别 %v", err)
	}
	var pid int
	if _, err := fmt.Fscan(second, &pid); err != nil || pid != 12345 {
		t.Fatalf("另一个实例无法读取进程号 %d %v", pid, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if ok, err := Try(second); err != nil || !ok {
		t.Fatalf("前一实例退出后未能重新取得锁 %v", err)
	}
}
