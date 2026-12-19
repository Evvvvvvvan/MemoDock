package main

import (
	"context"
	"encoding/json"
	"errors"
	"memodock/desktop/backend"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (a attachment) html() bool {
	if backend.AttachmentHTML(a.Filename, a.MimeType) || backend.AttachmentHTML(a.LocalPath, "") {
		return true
	}
	if a.SourceURL != "" {
		u, err := url.Parse(a.SourceURL)
		return err == nil && backend.AttachmentHTML(u.Path, "")
	}
	return false
}

func (a attachment) image() bool {
	return a.LocalPath != "" && strings.HasPrefix(a.MimeType, "image/") && !a.html()
}

func (a attachment) thumbnailPath(dir string) string {
	if !a.image() {
		return ""
	}
	path := attachmentPath(dir, a.LocalPath)
	if backend.AttachmentHTML(path, "") {
		return ""
	}
	return path
}

func attachmentPath(dir, local string) string {
	if !filepath.IsAbs(local) {
		return ""
	}
	root, err := filepath.EvalSymlinks(filepath.Join(dir, "attachments"))
	if err != nil {
		return ""
	}
	file, err := filepath.EvalSymlinks(local)
	if err != nil {
		return ""
	}
	name, err := filepath.Rel(root, file)
	if err != nil || name == "." || !filepath.IsLocal(name) {
		return ""
	}
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	return file
}

func attachmentSize(a attachment) string {
	if a.LocalPath == "" {
		if a.SourceURL != "" {
			return tr("仅链接")
		}
		return tr("仅记录")
	}
	return adminBytes(a.SizeBytes)
}

func (m *model) attachSearch(offset int) {
	if offset != m.attachOffset {
		m.locatingAttachment = nil
	}
	m.attachRev++
	rev := m.attachRev
	m.attachOffset = offset
	m.attachLoading = true
	if m.stopAttach != nil {
		m.stopAttach()
	}
	params := url.Values{"kind": {m.attachKind}, "q": {strings.TrimSpace(m.attachQuery)}, "offset": {strconv.Itoa(offset)}, "limit": {strconv.Itoa(pageSize)}}
	m.stopAttach = m.application.PostAfter(120*time.Millisecond, func() {
		var data struct {
			Total int
			Items []attachment
		}
		m.api("GET", "/api/attachments?"+params.Encode(), nil, &data, func(err error) {
			if rev != m.attachRev || m.pane != "attachments" {
				return
			}
			m.attachLoading = false
			m.attachFailed = err != nil
			if err != nil {
				m.attachList, m.attachTotal, m.thumbs = nil, 0, nil
				m.fail(err)
				return
			}
			if offset > 0 && len(data.Items) == 0 {
				m.attachSearch(0)
				return
			}
			m.attachList, m.attachTotal = data.Items, data.Total
			m.thumbs = map[string]gfx.Bitmap{}
			dir := m.service.DataDir
			// 翻页或继续输入时停止解码上一批缩略图，保留正在显示的整图预览。
			ctx, cancel := context.WithCancel(m.ctx)
			m.stopAttach = cancel
			go func() {
				defer cancel()
				for _, a := range data.Items {
					if ctx.Err() != nil {
						return
					}
					if path := a.thumbnailPath(dir); path != "" {
						p := photo(path, 96)
						if p.Width > 0 {
							m.post(func() {
								if rev == m.attachRev && m.pane == "attachments" {
									m.imageID++
									p.ID = 1000 + m.imageID
									m.thumbs[a.ID] = p
								}
							})
						}
					}
				}
			}()
		})
	})
}

func (m *model) attachPage() {
	kinds := map[string]string{"all": tr("全部类型"), "image": tr("图片"), "doc": tr("文档")}
	if m.attachKind == "" {
		m.attachKind = "all"
	}
	t := ui.PageTheme()
	toolPane(tr("附件"), func() {
		kind := ui.Choice(&m.attachKind, []string{"all", "image", "doc"}, func(k string) string { return kinds[k] }).Small()
		field := ui.TextField(&m.attachQuery, tr("搜索附件"), tr("搜索文件名或文件类型")).Icon(m.symbol("magnifyingglass")).Small().Width(234)
		if m.searchChanged(field, &m.attachQuery) || kind.Changed() {
			m.locatingAttachment = nil
			m.attachSearch(0)
		}
	}, func() {
		if m.attachLoading {
			m.toolEmpty("paperclip", tr("正在查找附件…"), "")
			return
		}
		if m.attachFailed {
			ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
				ui.Text(tr("附件读取失败")).FontSize(16).Bold()
				if ui.Button(tr("重试")).Small().Clicked() {
					m.attachSearch(m.attachOffset)
				}
			})
			return
		}
		if len(m.attachList) == 0 {
			if m.attachKind != "all" || strings.TrimSpace(m.attachQuery) != "" {
				ui.Column().FillWidth().Grow(1).Items(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
					m.icon("tool:magnifyingglass", 25)
					ui.Text(tr("没有匹配的附件")).FontSize(16).Bold()
					ui.Text(tr("尝试其他关键词，或选择全部类型。")).Muted()
					if ui.Button(tr("清除筛选")).Small().Clicked() {
						m.attachQuery, m.attachKind = "", "all"
						m.locatingAttachment = nil
						m.attachSearch(0)
					}
				})
			} else {
				m.toolEmpty("paperclip", tr("暂无附件"), tr("对话中已归档的图片和文档会显示在这里。"))
			}
			return
		}
		ui.Row().FillWidth().Height(36).PadX(20).Gap(15).Items(ui.Center).Children(func() {
			if m.attachTotal == 1 {
				ui.Text(tr("1 个文件")).FontSize(12).Muted().Grow(1)
			} else {
				ui.Textf(tr("%d 个文件"), m.attachTotal).FontSize(12).Muted().Grow(1)
			}
			ui.Text(tr("大小")).Width(78).TextEnd().FontSize(12).Muted()
			ui.Text(tr("时间")).Width(130).TextCenter().FontSize(12).Muted()
			ui.Text(tr("操作")).Width(160).TextCenter().FontSize(12).Muted()
		})
		divider()
		ui.KeyInt(m.attachOffset)
		ui.Scroll().FillWidth().Grow(1).PadX(20).Scrollbars().Children(func() {
			for i, a := range m.attachList {
				if i > 0 {
					divider()
				}
				ui.Key(a.ID)
				ui.Row().FillWidth().Gap(15).Items(ui.Center).Height(66).Children(func() {
					file := hit(ui.Row().Width(0).Grow(1).Items(ui.Center).Gap(15).PadY(5), tr("查看附件 ")+a.Filename, false)
					file.Children(func() {
						ui.Column().Size(44, 44).Items(ui.Center).Justify(ui.Center).Background(t.Muted).Radius(8).Children(func() {
							if pic := m.thumbs[a.ID]; pic.Width > 0 && pic.Height > 0 && a.image() {
								scale := 40 / float32(max(pic.Width, pic.Height))
								ui.Image(pic).Size(float32(pic.Width)*scale, float32(pic.Height)*scale)
							} else {
								m.icon("paperclip", 19)
							}
						})
						ui.Column().Width(0).Grow(1).Gap(5).Children(func() {
							ui.Text(strings.Join(strings.Fields(a.Filename), " ")).FillWidth().Bold().FontSize(13).Ellipsis().EllipsisTooltip(true)
							ui.Row().FillWidth().Items(ui.Center).Gap(6).Children(func() {
								if m.icons[a.Platform].Width > 0 {
									m.icon(a.Platform, 13)
								}
								origin := m.platformName(a.Platform)
								if a.ConversationTitle != "" {
									origin += "  ·  " + conversationTitle(a.ConversationTitle)
								}
								ui.Text(origin).Width(0).Grow(1).Muted().FontSize(12).Ellipsis().EllipsisTooltip(true)
							})
						})
					})
					if file.Clicked() {
						m.previewAttachment(a)
					}
					ui.Text(attachmentSize(a)).Width(78).TextEnd().Muted().FontSize(12)
					ui.Text(adminDate(a.CreatedAt)).Width(130).TextCenter().Muted().FontSize(12)
					ui.Row().Width(160).Items(ui.Center).Gap(4).Children(func() {
						pending := m.locatingAttachment != nil && m.locatingAttachment.ID == a.ID
						if ui.Button(tr("查看原文")).Small().Ghost().Width(76).Disabled(pending).Clicked() {
							m.showAttachmentSource(a)
						}
						label := tr("预览")
						if !a.image() {
							label = tr("详情")
						}
						if ui.Button(label).Small().Outline().Width(80).Clicked() {
							m.previewAttachment(a)
						}
					})
				})
			}
		})
		if m.attachTotal > pageSize || m.attachOffset > 0 {
			divider()
			ui.Row().FillWidth().Height(46).PadX(20).Items(ui.Center).Gap(10).Children(func() {
				ui.Textf(tr("第 %d–%d 个，共 %d 个"), m.attachOffset+1, m.attachOffset+len(m.attachList), m.attachTotal).FontSize(12).Muted()
				ui.Spacer()
				if ui.Button(tr("上一页")).Small().Ghost().Disabled(m.attachOffset == 0).Clicked() {
					m.attachSearch(m.attachOffset - pageSize)
				}
				ui.Textf("%d / %d", m.attachOffset/pageSize+1, max(1, (m.attachTotal+pageSize-1)/pageSize)).FontSize(12).Muted()
				if ui.Button(tr("下一页")).Small().Ghost().Disabled(m.attachOffset+pageSize >= m.attachTotal).Clicked() {
					m.attachSearch(m.attachOffset + pageSize)
				}
			})
		}
	})
}

