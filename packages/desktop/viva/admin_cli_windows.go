package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"memodock/desktop/backend"
	"memodock/desktop/internal/bundle"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const cliPathHint = "未在PATH中找到 memodock，请点击「修复入口」。"
const cliPathRestartHint = "已加入用户PATH，新开终端或重启AI客户端即可使用 memodock。"
const cliInstallHint = "将把 memodock 命令加入当前用户PATH。启用后，可信的本机程序可读取项目历史并提交待审核记忆。"
const cliTargetFileName = "memodock.target"

func isStandardWindowsApp(executable string) bool {
	return strings.EqualFold(filepath.Base(executable), "MemoDock.exe")
}

func cliHelper(executable string) string {
	if isStandardWindowsApp(executable) {
		return filepath.Join(filepath.Dir(executable), "bin", "memodock.exe")
	}
	base, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(base) || len(filepath.VolumeName(base)) != 2 {
		return ""
	}
	return filepath.Join(base, "MemoDock", "bin", "memodock.exe")
}

func cliTargetPath(helper string) string {
	return filepath.Join(filepath.Dir(helper), cliTargetFileName)
}

// 目标记录只认领写入时的启动器。软件升级可替换旧启动器，用户后放的同名程序必须保留。
func cliTargetRecord(executable string, launcher []byte) []byte {
	return fmt.Appendf(nil, "%s\n%x", filepath.Clean(executable), sha256.Sum256(launcher))
}

