package update

/*
#cgo LDFLAGS: -framework CFNetwork -framework CoreFoundation
#include <CFNetwork/CFNetwork.h>
#include <stdlib.h>
#include <string.h>

// 只取系统为目标主机选择的第一项静态代理，不执行自动配置脚本。
static int md_update_proxy(const char *origin, char *host, int size, int *port) {
	CFURLRef url = CFURLCreateWithBytes(NULL, (const UInt8 *)origin, strlen(origin), kCFStringEncodingUTF8, NULL);
	if (!url) return 0;
	CFDictionaryRef settings = CFNetworkCopySystemProxySettings();
	CFArrayRef list = settings ? CFNetworkCopyProxiesForURL(url, settings) : NULL;
	int result = 0;
	if (list && CFArrayGetCount(list)) {
		CFDictionaryRef entry = CFArrayGetValueAtIndex(list, 0);
		CFStringRef type = CFDictionaryGetValue(entry, kCFProxyTypeKey);
		CFStringRef name = CFDictionaryGetValue(entry, kCFProxyHostNameKey);
		CFNumberRef number = CFDictionaryGetValue(entry, kCFProxyPortNumberKey);
		if (type && name && number && CFStringGetCString(name, host, size, kCFStringEncodingUTF8)
			&& CFNumberGetValue(number, kCFNumberIntType, port)) {
			if (CFEqual(type, kCFProxyTypeHTTP) || CFEqual(type, kCFProxyTypeHTTPS)) result = 1;
			if (CFEqual(type, kCFProxyTypeSOCKS)) result = 2;
		}
	}
	if (list) CFRelease(list);
	if (settings) CFRelease(settings);
	CFRelease(url);
	return result;
}
*/
import "C"

import (
	"net"
	"net/url"
	"strconv"
	"unsafe"
)

func systemProxy(host string) *url.URL {
	origin := C.CString("https://" + host + "/")
	defer C.free(unsafe.Pointer(origin))
	var name [1024]C.char
	var port C.int
	kind := C.md_update_proxy(origin, &name[0], C.int(len(name)), &port)
	if kind == 0 || port <= 0 || port > 65535 {
		return nil
	}
	scheme := "http"
	if kind == 2 {
		scheme = "socks5"
	}
	return &url.URL{Scheme: scheme, Host: net.JoinHostPort(C.GoString(&name[0]), strconv.Itoa(int(port)))}
}