func (m *model) showAttachmentSource(a attachment) {
	m.locatingAttachment = &a
	if m.pane == "" {
		m.finishAttachmentSource(&a, m.reader, nil)
		return
	}
	var data struct{ Conversation detail }
	m.api("GET", readerPath(a.ConversationID), nil, &data, func(err error) {
		m.finishAttachmentSource(&a, data.Conversation, err)
	})
}

// 同步可能重排消息或替换附件，仅使用当前仍包含该附件的原文序号。
func (a attachment) sourceSeq(d detail) (int, bool) {
	if a.ID == "" || a.MessageID == "" || a.ConversationID == "" || d.ID != a.ConversationID {
		return 0, false
	}
	for _, msg := range d.Messages {
		if msg.ID != a.MessageID {
			continue
		}
		for _, raw := range msg.Attachments {
			var file struct{ ID string }
			if json.Unmarshal(raw, &file) == nil && file.ID == a.ID {
				return msg.Seq, true
			}
		}
		break
	}
	return 0, false
}

// 核对原文归属后再离开列表，迟到的响应不能打断当前预览。
func (m *model) finishAttachmentSource(a *attachment, d detail, err error) {
	if m.locatingAttachment != a {
		return
	}
	m.locatingAttachment = nil
	if err != nil {
		m.notice(tr("读取原文失败，请重试"))
		return
	}
	seq, ok := a.sourceSeq(d)
	if !ok {
		m.notice(tr("原文已变化，请重新选择附件"))
		return
	}
	if m.pane == "" {
		m.clearImage()
		m.focusReader(seq)
	} else {
		m.showLoadedMessage(d, seq)
	}
}

