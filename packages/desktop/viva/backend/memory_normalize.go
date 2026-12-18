package backend

/*
#cgo windows LDFLAGS: -lnormaliz
#include <stdlib.h>
#ifdef __APPLE__
#include <CoreFoundation/CoreFoundation.h>
#elif defined(_WIN32)
#include "text_windows.h"
#endif

static char *md_nfkc(const char *text, long len, long *size) {
#ifdef __APPLE__
    CFStringRef source = CFStringCreateWithBytes(NULL, (const UInt8 *)text, len, kCFStringEncodingUTF8, false);
    if (!source) return NULL;
    CFMutableStringRef value = CFStringCreateMutableCopy(NULL, 0, source);
    CFRelease(source);
    if (!value) return NULL;
    CFStringNormalize(value, kCFStringNormalizationFormKC);
    CFIndex count = CFStringGetLength(value);
    CFIndex capacity = CFStringGetMaximumSizeForEncoding(count, kCFStringEncodingUTF8);
    char *bytes = capacity > 0 ? malloc(capacity) : NULL;
    if (bytes && CFStringGetBytes(value, CFRangeMake(0, count), kCFStringEncodingUTF8, 0, false, (UInt8 *)bytes, capacity, size) != count) {
        free(bytes);
        bytes = NULL;
    }
    CFRelease(value);
    return bytes;
#elif defined(_WIN32)
    int count;
    WCHAR *source = md_wide(text, len, &count);
    if (!source) return NULL;
    int capacity = NormalizeString(NormalizationKC, source, count, NULL, 0);
    WCHAR *value = NULL;
    char *bytes = NULL;
    // 首次查询返回的是估算值，缓冲区不足时按系统给出的实际长度重试。
    while (capacity > 0) {
        value = malloc((size_t)capacity * sizeof(WCHAR));
        if (!value) break;
        int n = NormalizeString(NormalizationKC, source, count, value, capacity);
        if (n > 0) {
            int sizeUTF8 = WideCharToMultiByte(CP_UTF8, 0, value, n, NULL, 0, NULL, NULL);
            bytes = sizeUTF8 > 0 ? malloc(sizeUTF8) : NULL;
            if (bytes && !WideCharToMultiByte(CP_UTF8, 0, value, n, bytes, sizeUTF8, NULL, NULL)) {
                free(bytes);
                bytes = NULL;
            }
            *size = sizeUTF8;
            break;
        }
        if (n >= -capacity || GetLastError() != ERROR_INSUFFICIENT_BUFFER) break;
        free(value);
        value = NULL;
        capacity = -n;
    }
    free(source);
    free(value);
    return bytes;
#else
    return NULL;
#endif
}
*/
import "C"

import (
	"strings"
	"unicode"
	"unsafe"
)

// 普通中文、ASCII 和全角标点在一次扫描内完成大小写与宽度转换。
// 兼容字符和组合字符必须先按 NFKC 归一化，保证单位、圈号和连字与原检索规则一致。
func memoryNorm(s string) string {
	normalize := false
	folded := strings.Map(func(r rune) rune {
		switch {
		case r >= 0xff01 && r <= 0xff5e:
			r -= 0xfee0
		case r < 128 || r >= 0x3400 && r <= 0x9fff || r >= 0x2018 && r <= 0x201f || r >= 0x3000 && r <= 0x3002:
		default:
			normalize = true
		}
		return unicode.ToLower(r)
	}, s)
	if normalize {
		var n C.long
		p := C.md_nfkc((*C.char)(unsafe.Pointer(unsafe.StringData(s))), C.long(len(s)), &n)
		if p != nil {
			defer C.free(unsafe.Pointer(p))
			folded = indexLower(C.GoStringN(p, C.int(n)))
		}
	}
	return storeNorm(folded)
}
