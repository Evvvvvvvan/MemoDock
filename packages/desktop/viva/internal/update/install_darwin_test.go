package update

import (
	"debug/macho"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUpgradeAppArchitecture(t *testing.T) {
	app := filepath.Join(t.TempDir(), "MemoDock.app")
	exe := binaryPath(app)
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	for arch, cpu := range map[string]macho.Cpu{"arm64": macho.CpuArm64, "amd64": macho.CpuAmd64} {
		header := macho.FileHeader{Magic: macho.Magic64, Type: macho.TypeExec, Cpu: cpu}
		data, err := binary.Append(nil, binary.LittleEndian, header)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, data, 0755); err != nil {
			t.Fatal(err)
		}
		if validTarget(app) != (arch == runtime.GOARCH) {
			t.Fatalf("当前架构%s，未正确识别%s更新包", runtime.GOARCH, arch)
		}
	}
}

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

func TestUpgradeReadOnlyDMG(t *testing.T) {
	if !errors.Is(installError(&os.PathError{Op: "mkdir", Err: unix.EROFS}), ErrReadOnly) ||
		!errors.Is(installError(unix.ENOSPC), ErrDiskFull) || !errors.Is(installError(unix.EDQUOT), ErrDiskFull) {
		t.Fatal("卷权限和空间故障应给出不同提示")
	}
	root := t.TempDir()
	dir, err := stageDirectory(filepath.Join(root, "MemoDock.app"))
	if err != nil || filepath.Dir(dir) != root {
		t.Fatalf("可写位置不能暂存更新 %v", err)
	}
	image := os.Getenv("MEMODOCK_TEST_DMG")
	if image == "" {
		return
	}
	mount := t.TempDir()
	if output, err := exec.Command("hdiutil", "attach", "-quiet", "-readonly", "-nobrowse", "-noautoopen", "-mountpoint", mount, image).CombinedOutput(); err != nil {
		t.Fatalf("挂载安装镜像 %v %s", err, output)
	}
	defer func() {
		if err := exec.Command("hdiutil", "detach", "-quiet", mount).Run(); err != nil {
			t.Error(err)
		}
	}()
	app := filepath.Join(mount, "MemoDock.app")
	if !validTarget(app) || !ReadOnlyLocation(binaryPath(app)) {
		t.Fatal("未识别只读镜像中的应用")
	}
	if path, err := stageDirectory(app); !errors.Is(err, ErrReadOnly) || path != "" {
		t.Fatalf("安装镜像不应进入下载和替换流程 %v", err)
	}
	t.Log("只读镜像已阻止原地替换，可写位置允许创建更新目录")
}