func (m *model) clearImage() {
	m.imageRevision++
	m.picture = gfx.Bitmap{}
	m.attachmentPreview = attachment{}
	m.locatingAttachment = nil
	m.imageLoading, m.missingLocal = false, false
	m.canRecoverAttachment = false
}

func (m *model) previewAttachment(a attachment) {
	m.clearImage()
	// 只允许补全原本没有归档文件的本地占位，路径失效不能被当作空记录覆盖。
	m.canRecoverAttachment = a.LocalPath == "" && a.SizeBytes == 0 && a.SourceURL == "" &&
		strings.TrimSpace(a.Filename) != "" && filepath.IsLocal(a.Filename) && filepath.Base(a.Filename) == a.Filename && a.Filename != "."
	path := attachmentPath(m.service.DataDir, a.LocalPath)
	m.missingLocal = a.LocalPath != "" && path == ""
	a.LocalPath = path
	m.attachmentPreview = a
	m.imageZoom = 1
	rev := m.imageRevision
	if a.image() {
		m.imageLoading = true
		go func() {
			p := photo(a.LocalPath, 1600)
			m.post(func() {
				if rev != m.imageRevision {
					return
				}
				m.imageLoading = false
				if p.Width == 0 {
					m.notice(tr("此格式无法预览，可用默认应用查看"))
					return
				}
				m.imageID++
				p.ID = 1000 + m.imageID
				m.picture = p
			})
		}()
	}
}

