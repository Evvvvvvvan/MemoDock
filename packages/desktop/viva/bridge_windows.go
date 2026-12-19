package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"memodock/desktop/internal/bundle"
	"os"
	"path/filepath"
	"strings"

	"github.com/vivaui/viva/app"
	"golang.org/x/sys/windows"
)

const (
	fileManagerName  = "资源管理器"
	logoFilename     = "icon.png"
	commandKeys      = "Ctrl+K"
	searchKeys       = "Ctrl+F"
	loginHint        = "登录Windows时自动启动MemoDock。"
	loginUnavailable = "请在Windows设置中检查启动应用权限。"
	backgroundHint   = "在系统托盘运行时，只读取有变化的文件。"
)

func reopenEvent(pid int) *uint16 {
	name, _ := windows.UTF16PtrFromString(fmt.Sprintf("Local\\MemoDock.Show.%d", pid))
	return name
}

func raise(pid int) {
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, reopenEvent(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(event)
	windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(uintptr(pid))
	if err := windows.SetEvent(event); err != nil {
		alert(err.Error())
	}
}

func (m *model) windowOpened() {
	// 始终通过Viva恢复窗口，保证托盘隐藏状态与实际窗口一致。
	event, err := windows.CreateEvent(nil, 0, 0, reopenEvent(os.Getpid()))
	if err != nil {
		if event != 0 {
			windows.CloseHandle(event)
		}
		m.fail(err)
		return
	}
	go func() {
		defer windows.CloseHandle(event)
		// 退出时打断等待，唤醒操作结束前不能关闭同一个句柄。
		done := make(chan struct{})
		stop := context.AfterFunc(m.ctx, func() {
			defer close(done)
			if err := windows.SetEvent(event); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		})
		defer func() {
			if !stop() {
				<-done
			}
		}()
		for {
			if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
				m.post(func() { m.fail(err) })
				return
			}
			if m.ctx.Err() != nil {
				return
			}
			m.post(m.window.Show)
		}
	}()
}

func messageBox(title, text string, flags uint32) int32 {
	caption, _ := windows.UTF16PtrFromString(strings.ReplaceAll(tr(title), "\x00", "�"))
	message, _ := windows.UTF16PtrFromString(strings.ReplaceAll(tr(text), "\x00", "�"))
	result, err := windows.MessageBox(0, message, caption, windows.MB_TASKMODAL|flags)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	return result
}

func alert(text string) {
	messageBox("MemoDock", text, windows.MB_ICONERROR)
}

func (m *model) confirm(title, details string, fn func()) {
	m.post(func() {
		const idOK = 1
		if messageBox(title, details, windows.MB_OKCANCEL|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2) == idOK {
			fn()
		}
	})
}

func copyText(text string) bool { return app.SetClipboardText(text) == nil }

func openTarget(value string, external bool) bool {
	if external {
		return app.OpenURL(value) == nil
	}
	// 工作目录和附件路径可能来自导入记录，只打开本地目录和可阅读的文档。
	if len(filepath.VolumeName(value)) != 2 || strings.Contains(value[2:], ":") {
		return false
	}
	info, err := os.Lstat(value)
	if err != nil {
		return false
	}
	if info.IsDir() {
		path, err := windows.UTF16PtrFromString(value)
		return err == nil && windows.ShellExecute(0, nil, path, nil, nil, windows.SW_SHOWNORMAL) == nil
	}
	if info.Mode().IsRegular() {
		switch strings.ToLower(filepath.Ext(value)) {
		case ".pdf", ".txt", ".md", ".rtf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".csv", ".json",
			".png", ".jpg", ".jpeg", ".webp", ".mp3", ".wav", ".mp4", ".mov":
			return app.OpenPath(value) == nil
		}
	}
	return revealPath(value)
}

func loginState(change int) map[string]bool {
	const id = "MemoDock"
	var err error
	if change >= 0 {
		err = app.SetAutostart(app.Autostart{ID: id}, change == 1)
	}
	enabled, readErr := app.AutostartEnabled(id)
	return map[string]bool{"openAtLogin": enabled, "supported": err == nil && readErr == nil}
}

func panel(kind int, title string) string {
	var path string
	var err error
	switch kind {
	case 0:
		var files []string
		files, err = app.OpenFiles(app.OpenFileOptions{Title: tr(title)})
		if len(files) > 0 {
			path = files[0]
		}
	case 1:
		path, err = app.OpenDirectory(app.OpenDirectoryOptions{Title: tr(title)})
	case 2:
		path, err = app.SaveFile(app.SaveFileOptions{
			SuggestedName: title, DefaultExtension: strings.TrimPrefix(filepath.Ext(title), "."),
		})
	}
	if err != nil {
		if !errors.Is(err, app.ErrCanceled) {
			alert(err.Error())
		}
		return ""
	}
	return path
}

// Windows没有系统JavaScriptCore，系统缺少Chakra或排版失败时保留原始公式文本。
func mathLayout(assets string, data []byte) []byte {
	// 便携包的资源可被替换，只运行随包发布的KaTeX 0.16.47。
	const katexSHA256 = "a29d2961d3146de5949d78ac7c1a9d93ae54955bad22a6db4fbe836e88e8bf48"
	script, err := bundle.ReadFile(filepath.Join(assets, "katex.min.js"))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(script)) != katexSHA256 {
		return nil
	}
	return renderWindowsMath(script, data)
}
