package main

import (
	"errors"
	"memodock/desktop/backend"
	"os"
	"os/exec"
	"path/filepath"
)

const cliPathHint = "请确认~/.local/bin已在PATH中，然后重启终端或AI客户端。"
const cliPathRestartHint = cliPathHint
const cliInstallHint = "将在~/.local/bin创建memodock链接，不修改Shell配置。修复时只清理本库创建的失效入口。可信的本机程序可读取项目历史并提交待审核记忆。"

func cliHelper(executable string) string { return executable }

func cliHelperReady(_, helper string) bool {
	info, err := os.Lstat(helper)
	return err == nil && info.Mode().IsRegular() && info.Mode()&0111 != 0
}

func cliPreflightHint(_ string) string { return "" }

func preflightCLIPlatform(executable string, state backend.CLIInstallation) error {
	if !cliHelperReady(executable, executable) {
		return errors.New(tr("未找到可用的CLI，请修复入口。"))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	link := filepath.Join(home, ".local", "bin", "memodock")
	target, err := os.Readlink(link)
	if os.IsNotExist(err) {
		return nil
	}
	if err == nil && target == executable {
		return nil
	}
	if err == nil && state.Managed && state.Executable != "" && target == state.Executable {
		if _, statErr := os.Lstat(state.Executable); os.IsNotExist(statErr) {
			return nil
		}
	}
	return errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
}

func checkCLIPath(info os.FileInfo) cliPathState {
	found, err := exec.LookPath("memodock")
	if err != nil {
		return cliPathMissing
	}
	target, err := os.Stat(found)
	if err != nil || !os.SameFile(info, target) {
		return cliPathConflict
	}
	return cliPathReady
}

func configureCLIPath(executable string, enable, managed bool) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	link := filepath.Join(home, ".local", "bin", "memodock")
	target, err := os.Readlink(link)
	if !enable {
		if managed && err == nil && target == executable {
			return false, os.Remove(link)
		}
		return false, nil
	}
	info, e := os.Lstat(executable)
	if e != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return false, errors.New(tr("未找到可用的CLI，请修复入口。"))
	}
	if err == nil && target == executable {
		return managed, nil
	}
	if !os.IsNotExist(err) {
		return false, errors.New(tr("已有同名命令，请先手动检查并保留原文件。"))
	}
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		return false, err
	}
	return true, os.Symlink(executable, link)
}
