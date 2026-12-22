package update

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

func TestFeedWindowsProxy(t *testing.T) {
	_ = systemProxy("api.github.com")
	for _, tc := range []struct{ server, bypass, want string }{
		{"http=localhost:9;https=localhost:10", "<local>", "http://localhost:10"},
		{"127.0.0.1:1234", "github.com", ""},
		{"http=localhost:9", "", ""},
		{"https://localhost:14", "example.org", "https://localhost:14"},
		{"localhost:10", "*.github.com", ""},
		{"ftp://localhost:8", "", ""},
		{"", "", ""},
	} {
		var got string
		if p := windowsProxy("api.github.com", tc.server, tc.bypass); p != nil {
			got = p.String()
		}
		if got != tc.want {
			t.Errorf("HTTPS 代理选择错误，实际为 %q，期望 %q", got, tc.want)
		}
	}
	if !errors.Is(installError(windows.ERROR_WRITE_PROTECT), ErrReadOnly) ||
		!errors.Is(installError(windows.ERROR_DISK_FULL), ErrDiskFull) {
		t.Fatal("只读磁盘与空间不足应显示不同恢复方式")
	}
}
