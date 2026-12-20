//go:build memodock_bundle

package main

import (
	"memodock/desktop/internal/bundle"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWindowsEmbeddedResources(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Chdir(t.TempDir())
	m := &model{assets: filepath.Join(t.TempDir(), "Resources", "assets")}
	if err := m.loadAssets(); err != nil {
		t.Fatal(err)
	}
	if m.icons["memodock"].Width == 0 || len(m.windowIcon.RGBA) == 0 || m.icons["codex"].Width != 40 || m.icons["hermes"].Width != 40 {
		t.Fatal("单文件程序没有加载应用、托盘或平台图标")
	}
	for _, name := range []string{"Go-LICENSE", "Viva-LICENSE", "KaTeX-LICENSE", "SQLite-NOTICE.txt", "Zig-LICENSE", "MinGW-COPYING"} {
		data, err := bundle.ReadFile("Resources/licenses/" + name)
		if err != nil || len(data) == 0 {
			t.Fatalf("缺少内置声明 %s: %v", name, err)
		}
	}
	results := layoutExpressions(m.assets, []string{"\\sqrt{x}"})
	if len(results) != 1 || !strings.Contains(results[0], "<msqrt>") {
		t.Fatalf("无法使用内置KaTeX渲染公式 %q", results)
	}
	if _, err := os.Stat("Resources"); !os.IsNotExist(err) {
		t.Fatal("单文件程序不应在工作目录释放资源")
	}
}
