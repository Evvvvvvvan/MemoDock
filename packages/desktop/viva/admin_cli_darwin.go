package main

import (
	"os"
	"path/filepath"
)

const cliPathHint = "请确认 ~/.local/bin 已在 PATH 中，然后重启终端或 AI 客户端。"
const cliInstallHint = "将在 ~/.local/bin 创建 memodock 链接，不修改 Shell 配置。可信的本机程序可读取项目历史并提交记忆候选。"

func cliHelper(executable string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(executable)), "Helpers", "memodock")
}

func configureCLIPath(_ string, helper string, enable bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return cliLink(filepath.Join(home, ".local", "bin", "memodock"), helper, enable)
}

func cliLink(link, helper string, enable bool) error {
	target, err := os.Readlink(link)
	if err == nil && target == helper {
		if enable {
			return nil
		}
		return os.Remove(link)
	}
	if !enable {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		return err
	}
	return os.Symlink(helper, link)
}
