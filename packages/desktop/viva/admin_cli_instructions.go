package main

import (
	"fmt"
	"memodock/desktop/backend"

	"github.com/vivaui/viva/ui"
)

type cliInstructionUI struct {
	loaded  bool
	targets []backend.CLIInstructionTarget
	backup  string
	err     string
}

func (u *cliInstructionUI) refresh() {
	targets, err := backend.CLIInstructionTargets()
	u.loaded = true
	if err != nil {
		u.targets = nil
		u.err = err.Error()
		return
	}
	u.targets = targets
	u.err = ""
}

func (u *cliInstructionUI) anyInstalled() bool {
	for _, item := range u.targets {
		if item.Installed {
			return true
		}
	}
	return false
}

func (m *model) applyCLIInstruction(target backend.CLIInstructionTarget, install bool) {
	u := &m.adminState.settings.cliInstructions
	preview, err := backend.ApplyCLIInstruction(target.ID, install, nil)
	if err != nil {
		m.notice(tr(err.Error()))
		return
	}
	if preview.Path != target.Path || !preview.Changed {
		u.refresh()
		m.notice(tr("指令文件已变化，请重新预览"))
		return
	}
	title := fmt.Sprintf(tr("注入 %s 全局指令？"), target.Name)
	details := preview.Path + "\n" + tr("仅写入受标记块隔离的 MemoDock CLI 简短声明，现有内容会先备份。")
	if !install {
		title = fmt.Sprintf(tr("移除 %s 中的 MemoDock 声明？"), target.Name)
		details = preview.Path + "\n" + tr("仅移除受标记块隔离的 MemoDock CLI 声明，保留其余自定义内容并先备份。")
	}
	details += "\n\n" + backend.CLIInstructionBlock()
	m.confirm(title, details, func() {
		if install {
			status := checkCLI(m.service.DataDir)
			if !status.canSuggest {
				m.notice(status.hint)
				return
			}
		}
		result, err := backend.ApplyCLIInstruction(target.ID, install, &preview)
		u.refresh()
		if err != nil {
			m.notice(tr(err.Error()))
			return
		}
		if result.BackupPath != "" {
			u.backup = result.BackupPath
		}
		if install {
			m.notice(fmt.Sprintf(tr("已注入 %s 全局指令"), target.Name))
		} else if result.Changed {
			m.notice(fmt.Sprintf(tr("已移除 %s 中的 MemoDock 声明"), target.Name))
		} else {
			m.notice(tr("没有可移除的声明块"))
		}
	})
}

func (m *model) cliInstructionsSettings(cliEnabled bool) {
	u := &m.adminState.settings.cliInstructions
	if !u.loaded {
		u.refresh()
	}
	if !cliEnabled && !u.anyInstalled() {
		return
	}
	divider()
	adminLine(func() {
		adminCaption(tr("全局 AI 指令"), tr("在已检测到的客户端全局指令文件中写入简短声明，让 AI 自动知道可调用 memodock。"))
		if ui.Button(tr("复制声明")).Small().Height(28).Outline().Clicked() {
			m.adminCopy(backend.CLIInstructionBlock())
		}
	})
	if u.err != "" {
		adminHint(u.err)
		return
	}
	if len(u.targets) == 0 {
		adminHint(tr("未检测到 Codex、Claude Code、Gemini CLI 或 OpenCode 配置目录。"))
		return
	}
	for _, item := range u.targets {
		if !cliEnabled && !item.Installed {
			continue
		}
		target := item
		adminLine(func() {
			title := target.Name
			if target.Installed {
				title += tr("  ·  已注入")
			}
			adminCaption(title, target.Path)
			if target.Installed {
				if ui.Button(tr("移除声明…")).Small().Height(28).DangerOutline().Clicked() {
					m.applyCLIInstruction(target, false)
				}
			} else if cliEnabled {
				if ui.Button(tr("注入声明…")).Small().Height(28).Outline().Clicked() {
					m.applyCLIInstruction(target, true)
				}
			}
		})
	}
	if u.backup != "" {
		adminHint(tr("原文件备份  ") + u.backup)
	}
}
