#include <windows.h>
#include <stdlib.h>

// Go 侧按字节传入 UTF-8，显式长度可保留文本中的空字符。
static WCHAR *md_wide(const char *text, int len, int *count) {
	WCHAR *wide = malloc((size_t)len * sizeof(WCHAR));
	if (!wide) return NULL;
	*count = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text, len, wide, len);
	if (*count > 0) return wide;
	free(wide);
	return NULL;
}
