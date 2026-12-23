package main

import (
	"context"
	"errors"
	"fmt"
	"memodock/desktop/internal/update"
	"os"
	"runtime"
	"strings"

	"github.com/vivaui/viva/ui"
)

type updateUI struct {
	release update.Release
	preview releaseNote
	cancel  context.CancelFunc
	note    string
	failed  bool
}

func readOnlyHint(short bool) string {
	if runtime.GOOS == "darwin" {
		if short {
			return tr("应用位于只读位置，请先拖到“应用程序”再打开。")
		}
		return tr("应用位置只读。请退出，将 MemoDock 拖到“应用程序”，推出磁盘映像后从“应用程序”重新打开。")
	}
	if short {
		return tr("应用位于只读位置，请从可写文件夹打开。")
	}
	return tr("应用位置只读。请退出后将程序复制到可写文件夹，或从发布页下载安装版。")
}

func (m *model) updateLine() {
	u := &m.adminState.settings.upgrade
	available := u.release.Version != ""
	readOnly := m.adminState.settings.readOnlyApp
	conflict := m.reading.draft != nil && m.reading.draft.headerConflict
	busy := available && (m.updateBusy() || conflict)
	note := u.note
	if u.cancel == nil {
		switch {
		case readOnly && note == "":
			note = readOnlyHint(false)
		case !readOnly && available && conflict:
			note = tr("请先处理续聊稿的页眉冲突。")
		case !readOnly && busy:
			note = tr("请等待同步或写入完成再升级。")
		case available && note == "":
			note = fmt.Sprintf(tr("下载大小 %s。升级时请停留在此页。"), adminBytes(u.release.Size))
		case note == "":
			note = tr("仅在点击时查询GitHub公开发布的版本，无需登录。")
		}
	}
	adminLine(func() {
		m.icon("memodock", 32)
		title := "MemoDock " + m.service.Version
		if available {
			title += " → " + u.release.Version
		}
		adminCaption(title, note)
		if ui.Button(tr("更新日志")).Small().Height(28).Ghost().Clicked() {
			m.openChangelog(false)
		}
		if u.cancel != nil {
			if ui.Button(tr("取消")).Small().Height(28).Outline().Clicked() {
				u.cancel()
			}
			return
		}
		if (available || u.failed || readOnly) && ui.Button(tr("发布页")).Small().Height(28).Ghost().Clicked() {
			m.openAfterLayout("https://github.com/Evvvvvvvan/MemoDock/releases/latest", true, tr("无法打开发布页"))
		}
		if available && !readOnly {
			if ui.Button(tr("升级并重启")).Small().Height(28).Primary().Disabled(busy).Clicked() {
				edits := m.updateEdits()
				if edits != "" {
					m.confirm(tr("已另存手写内容？"), tr("重启后未保存的编辑会丢失。请确认已另存，或取消并复制手写内容。"), func() {
						m.runUpdate(edits)
					})
				} else {
					m.runUpdate("")
				}
			}
		} else if ui.Button(tr("检查更新")).Small().Height(28).Outline().Clicked() {
			m.runUpdate("")
		}
	})
	if readOnly && note != readOnlyHint(false) {
		adminHint(readOnlyHint(false))
	}
	if available && !readOnly && !conflict && u.cancel == nil && m.updateEdits() != "" {
		adminLine(func() {
			ui.Wrap(tr("复制的是未遮盖的原稿，请另存到本机，不要直接转发。")).Width(0).Grow(1).FontSize(12).LineHeight(18).Muted()
			if ui.Button(tr("复制手写内容")).Small().Height(28).Outline().Clicked() {
				m.copyReaderText(m.updateEdits())
			}
		})
	}
	if available {
		divider()
		if u.preview.version == u.release.Version {
			u.preview.body(m)
		} else {
			adminHint(tr("此版本没有可显示的说明，可打开发布页查看详情。"))
		}
	}
}

func (m *model) updateBusy() bool {
	d := m.reading.draft
	return m.syncing || m.importing || m.recovering || m.starring || m.manage.busy ||
		m.adminState.busy != "" || m.relayState.writing || m.reading.saving || d != nil && d.busy
}

func (m *model) updateEdits() string {
	var parts []string
	if d := m.reading.draft; d != nil {
		if d.goal != "" {
			parts = append(parts, d.goal)
		}
		if d.prompt != d.original {
			parts = append(parts, d.prompt)
		}
	}
	if r := &m.relayState; r.goal != "" && r.goal != r.savedGoal {
		parts = append(parts, r.goal)
	}
	if m.relayState.editedDraft() {
		parts = append(parts, m.relayState.draft)
	}
	if m.relayState.reviewDraft != "" {
		parts = append(parts, m.relayState.reviewDraft)
	}
	return strings.Join(parts, "\n\n")
}

