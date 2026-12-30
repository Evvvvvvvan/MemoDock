package main

import (
	"bytes"
	"memodock/desktop/backend"
	"memodock/desktop/internal/bundle"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowsCLIPathChange(t *testing.T) {
	const bin = "C:/Program Files/MemoDock/bin"
	directory := cliHelper("C:/Program Files/MemoDock/MemoDock.exe")
	if directory != `C:\Program Files\MemoDock\bin\memodock.exe` {
		t.Fatal(directory)
	}
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	standalone := cliHelper(`C:\Users\alice\Downloads\MemoDock-0.0.30-windows-x64.exe`)
	wantStandalone := filepath.Join(local, "MemoDock", "bin", "memodock.exe")
	if standalone != wantStandalone {
		t.Fatalf("standalone helper = %q, want %q", standalone, wantStandalone)
	}
	const native = `C:\Program Files\MemoDock\bin`
	original := `%USERPROFILE%\bin;D:\other;`
	added := cliPathChange(original, native, true)
	if added != original+";"+native || cliPathChange(added, native, true) != added || cliPathChange(added, native, false) != original {
		t.Fatal(added)
	}
	if cliPathChange(bin, native, true) != bin || cliPathChange("", native, true) != native || cliPathChange(native, native, false) != "" {
		t.Fatal("path normalization")
	}
}

func TestWindowsCLIPathLookupAndStandaloneOwnership(t *testing.T) {
	root := t.TempDir()
	local := filepath.Join(root, "Local")
	t.Setenv("LOCALAPPDATA", local)

	dirA := filepath.Join(root, "dirA")
	dirB := filepath.Join(root, "dirB")
	for _, dir := range []string{dirA, dirB} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	cmdA := filepath.Join(dirA, "memodock.cmd")
	cmdB := filepath.Join(dirB, "memodock.exe")
	if err := os.WriteFile(cmdA, []byte("@echo off"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cmdB, []byte("exe"), 0755); err != nil {
		t.Fatal(err)
	}
	if got := findCommandInPath(`"`+dirA+`";`+dirB, ".EXE;.CMD", "memodock"); got != cmdA {
		t.Fatalf("got %q, want %q", got, cmdA)
	}
	if got := findCommandInPath(dirB+";"+dirA, ".EXE;.CMD", "memodock"); got != cmdB {
		t.Fatalf("got %q, want %q", got, cmdB)
	}
	if got := findCommandInPath(filepath.Join(root, "missing"), ".EXE", "memodock"); got != "" {
		t.Fatalf("expected empty match, got %q", got)
	}

	info, err := os.Stat(cmdB)
	if err != nil {
		t.Fatal(err)
	}
	if windowsCLIPathState(info, cmdB, true, dirA+";"+dirB, ".CMD;.EXE") != cliPathConflict ||
		windowsCLIPathState(info, cmdA, true, dirB, ".EXE") != cliPathRestart ||
		windowsCLIPathState(info, cmdB, true, dirB, ".EXE") != cliPathReady ||
		windowsCLIPathState(info, cmdB, true, root, ".EXE") != cliPathMissing {
		t.Fatal("应按新终端的命令顺序区分冲突、重启和缺失")
	}

	// Standalone ownership: pre-existing unrelated memodock.exe must not be overwritten or deleted.
	standaloneA := filepath.Join(root, "Downloads", "MemoDock-0.0.30-windows-x64.exe")
	standaloneB := filepath.Join(root, "Downloads", "MemoDock-0.0.31-windows-x64.exe")
	if err := os.MkdirAll(filepath.Dir(standaloneA), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standaloneA, []byte("a"), 0755); err != nil {
		t.Fatal(err)
	}
	helper := cliHelper(standaloneA)
	if err := os.MkdirAll(filepath.Dir(helper), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	if cliHelperReady(standaloneA, helper) {
		t.Fatal("standalone helper without matching target file should not report ready")
	}
	if err := cleanupStandaloneLauncher(standaloneA); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(helper); err != nil || string(b) != "unrelated" {
		t.Fatalf("cleanup must preserve unrelated launcher: %v %q", err, string(b))
	}

	// With a matching target file, helper is ready and cleanup removes only our files.
	launcher := []byte("managed launcher")
	if err := writeFileAtomic(cliTargetPath(helper), cliTargetRecord(standaloneA, launcher), 0600); err != nil {
		t.Fatal(err)
	}
	if cliHelperReady(standaloneA, helper) {
		t.Fatal("仅残留目标记录不能认领其他命令")
	}
	if err := cleanupStandaloneLauncher(standaloneA); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(helper); err != nil || string(b) != "unrelated" {
		t.Fatal("关闭CLI应保留已被替换的命令", err)
	}
	if err := os.WriteFile(helper, launcher, 0755); err != nil {
		t.Fatal(err)
	}
	if !cliHelperReady(standaloneA, helper) || cliHelperReady(standaloneB, helper) {
		t.Fatal("standalone target matching failed")
	}
	if _, err := checkStandaloneTargetOwner(standaloneB, helper); err == nil {
		t.Fatal("active standalone target should block another standalone copy")
	}
	if err := os.Remove(standaloneA); err != nil {
		t.Fatal(err)
	}
	if owned, err := checkStandaloneTargetOwner(standaloneB, helper); err != nil || !owned {
		t.Fatalf("moved/deleted standalone target should allow takeover: owned=%v err=%v", owned, err)
	}
	if err := cleanupStandaloneLauncher(standaloneA); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(helper); !os.IsNotExist(err) {
		t.Fatalf("expected managed standalone launcher to be removed, err=%v", err)
	}
	if _, err := os.Lstat(cliTargetPath(helper)); !os.IsNotExist(err) {
		t.Fatalf("expected managed standalone target to be removed, err=%v", err)
	}

	// Preflight detects invalid PATH characters and active other installation before confirmation.
	if hint := cliPreflightHint(`C:\bad;dir\MemoDock.exe`); hint == "" {
		t.Fatal("expected preflight hint for unsupported PATH character")
	}
	data := t.TempDir()
	active := filepath.Join(root, "Active", "MemoDock.exe")
	if err := os.MkdirAll(filepath.Dir(active), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, []byte("exe"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := (backend.CLIInstallation{Executable: active}).Save(data); err != nil {
		t.Fatal(err)
	}
	if err := preflightCLI(data, standaloneB); err == nil {
		t.Fatal("preflight should block when another active installation manages CLI")
	}
}

func TestWindowsCLILauncher(t *testing.T) {
	if !bundle.Embedded {
		t.Skip("需要含内嵌启动器的Windows测试包")
	}
	root := t.TempDir()
	t.Setenv("USERPROFILE", root)
	t.Setenv("LOCALAPPDATA", filepath.Join(root, "Local"))
	data := filepath.Join(root, "archive")
	t.Setenv("MEMODOCK_DATA_DIR", data)
	t.Chdir(t.TempDir())
	assets := os.Getenv("MEMODOCK_TEST_ASSETS")
	if assets == "" {
		t.Fatal("缺少打包资源")
	}
	installed := filepath.Join(root, "MemoDock.exe")
	exe, err := os.ReadFile(filepath.Join(assets, "..", "..", "MemoDock.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(installed, exe, 0755); err != nil {
		t.Fatal(err)
	}
	if err = ensureCLILauncher(installed); err != nil {
		t.Fatal(err)
	}
	if err = ensureCLILauncher(installed); err != nil {
		t.Fatal(err)
	}
	launcher := cliHelper(installed)
	if out, e := exec.Command(launcher, "version").Output(); e != nil || !bytes.Contains(out, []byte(`"version"`)) {
		t.Fatal(e, string(out))
	}
	if err = os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := backend.OpenStore(data)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	if err = (backend.CLIInstallation{Executable: installed}).Save(data); err != nil {
		t.Fatal(err)
	}
	if err = setCLI(data, filepath.Join(root, "Other", "MemoDock.exe"), false); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.Command(launcher, "status").CombinedOutput(); e != nil || !bytes.Contains(out, []byte(`"readable":true`)) {
		t.Fatal(e, string(out))
	}
	if err = os.WriteFile(launcher, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if ensureCLILauncher(installed) == nil {
		t.Fatal("启动器冲突应保留原文件")
	}
	if b, err := os.ReadFile(launcher); err != nil || string(b) != "existing" {
		t.Fatal(err)
	}

	// Standalone versioned executable works without renaming or polluting its folder.
	standaloneDir := filepath.Join(root, "Downloads")
	if err = os.MkdirAll(standaloneDir, 0755); err != nil {
		t.Fatal(err)
	}
	standalone := filepath.Join(standaloneDir, "MemoDock-0.0.30-windows-x64.exe")
	if err = os.WriteFile(standalone, exe, 0755); err != nil {
		t.Fatal(err)
	}
	if err = ensureCLILauncher(standalone); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Lstat(filepath.Join(standaloneDir, "bin")); !os.IsNotExist(err) {
		t.Fatalf("standalone folder should not get a bin directory, err=%v", err)
	}
	standaloneLauncher := cliHelper(standalone)
	if out, e := exec.Command(standaloneLauncher, "version").Output(); e != nil || !bytes.Contains(out, []byte(`"version"`)) {
		t.Fatal(e, string(out))
	}
	if err = (backend.CLIInstallation{Executable: standalone}).Save(data); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.Command(standaloneLauncher, "status").CombinedOutput(); e != nil || !bytes.Contains(out, []byte(`"readable":true`)) {
		t.Fatal(e, string(out))
	}
	if err = cleanupStandaloneLauncher(standalone); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Lstat(standaloneLauncher); !os.IsNotExist(err) {
		t.Fatalf("expected standalone launcher removal, err=%v", err)
	}
}
