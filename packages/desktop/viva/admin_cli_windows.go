package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const cliPathHint = "请重启终端或 AI 客户端后再检测 PATH。"
const cliInstallHint = "将随包的 bin 目录加入当前用户 PATH。可信的本机程序可读取项目历史并提交记忆候选。"

func cliHelper(executable string) string {
	return filepath.Join(filepath.Dir(executable), "bin", "memodock.exe")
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

func configureCLIPath(dir, helper string, enable bool) error {
	bin := filepath.Dir(helper)
	if strings.ContainsAny(bin, ";%") {
		return errors.New(tr("安装路径含有 PATH 不支持的字符。"))
	}
	marker := filepath.Join(dir, "agent-cli-path")
	data, err := os.ReadFile(marker)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	owned := strings.EqualFold(string(data), bin)
	if !enable && !owned {
		return nil
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	value, kind, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	next := cliPathChange(value, bin, enable)
	if next != value {
		if enable && !owned {
			file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}
			_, err = file.WriteString(bin)
			if err = errors.Join(err, file.Close()); err != nil {
				os.Remove(marker)
				return err
			}
		}
		if kind == registry.SZ {
			err = key.SetStringValue("Path", next)
		} else {
			err = key.SetExpandStringValue("Path", next)
		}
		if err != nil {
			if enable && !owned {
				os.Remove(marker)
			}
			return err
		}
		environment, _ := windows.UTF16PtrFromString("Environment")
		windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(environment)), 2, 1000, 0)
	}
	if !enable {
		return os.Remove(marker)
	}
	return nil
}
