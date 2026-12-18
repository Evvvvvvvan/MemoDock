package main

/*
#cgo LDFLAGS: -framework Cocoa -framework ImageIO -framework ServiceManagement
#include <stdlib.h>
#include "host_darwin.h"
*/
import "C"

import (
	"os"
	"path/filepath"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

const (
	fileManagerName  = "访达"
	logoFilename     = "icon.icns"
	commandKeys      = "⌘ K"
	searchKeys       = "⌘F"
	loginHint        = "登录这台 Mac 时自动启动 MemoDock。"
	loginUnavailable = "请在系统设置的登录项中检查授权。"
	backgroundHint   = "在菜单栏运行时，只读取有变化的文件。"
)

var current *model

func release(p *C.char) { C.free(unsafe.Pointer(p)) }
func raise(pid int)     { C.MDRaise(C.int(pid)) }
func mathLayout(assets string, data []byte) []byte {
	path := C.CString(filepath.Join(assets, "katex.min.js"))
	defer release(path)
	input := C.CString(string(data))
	defer release(input)
	result := C.MDMath(path, input)
	if result == nil {
		return nil
	}
	defer release(result)
	return []byte(C.GoString(result))
}
func alert(text string) {
	s := C.CString(tr(text))
	defer release(s)
	C.MDAlert(s)
}
func copyText(text string) bool {
	s := C.CString(text)
	defer release(s)
	return C.MDCopy(s) != 0
}
func openTarget(value string, external bool) bool {
	var flag C.int
	if external {
		flag = 1
	} else if _, err := os.Stat(value); err != nil {
		return false
	}
	s := C.CString(value)
	defer release(s)
	return C.MDOpen(s, flag) != 0
}
func imageBitmap(path string, id uint64, size int) gfx.Bitmap {
	s := C.CString(path)
	defer release(s)
	pixels := make([]byte, size*size*4)
	if C.MDIcon(s, (*C.uchar)(&pixels[0]), C.int(size)) == 0 {
		return gfx.Bitmap{}
	}
	return gfx.Bitmap{ID: id, Pix: pixels, Width: size, Height: size, Stride: size * 4}
}

func (m *model) loadLogo(path string) error {
	m.icons["memodock"] = imageBitmap(path, uint64(len(m.icons)+1), 136)
	return nil
}

func loginState(change int) map[string]bool {
	state := C.MDLogin(C.int(change))
	return map[string]bool{"openAtLogin": state == 1, "supported": state >= 0}
}

func (m *model) windowOpened() {
	current = m
	C.MDMenuInstall(C.int(btoi(useEnglish.Load())))
}

//export MDAction
func MDAction(tag C.int) {
	if current != nil {
		current.menuAction(int(tag))
	}
}

func panel(kind int, title string) string {
	if kind != 2 {
		title = tr(title)
	}
	s := C.CString(title)
	defer release(s)
	path := C.MDPanel(C.int(kind), s)
	if path == nil {
		return ""
	}
	defer release(path)
	return C.GoString(path)
}

func (m *model) confirm(title, details string, fn func()) {
	m.post(func() {
		a, b := C.CString(tr(title)), C.CString(tr(details))
		defer release(a)
		defer release(b)
		if C.MDConfirm(a, b, C.int(btoi(useEnglish.Load()))) != 0 {
			fn()
		}
	})
}

func photo(path string, size int) gfx.Bitmap {
	s := C.CString(path)
	defer release(s)
	pixels := make([]byte, size*size*4)
	var w, h C.int
	if C.MDImage(s, (*C.uchar)(&pixels[0]), C.int(size), &w, &h) == 0 {
		return gfx.Bitmap{}
	}
	return gfx.Bitmap{Pix: pixels[:w*h*4], Width: int(w), Height: int(h), Stride: 4 * int(w)}
}
