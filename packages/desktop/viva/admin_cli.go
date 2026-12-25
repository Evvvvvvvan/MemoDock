package main

import (
	"errors"
	"memodock/desktop/backend"
	"os"
	"os/exec"

	"github.com/vivaui/viva/ui"
)

type cliStatus struct {
	enabled    bool
	path, hint string
}

func checkCLI(dir string) cliStatus {
	status := cliStatus{enabled: backend.AgentCLIEnabled(dir)}
	executable, err := os.Executable()
	if err != nil {
		status.hint = tr("无法定位桌面程序")
		return status
	}
	status.path = cliHelper(executable)
	info, err := os.Lstat(status.path)
	if err != nil || !info.Mode().IsRegular() {
		status.hint = tr("未找到 CLI，请安装完整桌面包。")
		return status
	}
	if !status.enabled {
		status.hint = tr("启用后，可信的本机程序可读取项目历史并提交待审核记忆。")
		return status
	}
	found, err := exec.LookPath("memodock")
	if err != nil {
		status.hint = tr(cliPathHint)
		return status
	}
	target, err := os.Stat(found)
	if err != nil || !os.SameFile(info, target) {
		status.hint = tr("检测到其他同名命令。请核对 PATH 或使用下方完整路径。")
	}
	return status
}

func setCLI(dir string, enabled bool) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	helper := cliHelper(executable)
	if !enabled {
		if err := backend.SetAgentCLIEnabled(dir, false); err != nil {
			return err
		}
		return configureCLIPath(dir, helper, false)
	}
	info, err := os.Lstat(helper)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New(tr("未找到 CLI，请安装完整桌面包。"))
	}
	if err := configureCLIPath(dir, helper, true); err != nil {
		return err
	}
	if backend.AgentCLIEnabled(dir) {
		return nil
	}
	if err := backend.SetAgentCLIEnabled(dir, true); err != nil {
		return errors.Join(err, configureCLIPath(dir, helper, false))
	}
	return nil
}

func (m *model) cliSettings() {
	status := &m.adminState.settings.cli
	refresh := func() { *status = checkCLI(m.service.DataDir) }
	change := func(enable bool) {
		err := setCLI(m.service.DataDir, enable)
		refresh()
		if err != nil {
			m.notice(err.Error())
			return
		}
		if enable {
			m.notice(tr(cliPathHint))
		} else {
			m.notice(tr("CLI 已禁用"))
		}
	}
	adminGroup(tr("命令行工具 CLI"), func() {
		adminLine(func() {
			label := tr("CLI 未启用")
			if status.enabled {
				label = tr("CLI 已启用")
			}
			adminCaption(label, status.hint)
			enabled := status.enabled
			if ui.Switch(&enabled, "").Label(tr("启用 CLI")).Changed() {
				if enabled {
					m.confirm(tr("启用 CLI？"), tr(cliInstallHint), func() { change(true) })
				} else {
					change(false)
				}
			}
		})
		if status.enabled {
			adminHint(status.path)
			if m.adminState.config.RequirePairingToken {
				adminHint(tr("严格配对已开启，调用时需要 MEMODOCK_TOKEN。"))
			}
		}
		adminLine(func() {
			if ui.Button(tr("检测环境")).Small().Height(28).Outline().Clicked() {
				refresh()
				if status.hint == "" {
					m.notice(tr("CLI 已就绪"))
				}
			}
			if status.enabled {
				if ui.Button(tr("修复入口")).Small().Height(28).Outline().Clicked() {
					change(true)
				}
				if ui.Button(tr("复制命令")).Small().Height(28).Outline().Clicked() {
					m.adminCopy("memodock status")
				}
			}
		})
	})
}