func readCLITarget(helper string) (string, error) {
	path := cliTargetPath(helper)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 4096 {
		return "", errors.New("invalid target")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	target, digest, ok := strings.Cut(string(raw), "\n")
	if !ok || len(digest) != sha256.Size*2 || !filepath.IsAbs(target) || len(filepath.VolumeName(target)) != 2 ||
		filepath.Clean(target) != target || !strings.EqualFold(filepath.Ext(target), ".exe") || sameCLIApp(target, helper) {
		return "", errors.New("invalid target")
	}
	info, err = os.Lstat(helper)
	if os.IsNotExist(err) {
		return target, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<20 {
		return "", errors.New("invalid launcher")
	}
	launcher, err := os.ReadFile(helper)
	if err != nil || !bytes.Equal(raw, cliTargetRecord(target, launcher)) {
		return "", errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	return target, nil
}

func cliHelperReady(executable, helper string) bool {
	if helper == "" {
		return false
	}
	info, err := os.Lstat(helper)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if isStandardWindowsApp(executable) {
		return true
	}
	if cliPreflightHint(executable) != "" {
		return false
	}
	target, err := readCLITarget(helper)
	return err == nil && sameCLIApp(target, executable)
}

func cliPreflightHint(executable string) string {
	helper := cliHelper(executable)
	if helper == "" {
		return tr("无法定位桌面程序")
	}
	if !isStandardWindowsApp(executable) {
		base := filepath.Dir(filepath.Dir(helper))
		if info, err := os.Lstat(base); err == nil && !info.IsDir() {
			return tr("已有同名命令，请先手动检查并保留原文件。")
		}
		if _, err := os.Lstat(filepath.Join(base, "MemoDock.exe")); !os.IsNotExist(err) {
			return tr("已有同名命令，请先手动检查并保留原文件。")
		}
	}
	if strings.ContainsAny(filepath.Dir(helper), ";%") {
		return tr("安装路径含有PATH不支持的字符。")
	}
	return ""
}

func preflightCLIPlatform(executable string, _ backend.CLIInstallation) error {
	if problem := cliPreflightHint(executable); problem != "" {
		return errors.New(problem)
	}
	if !bundle.Embedded {
		return errors.New(tr("未找到可用的CLI，请修复入口。"))
	}
	raw, err := bundle.ReadFile("Resources/assets/cli-launcher.exe")
	if err != nil {
		return err
	}
	path := cliHelper(executable)
	bin := filepath.Dir(path)
	if info, err := os.Lstat(bin); err == nil && !info.IsDir() {
		return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	ownedTarget, err := checkStandaloneTargetOwner(executable, path)
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	if info.Size() == int64(len(raw)) {
		if other, e := os.ReadFile(path); e == nil && bytes.Equal(other, raw) {
			return nil
		}
	}
	if ownedTarget {
		return nil
	}
	return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
}

func cliPathChange(value, bin string, enable bool) string {
	entries := strings.Split(value, ";")
	index := slices.IndexFunc(entries, func(entry string) bool { return strings.EqualFold(filepath.Clean(strings.Trim(entry, "\"")), bin) })
	if enable && index < 0 {
		if value == "" {
			return bin
		}
		return value + ";" + bin
	}
	if !enable && index >= 0 {
		return strings.Join(slices.Delete(entries, index, index+1), ";")
	}
	return value
}

func readRegistryPath(root registry.Key, subkey string) string {
	key, err := registry.OpenKey(root, subkey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, kind, err := key.GetStringValue("Path")
	if err != nil {
		return ""
	}
	if kind == registry.EXPAND_SZ {
		if expanded, err := registry.ExpandString(value); err == nil {
			return expanded
		}
	}
	return value
}

func readWindowsLivePath() string {
	sysPath := readRegistryPath(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	userPath := readRegistryPath(registry.CURRENT_USER, "Environment")
	switch {
	case sysPath != "" && userPath != "":
		return sysPath + ";" + userPath
	case sysPath != "":
		return sysPath
	default:
		return userPath
	}
}

func findCommandInPath(pathList, pathext, name string) string {
	exts := []string{".com", ".exe", ".bat", ".cmd"}
	if strings.TrimSpace(pathext) != "" {
		parsed := make([]string, 0, 8)
		for _, ext := range strings.Split(pathext, ";") {
			ext = strings.ToLower(strings.TrimSpace(ext))
			if ext != "" {
				if !strings.HasPrefix(ext, ".") {
					ext = "." + ext
				}
				parsed = append(parsed, ext)
			}
		}
		if len(parsed) > 0 {
			exts = parsed
		}
	}
	for _, entry := range strings.Split(pathList, ";") {
		dir := strings.Trim(strings.TrimSpace(entry), "\"")
		if dir == "" {
			continue
		}
		for _, ext := range exts {
			candidate := filepath.Join(dir, name+ext)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	return ""
}

func checkCLIPath(info os.FileInfo) cliPathState {
	processFound, err := exec.LookPath("memodock")
	return windowsCLIPathState(info, processFound, err == nil, readWindowsLivePath(), os.Getenv("PATHEXT"))
}

func windowsCLIPathState(info os.FileInfo, processFound string, foundInProcess bool, live, ext string) cliPathState {
	current, err := os.Stat(processFound)
	ready := foundInProcess && err == nil && os.SameFile(info, current)
	if live != "" {
		if found := findCommandInPath(live, ext, "memodock"); found != "" {
			if target, e := os.Stat(found); e != nil || !os.SameFile(info, target) {
				return cliPathConflict
			}
			if !ready {
				return cliPathRestart
			}
		} else if ready {
			return cliPathMissing
		}
	}
	if ready {
		return cliPathReady
	}
	if foundInProcess {
		return cliPathConflict
	}
	return cliPathMissing
}

func checkStandaloneTargetOwner(executable, helper string) (bool, error) {
	if isStandardWindowsApp(executable) {
		return false, nil
	}
	targetFile := cliTargetPath(helper)
	meta, err := os.Lstat(targetFile)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil || !meta.Mode().IsRegular() {
		return false, errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	prev, err := readCLITarget(helper)
	if err != nil || prev == "" {
		return false, errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	if sameCLIApp(prev, executable) {
		return true, nil
	}
	if _, err := os.Lstat(prev); !os.IsNotExist(err) {
		return false, errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	return true, nil
}

func writeFileAtomic(dest string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".memodock-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Chmod(tmpPath, perm)
	}
	if err == nil {
		err = os.Rename(tmpPath, dest)
	}
	if err != nil {
		os.Remove(tmpPath)
	}
	return err
}

func cleanupStandaloneLauncher(executable string) error {
	if isStandardWindowsApp(executable) {
		return nil
	}
	path := cliHelper(executable)
	if path == "" {
		return nil
	}
	if info, err := os.Lstat(filepath.Dir(path)); err != nil || !info.IsDir() || cliPreflightHint(executable) != "" {
		return nil
	}
	target, err := readCLITarget(path)
	if err != nil || !sameCLIApp(target, executable) {
		return nil
	}
	var errs []error
	if err := os.Remove(cliTargetPath(path)); err != nil && !os.IsNotExist(err) {
		errs = append(errs, err)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// 旧版升级只会替换桌面程序，启动器丢失时从内嵌资源恢复，不覆盖同名文件。
// 单文件版免改名，在用户缓存目录写入启动器和目标路径记录。
func ensureCLILauncher(executable string) error {
	if problem := cliPreflightHint(executable); problem != "" {
		return errors.New(problem)
	}
	if !bundle.Embedded {
		return errors.New(tr("未找到可用的CLI，请修复入口。"))
	}
	raw, err := bundle.ReadFile("Resources/assets/cli-launcher.exe")
	if err != nil {
		return err
	}
	path := cliHelper(executable)
	if path == "" {
		return errors.New(tr("无法定位桌面程序"))
	}
	bin := filepath.Dir(path)
	if isStandardWindowsApp(executable) {
		err = os.Mkdir(bin, 0755)
	} else {
		err = os.MkdirAll(bin, 0755)
	}
	if err != nil && !os.IsExist(err) {
		return err
	}
	if info, err := os.Lstat(bin); err != nil || !info.IsDir() {
		return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	ownedTarget, err := checkStandaloneTargetOwner(executable, path)
	if err != nil {
		return err
	}
	createdLauncher := false
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if os.IsExist(err) {
		matched := false
		if info, e := os.Lstat(path); e == nil && info.Mode().IsRegular() && info.Size() == int64(len(raw)) {
			other, e := os.ReadFile(path)
			matched = e == nil && bytes.Equal(other, raw)
		}
		if !matched {
			if !ownedTarget {
				return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
			}
			if err = writeFileAtomic(path, raw, 0755); err != nil {
				return err
			}
		}
	} else if err != nil {
		return err
	} else {
		createdLauncher = true
		_, err = file.Write(raw)
		if err = errors.Join(err, file.Close()); err != nil {
			return errors.Join(err, os.Remove(path))
		}
	}
	if !isStandardWindowsApp(executable) {
		if err = writeFileAtomic(cliTargetPath(path), cliTargetRecord(executable, raw), 0600); err != nil {
			if createdLauncher {
				return errors.Join(err, os.Remove(path))
			}
			return err
		}
	}
	return nil
}

func configureCLIPath(executable string, enable, managed bool) (bool, error) {
	helper := cliHelper(executable)
	if helper == "" {
		return false, errors.New(tr("无法定位桌面程序"))
	}
	bin := filepath.Dir(helper)
	if strings.ContainsAny(bin, ";%") {
		return false, errors.New(tr("安装路径含有PATH不支持的字符。"))
	}
	var removeErr error
	if enable {
		if err := ensureCLILauncher(executable); err != nil {
			return false, err
		}
	} else {
		removeErr = cleanupStandaloneLauncher(executable)
		if !managed {
			return false, removeErr
		}
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, errors.Join(removeErr, err)
	}
	defer key.Close()
	value, kind, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, errors.Join(removeErr, err)
	}
	next := cliPathChange(value, bin, enable)
	if next == value {
		return enable && managed, removeErr
	}
	if kind == registry.SZ {
		err = key.SetStringValue("Path", next)
	} else {
		err = key.SetExpandStringValue("Path", next)
	}
	if err != nil {
		return false, errors.Join(removeErr, err)
	}
	environment, _ := windows.UTF16PtrFromString("Environment")
	windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(environment)), 2, 1000, 0)
	return enable, removeErr
}
