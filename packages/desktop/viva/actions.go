package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type callback struct {
	preview func(json.RawMessage)
	done    func(json.RawMessage, error)
}

func (m *model) backend(method string, args []any, preview func(json.RawMessage), done func(json.RawMessage, error)) int64 {
	m.nextID++
	id := m.nextID
	if args == nil {
		args = []any{}
	}
	raw, err := json.Marshal(map[string]any{"id": id, "method": method, "args": args})
	if err == nil && !m.send(raw) {
		err = errors.New(tr("服务繁忙，请稍后重试"))
	}
	if err != nil {
		m.post(func() {
			if done != nil {
				done(nil, err)
			} else {
				m.fail(err)
			}
		})
		return id
	}
	m.pending[id] = callback{preview, done}
	return id
}

// 暂定结果和最终结果共用请求编号，只有最终结果释放回调。
func (m *model) dispatch(p packet) {
	cb, ok := m.pending[p.ID]
	if !ok {
		return
	}
	if p.Preview != nil && p.Error == "" {
		if cb.preview != nil {
			cb.preview(p.Preview)
		}
		return
	}
	delete(m.pending, p.ID)
	var err error
	if p.Error != "" {
		err = errors.New(p.Error)
	}
	if cb.done != nil {
		cb.done(p.Result, err)
	} else if err != nil {
		m.fail(err)
	}
}

func (m *model) notice(s string) {
	if m.clearToast != nil {
		m.clearToast()
	}
	m.toast = s
	m.clearToast = m.application.PostAfter(4500*time.Millisecond, func() {
		m.toast = ""
		m.wake.Invalidate()
	})
	m.wake.Invalidate()
}

func (m *model) fail(err error) {
	if err != nil {
		m.notice(err.Error())
	}
}

type archiveFile struct {
	io.Reader
	name, format string
	length       int64
}

type localStatusError struct {
	code    int
	message string
}

func (e localStatusError) Error() string { return e.message }

func (m *model) fetch(ctx context.Context, method, path string, body any) (*http.Response, error) {
	if !strings.HasPrefix(path, "/api/") {
		return nil, errors.New(tr("无效的本地请求"))
	}
	if m.connected != nil {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-m.connected:
		}
	}
	var reader io.Reader
	switch data := body.(type) {
	case archiveFile:
		reader = data.Reader
	case []byte:
		reader = bytes.NewReader(data)
	case nil:
	default:
		b, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.service.APIBaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-MemoDock-Token", m.service.AuthToken)
	switch data := body.(type) {
	case archiveFile:
		req.ContentLength = data.length
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("X-MemoDock-Filename", data.name)
		req.Header.Set("X-MemoDock-Format", data.format)
	case []byte:
		req.Header.Set("Content-Type", "application/octet-stream")
	case nil:
	default:
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		var msg struct{ Error string }
		if json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&msg) != nil || msg.Error == "" {
			msg.Error = fmt.Sprintf(tr("本地服务返回 %d"), res.StatusCode)
		}
		return nil, localStatusError{code: res.StatusCode, message: msg.Error}
	}
	return res, nil
}

func (m *model) api(method, path string, body, output any, done func(error)) {
	go func() {
		ctx, cancel := context.WithTimeout(m.ctx, 3*time.Minute)
		defer cancel()
		res, err := m.fetch(ctx, method, path, body)
		if err == nil {
			defer res.Body.Close()
			if output == nil {
				_, err = io.Copy(io.Discard, res.Body)
			} else {
				err = json.NewDecoder(res.Body).Decode(output)
			}
		}
		m.post(func() {
			if done != nil {
				done(err)
			} else {
				m.fail(err)
			}
		})
	}()
}

func (m *model) download(path string, body any, filename string) {
	m.save(filename, func() (io.ReadCloser, error) {
		method := "GET"
		if body != nil {
			method = "POST"
		}
		res, err := m.fetch(m.ctx, method, path, body)
		if err != nil {
			return nil, err
		}
		return res.Body, nil
	})
}
func (m *model) saveFile(filename string, data []byte) {
	m.save(filename, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil })
}
func (m *model) save(name string, source func() (io.ReadCloser, error)) {
	m.pick(2, filepath.Base(name), func(path string) {
		go func() {
			r, err := source()
			if err == nil {
				defer r.Close()
				err = saveTo(path, r)
			}
			m.post(func() {
				if err != nil {
					m.fail(err)
				} else {
					m.notice(tr("已保存 ") + filepath.Base(path))
				}
			})
		}()
	})
}

// 只有完整写入后才替换用户选中的文件，网络中断时保留原件。
func saveTo(path string, r io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".memo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, r)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (m *model) platformName(id string) string {
	if id == "alma" {
		return "Alma"
	}
	for _, p := range m.platforms {
		if p.ID == id {
			return tr(p.Name)
		}
	}
	return id
}