// 下载期间仍可操作其他页面。只在设置页且未产生新编辑、没有写入任务时允许重启。
func (m *model) canRestart(edits string) bool {
	return m.pane == "settings" && m.adminState.settings.tab == "常规" && !m.changelog.open && !m.updateBusy() &&
		(m.reading.draft == nil || !m.reading.draft.headerConflict) && m.updateEdits() == edits
}

func (m *model) runUpdate(edits string) {
	u := &m.adminState.settings.upgrade
	release := u.release
	if m.adminState.settings.readOnlyApp {
		release = update.Release{}
	}
	if u.cancel != nil || release.Version != "" && !m.canRestart(edits) {
		return
	}
	version, dir, rev := m.service.Version, m.service.DataDir, m.adminState.rev
	ctx, cancel := context.WithCancel(m.ctx)
	u.cancel = cancel
	if release.Version == "" {
		u.note = tr("正在检查更新…")
		go func() {
			next, err := update.Check(ctx, version)
			m.post(func() {
				defer cancel()
				switch {
				case ctx.Err() != nil:
					*u = updateUI{}
				case err != nil:
					u.fail(err)
				case next.Version == "":
					*u = updateUI{note: tr("已是最新版本")}
				default:
					*u = updateOffer(next)
				}
			})
		}()
		return
	}
	u.note = tr("正在下载并校验，完成后自动重启…")
	go func() {
		// 检查结果可能已经过期，发布被撤回或替换时不能继续使用上次确认的文件。
		latest, err := update.Check(ctx, version)
		if err != nil || latest != release {
			m.post(func() {
				defer cancel()
				u.refreshOffer(ctx, latest, err)
			})
			return
		}
		start, discard, err := update.Prepare(ctx, release, dir, version)
		// 应用退出后主线程可能不再接收回调，未移交给助手的临时副本仍须回收。
		if !m.delivery.Post(func() {
			defer m.wake.Invalidate()
			defer cancel()
			m.finishUpgrade(ctx, rev, edits, start, discard, err)
		}) {
			cancel()
			if discard != nil {
				discard()
			}
		}
	}()
}

func updateOffer(release update.Release) updateUI {
	u := updateUI{release: release}
	if notes := parseNotes(release.Notes, useEnglish.Load()); len(notes) == 1 && notes[0].version == release.Version {
		u.preview = notes[0]
	}
	return u
}

func (u *updateUI) refreshOffer(ctx context.Context, latest update.Release, err error) {
	switch {
	case ctx.Err() != nil:
		*u = updateUI{}
	case err != nil:
		u.fail(err)
	case latest.Version == "":
		*u = updateUI{note: tr("此更新已撤回，当前版本未更改。")}
	default:
		*u = updateOffer(latest)
		u.note = tr("发布内容有变，请核对版本后再升级。")
	}
}

func (m *model) finishUpgrade(ctx context.Context, rev int, edits string, start func() error, discard func(), err error) {
	u := &m.adminState.settings.upgrade
	if ctx.Err() != nil || rev != m.adminState.rev || !m.canRestart(edits) {
		if discard != nil {
			discard()
		}
		*u = updateOffer(u.release)
		if ctx.Err() == nil {
			u.note = tr("操作状态已变化，未重启。请确认后重试。")
		}
		return
	}
	if err == nil {
		err = start()
	}
	if err != nil {
		if discard != nil {
			discard()
		}
		u.fail(err)
		return
	}
	m.application.Quit()
}

// 界面只提示恢复操作，不显示下载请求中的临时地址或凭据。
func (u *updateUI) fail(err error) {
	*u = updateUI{failed: true}
	switch {
	case errors.Is(err, update.ErrAuth):
		u.note = tr("GitHub访问受限，请稍后重试或从发布页下载。")
	case errors.Is(err, update.ErrOffline):
		u.note = tr("无法连接GitHub，请检查网络后重试。")
	case errors.Is(err, update.ErrInvalid):
		u.note = tr("更新校验未通过，当前版本未更改。")
	case errors.Is(err, update.ErrDataInApp):
		u.note = tr("数据目录位于应用包内，请先移出再升级。")
	case errors.Is(err, update.ErrReadOnly):
		u.note = readOnlyHint(false)
	case errors.Is(err, update.ErrDiskFull):
		u.note = tr("磁盘空间不足。请腾出更新和备份所需的空间再试。")
	case errors.Is(err, update.ErrStart):
		u.note = tr("更新助手无法启动。请退出后从发布页手动升级。")
	case errors.Is(err, os.ErrPermission):
		u.note = tr("无法写入应用目录，请从发布页手动升级。")
	case errors.Is(err, update.ErrStage):
		u.note = tr("无法在应用目录暂存更新。请检查文件夹权限或从发布页手动升级。")
	default:
		u.note = tr("更新失败，请重试或从发布页下载。")
	}
}
