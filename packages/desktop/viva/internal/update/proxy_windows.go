package update

import (
	"net/url"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var currentProxy = windows.NewLazySystemDLL("winhttp.dll").NewProc("WinHttpGetIEProxyConfigForCurrentUser")
var freeProxy = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")

// 只使用当前用户的静态 HTTPS 代理和例外列表，不读取登录凭据或下载 PAC。
func systemProxy(host string) *url.URL {
	var config struct {
		autoDetect                 int32
		autoConfig, server, bypass *uint16
	}
	if ok, _, _ := currentProxy.Call(uintptr(unsafe.Pointer(&config))); ok == 0 {
		return nil
	}
	for _, p := range []*uint16{config.autoConfig, config.server, config.bypass} {
		if p != nil {
			defer freeProxy.Call(uintptr(unsafe.Pointer(p)))
		}
	}
	return windowsProxy(host, windows.UTF16PtrToString(config.server), windows.UTF16PtrToString(config.bypass))
}

func windowsProxy(host, server, bypass string) *url.URL {
	if bypassProxy(host, bypass) {
		return nil
	}
	for _, entry := range strings.FieldsFunc(server, func(r rune) bool { return r == ';' || r == ' ' }) {
		if kind, value, ok := strings.Cut(entry, "="); ok {
			if !strings.EqualFold(kind, "https") {
				continue
			}
			entry = value
		}
		if !strings.Contains(entry, "://") {
			entry = "http://" + entry
		}
		u, err := url.Parse(entry)
		if err == nil && u.Hostname() != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "socks5") {
			return u
		}
	}
	return nil
}