func (m *model) recoverAttachment(a attachment, rev int, path string) {
	if rev != m.imageRevision || a.ID != m.attachmentPreview.ID || !m.canRecoverAttachment || m.recovering {
		return
	}
	if filepath.Base(path) != a.Filename {
		m.notice(tr("请选择同名文件：") + a.Filename)
		return
	}
	m.recovering = true
	m.backend("recoverAttachment", []any{map[string]any{"id": a.ID, "path": path}}, nil, func(raw json.RawMessage, err error) {
		m.recovering = false
		var saved attachment
		if err == nil {
			err = json.Unmarshal(raw, &saved)
		}
		if err == nil && (saved.ID != a.ID || saved.MessageID != a.MessageID || saved.ConversationID != a.ConversationID || saved.LocalPath == "" || saved.SizeBytes <= 0) {
			err = errors.New(tr("附件记录已变化，请刷新后重试"))
		}
		if err != nil {
			if rev == m.imageRevision {
				m.fail(err)
			}
			return
		}
		saved.ConversationTitle, saved.Platform, saved.MessageSeq = a.ConversationTitle, a.Platform, a.MessageSeq
		for i := range m.attachList {
			if m.attachList[i].ID == a.ID {
				m.attachList[i] = saved
				break
			}
		}
		m.refreshReaderAttachment(saved, raw)
		if m.pane == "attachments" && (saved.image() || m.attachLoading) {
			m.attachSearch(m.attachOffset)
		}
		// 写入期间允许返回原文或切换附件，只更新仍在查看的这一项。
		if m.attachmentPreview.ID == a.ID && m.canRecoverAttachment {
			m.previewAttachment(saved)
			m.notice(tr("已补全附件"))
		}
	})
}

// 来源可能把 PNG 转成 JPEG 却保留原名。搜索沿用原名，另存时按归档图片格式建议后缀。
func (a attachment) saveName() string {
	if a.html() {
		if strings.EqualFold(filepath.Ext(a.Filename), ".bin") {
			return a.Filename
		}
		return a.Filename + ".bin"
	}
	ext := filepath.Ext(a.Filename)
	suffix := strings.ToLower(filepath.Ext(a.LocalPath))
	switch suffix {
	case ".png", ".jpg", ".gif", ".webp", ".avif":
		if strings.HasPrefix(a.MimeType, "image/") && !strings.EqualFold(ext, suffix) &&
			!(suffix == ".jpg" && strings.EqualFold(ext, ".jpeg")) {
			return strings.TrimSuffix(a.Filename, ext) + suffix
		}
	}
	return a.Filename
}

