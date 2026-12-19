package update

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeDataInsideBundle(t *testing.T) {
	for _, kind := range []string{"direct", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "记忆坞.app")
			dir := filepath.Join(target, "Contents", "本机", "data")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "memodock.db"), []byte("archive"), 0600); err != nil {
				t.Fatal(err)
			}
			if kind == "symlink" {
				alias := filepath.Join(root, "alias")
				if err := os.Symlink(filepath.Join("记忆坞.app", "Contents", "本机"), alias); err != nil {
					t.Fatal(err)
				}
				dir = filepath.Join(alias, "data")
			}
			if !errors.Is(checkDataLocation(target, dir, false), ErrDataInApp) {
				t.Fatal("包内数据必须在下载或交换之前阻止升级")
			}

			// 复现旧助手已交换应用、原库随旧包进入暂存区的状态。
			t.Setenv("MEMODOCK_UPDATE_FOLDER", stagePrefix+"test")
			staged := filepath.Join(root, os.Getenv("MEMODOCK_UPDATE_FOLDER"), "verified-test", "MemoDock.app")
			if err := os.MkdirAll(filepath.Join(staged, "Contents"), 0700); err != nil {
				t.Fatal(err)
			}
			rollback, err := replaceApp(target, staged)
			if err != nil {
				t.Fatal(err)
			}
			if !errors.Is(CheckProbe(binaryPath(target), dir), ErrDataInApp) {
				t.Fatal("新版探测必须通知旧助手回退")
			}
			db := filepath.Join(dir, "memodock.db")
			if _, err = os.Stat(db); !os.IsNotExist(err) {
				t.Fatal("不应生成新数据库")
			}
			guard, err := lock(filepath.Join(dir, "desktop.lock"), 0)
			if err != nil {
				t.Fatal(err)
			}
			if err = rollback(); err != nil {
				t.Fatal(err)
			}
			guard.Close()
			if content, err := os.ReadFile(db); err != nil || string(content) != "archive" {
				t.Fatal("回退后原库不可用", err)
			}
		})
	}
}

func TestUpgradeProbeDoesNotCreateUnrelatedDirectories(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "MemoDock.app")
	t.Setenv("MEMODOCK_UPDATE_FOLDER", stagePrefix+"test")
	staged := filepath.Join(root, os.Getenv("MEMODOCK_UPDATE_FOLDER"), "verified-test", "MemoDock.app")
	for _, target := range []string{app, staged} {
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(staged, "memodock.db"), []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(app, "missing"), filepath.Join(root, "outside")} {
		if err := CheckProbe(binaryPath(app), dir); err == nil {
			t.Fatal("没有原库时不应发送就绪回执")
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatal("没有匹配的旧库时不能创建锁目录")
		}
	}
	if err := os.Symlink(root, filepath.Join(app, "alias")); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(checkDataLocation(app, filepath.Join(app, "alias"), false), ErrDataInApp) {
		t.Fatal("包内指向外部目录的链接在换包后会消失，也应阻止升级")
	}
}
