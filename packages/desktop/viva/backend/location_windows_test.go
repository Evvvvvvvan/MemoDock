package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Windows运行器的用户目录和工作卷可能位于不同盘，直接使用两块卷做真实迁移。
func TestWindowsDataDriveMove(t *testing.T) {
	cache, e := os.UserCacheDir()
	if e != nil {
		t.Fatal(e)
	}
	for _, target := range []string{os.Getenv("RUNNER_TEMP"), os.TempDir(), `D:\`, `E:\`} {
		if !filepath.IsAbs(target) || strings.EqualFold(filepath.VolumeName(cache), filepath.VolumeName(target)) {
			continue
		}
		dest, e := os.MkdirTemp(target, "memodock-volume-")
		if e != nil {
			continue
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(dest); err != nil {
				t.Error(err)
			}
		})
		home, e := os.MkdirTemp(cache, "memodock-data-")
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(home); err != nil {
				t.Error(err)
			}
		})
		t.Logf("volume check %s -> %s", filepath.VolumeName(home), filepath.VolumeName(dest))
		testMoveAndRestore(t, home, dest)
		return
	}
	t.Skip("没有可写的第二个磁盘卷")
}