func (m *model) imagePage() {
	a := m.attachmentPreview
	html := a.html()
	t := ui.PageTheme()
	toolPane(tr("附件预览"), func() {
		if ui.Button(tr("返回")).Icon(m.symbol("chevron.left")).Small().Ghost().Clicked() {
			m.clearImage()
		}
		if ui.Button(tr("查看原文")).Small().Outline().Disabled(m.locatingAttachment != nil).Clicked() {
			m.showAttachmentSource(a)
		}
		if m.canRecoverAttachment && ui.Button(tr("选择同名文件…")).Small().Primary().Disabled(m.recovering).Clicked() {
			rev := m.imageRevision
			m.pickFile(tr("选择同名原件（不超过 32 MiB）"), func(path string) {
				m.recoverAttachment(a, rev, path)
			})
		}
		if a.LocalPath != "" && ui.Button(tr("另存为…")).Small().Primary().Clicked() {
			m.download("/api/attachments/"+url.PathEscape(a.ID), nil, a.saveName())
		}
	}, func() {
		ui.Column().FillWidth().Grow(1).Pad(20).Gap(14).Children(func() {
			ui.Row().FillWidth().Gap(10).Items(ui.Center).Children(func() {
				m.icon("paperclip", 20)
				ui.Column().Width(0).Grow(1).Gap(4).Children(func() {
					ui.Text(strings.Join(strings.Fields(a.Filename), " ")).FillWidth().FontSize(15).Bold().Ellipsis().EllipsisTooltip(true)
					details := []string{attachmentSize(a)}
					if m.missingLocal && a.SizeBytes > 0 {
						details[0] = adminBytes(a.SizeBytes)
					}
					if a.MimeType != "" {
						details = append(details, a.MimeType)
					}
					if a.ConversationTitle != "" {
						details = append(details, conversationTitle(a.ConversationTitle))
					}
					ui.Text(strings.Join(details, "  ·  ")).FillWidth().Ellipsis().EllipsisTooltip(true).FontSize(12).Muted()
				})
				if !html && a.SourceURL != "" && ui.Button(tr("打开来源链接")).Ghost().Small().Clicked() && !openPath(a.SourceURL, true) {
					m.notice(tr("无法打开来源链接"))
				}
				if !html && a.LocalPath != "" && ui.Button(tr("用默认应用查看")).Small().Outline().Clicked() && !openPath(a.LocalPath, false) {
					m.notice(tr("无法打开文件"))
				}
			})
			if a.LocalPath == "" {
				hint := tr("仅保存附件信息，未复制文件。可回到原文核对。")
				if m.canRecoverAttachment {
					hint = tr("请选择同名、非空且不超过 32 MiB 的本地原件。已归档文件不会被覆盖。")
				} else if m.missingLocal {
					hint = tr("已归档的文件不在原位置。请检查备份，或回到原文核对。")
				} else if a.SourceURL != "" && !html {
					hint = tr("可打开来源链接，或返回原文核对附件信息。")
				}
				m.toolEmpty("paperclip", tr("本地未找到该附件"), hint)
				return
			}
			if html {
				m.toolEmpty("paperclip", tr("HTML 附件仅可另存"), tr("为避免运行网页脚本，已停用预览和直接打开。另存时默认添加 .bin 后缀。"))
				return
			}
			if m.imageLoading {
				m.toolEmpty("paperclip", tr("正在生成预览…"), "")
				return
			}
			p := m.picture
			if p.Width == 0 || p.Height == 0 {
				m.toolEmpty("paperclip", tr("暂无内嵌预览"), tr("可用默认应用查看文件，或另存到其他位置。"))
				return
			}
			view := ui.PageBounds()
			width, height := view.Width-m.sidebarWidth()-76, view.Height-226
			if m.toast != "" {
				height -= 42
			}
			scale := m.imageZoom * min(1, max(1, width)/float32(p.Width), max(1, height)/float32(p.Height))
			w, h := float32(p.Width)*scale, float32(p.Height)*scale
			ui.Key(a.ID)
			ui.Scroll().FillWidth().Grow(1).Sideways().Scrollbars().Background(t.Muted).Radius(10).Pad(14).Children(func() {
				ui.Row().FillWidth().MinWidth(w).Height(max(h, height)).Justify(ui.Center).Items(ui.Center).Children(func() {
					ui.Image(p).Size(w, h)
				})
			})
			ui.Row().FillWidth().Items(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
				if ui.Button(tr("缩小")).Ghost().Small().Disabled(m.imageZoom <= 0.25).Clicked() {
					m.imageZoom = max(0.25, m.imageZoom-0.25)
				}
				ui.Textf("%.0f%%", scale*100).Width(54).TextCenter().FontSize(12).Muted()
				if ui.Button(tr("放大")).Ghost().Small().Disabled(m.imageZoom >= 3).Clicked() {
					m.imageZoom = min(3, m.imageZoom+0.25)
				}
				if ui.Button(tr("适合窗口")).Outline().Small().Clicked() {
					m.imageZoom = 1
				}
			})
		})
	})
}