func (m *model) goBack() {
	if m.attachmentPreview.ID != "" {
		m.clearImage()
		return
	}
	if d := m.device; d != nil && m.pane != "commands" && (d.busy == "host" || d.busy == "join") {
		m.notice(tr("正在连接设备，请稍候"))
		return
	}
	if d := m.device; d != nil && m.pane != "commands" && d.route == "我的设备组" && d.group.Role == "" && d.group.setup != "" {
		d.group.setup, d.code = "", ""
		d.group.showCloud, d.group.standby = false, deviceVault{}
		m.setDeviceError("")
		m.wake.Invalidate()
		return
	}
	if m.pane == "relay" && m.relayState.panel != "" {
		if m.relayState.device != nil {
			m.closeDevice()
			if m.relayState.dirty {
				m.relayEnter()
			}
			return
		}
		m.relayBack()
		return
	}
	if m.pane == "device" && m.device != nil && m.device.State != "" {
		m.finishDeviceTransfer()
		return
	}
	if m.pane == "commands" {
		if m.relayState.device != nil || m.commandFrom == "" || m.commandFrom == "settings" || m.commandFrom == "webpair" {
			m.pane = m.commandFrom
			if m.pane == "settings" || m.pane == "webpair" {
				m.adminReload()
			}
			m.wake.Invalidate()
		} else {
			m.openView(m.commandFrom, m.commandRoute)
		}
		m.back = m.commandBack
		return
	}
	if m.back == "commands" {
		m.pane, m.back, m.commandFocus = "commands", "", true
		m.commandSearch(m.selected)
		m.wake.Invalidate()
		return
	}
	if m.back != "" {
		pane := m.back
		m.back = ""
		m.openView(pane, "")
		return
	}
	m.leavePane()
}

func (m *model) leavePane() {
	m.clearImage()
	if m.pairingOpen() {
		m.clearPairingCode()
	}
	if m.pane == "commands" && m.relayState.device != nil {
		m.pane = m.commandFrom
	}
	if m.pane == "relay" {
		m.relayLeave()
	} else if m.pane == "device" {
		m.closeDevice()
	}
	m.pane, m.back = "", ""
	m.wake.Invalidate()
}

// 离开上下文时释放项目数据，返回时根据原页签重新读取。
func (m *model) returnPane() string {
	if m.pane == "relay" && m.relayState.panel == "context" {
		return "context"
	}
	return m.pane
}

// 接力与MCP证据只显示校验过版本和消息序号的原文。
func (m *model) showLoadedMessage(d detail, seq int) {
	from := m.returnPane()
	m.leavePane()
	m.back = from
	if m.stopRead != nil {
		m.stopRead()
	}
	m.readID++
	if m.reader.ID != d.ID {
		m.resetReader()
	}
	m.selected, m.reader = d.ID, d
	m.focusReader(seq)
}

func (m *model) showMessage(id string, seq int) {
	from := m.pane
	m.leavePane()
	m.back = from
	m.selectAt(id, seq)
}

func (m *model) openView(view, id string) {
	if view == "conversations" && id != "" {
		m.showMessage(id, -1)
		return
	}
	if view == "conversations" || view == "starred" {
		m.choose("", view == "starred")
		return
	}
	m.clearImage()
	if view == "commands" {
		if m.pane == "commands" || m.back == "commands" {
			m.goBack()
			return
		}
		m.commandFrom, m.commandBack, m.commandRoute = m.returnPane(), m.back, ""
		m.commandFocus, m.command = true, ""
		// 快速命令暂时遮住设备面板，只有真正切换页面才撤销邀请和清除密钥。
		if d := m.relayState.device; d != nil {
			if m.pane == "device" {
				m.commandRoute = d.route
			}
			m.pane, m.back = "commands", ""
			m.commandSearch("")
			m.wake.Invalidate()
			return
		}
	} else if m.pane == "commands" && m.relayState.device != nil {
		m.goBack()
		if view == "relay" && m.pane == "relay" {
			m.goBack()
			return
		}
		if view == "device" {
			m.openDevicePage(id)
			return
		}
	}
	if m.pairingOpen() && view != "commands" {
		m.clearPairingCode()
	}
	if m.pane == "relay" && view != "relay" {
		m.relayLeave()
	} else if m.pane == "device" && view != "device" {
		m.closeDevice()
	}
	if m.pane != view {
		m.back = ""
		// 从设置里的配对和备份入口进入时，返回到原设置页签。
		if m.pane == "settings" && (view == "webpair" || view == "device" && id != "") {
			m.back = "settings"
		}
	}
	if view == "context" {
		view, m.relayState.panel = "relay", "context"
	}
	m.pane = view
	switch view {
	case "relay":
		m.relayEnter()
	case "device":
		m.openDevicePage(id)
	case "agents", "settings", "mcp", "webpair":
		m.adminEnter()
	case "attachments":
		m.attachSearch(false)
	case "commands":
		m.commandSearch("")
	}
	m.wake.Invalidate()
}
