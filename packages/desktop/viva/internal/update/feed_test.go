package update

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type feedRoundTrip func(*http.Request) (*http.Response, error)

func (f feedRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func stubFeed(t *testing.T, roundTrip feedRoundTrip) {
	t.Helper()
	previous := feedHTTP.Transport
	t.Cleanup(func() { feedHTTP.Transport = previous })
	feedHTTP.Transport = roundTrip
}

func feedResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)), ContentLength: -1,
	}
}

func TestFeedVersions(t *testing.T) {
	for _, v := range [][2]string{{"0.0.10", "0.0.9"}, {"0.1.0", "0.0.12"}, {"1.0.0", "0.9.7"}} {
		if !Newer(v[0], v[1]) || Newer(v[1], v[0]) || Newer(v[0], v[0]) {
			t.Fatalf("版本顺序错误 %v", v)
		}
	}
	for _, bad := range []string{"dev", "", "v0.0.2", "01.2.3", "1.0.0-preview.5", "0.1", "1.2.3.4", "65536.0.0", "1.0.+2"} {
		if Newer(bad, "0.0.1") || Newer("5.0.0", bad) {
			t.Fatalf("接受了非正式版本 %s", bad)
		}
	}
}

func TestFeedPublicRelease(t *testing.T) {
	const payload = "desktop"
	platform := map[string]string{
		"darwin/arm64":  "macos-arm64.zip",
		"darwin/amd64":  "macos-x64.zip",
		"windows/amd64": "windows-x64.exe",
	}
	name := "MemoDock-0.0.2-" + platform[runtime.GOOS+"/"+runtime.GOARCH]
	notes := strings.Repeat("更新说明", 600)
	var assets []string
	for _, suffix := range platform {
		assets = append(assets, fmt.Sprintf(`{"name":"MemoDock-0.0.2-%s","state":"uploaded","size":7,"digest":"sha256:%x"}`,
			suffix, sha256.Sum256([]byte(payload))))
	}
	meta := fmt.Sprintf(`{"tag_name":"v0.0.2","body":%q,"assets":[%s]}`, notes, strings.Join(assets, ","))
	const target = "https://release-assets.githubusercontent.com/test"
	stubFeed(t, func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" {
			t.Fatal("检查和下载均应匿名访问")
		}
		switch req.URL.String() {
		case releaseAPI + "latest":
			return feedResponse(200, meta), nil
		case target:
			return feedResponse(200, payload), nil
		case assetBase + "v0.0.2/" + name:
			if req.Header.Get("Accept") != "application/octet-stream" {
				t.Fatal("未请求资产原件")
			}
			resp := feedResponse(302, "")
			resp.Header.Set("Location", target)
			return resp, nil
		}
		t.Fatal("请求地址不正确")
		return nil, nil
	})
	for _, current := range []string{"0.0.2", "0.1.0"} {
		if got, err := Check(t.Context(), current); err != nil || got != (Release{}) {
			t.Fatalf("相同或更低版本不应触发升级 %v %v", got, err)
		}
	}
	r, err := Check(t.Context(), "0.0.1")
	if err != nil || r.Version != "0.0.2" || r.Name != name {
		t.Fatal("未识别当前平台的安装文件", err)
	}
	task, err := json.Marshal(job{Release: r})
	if err != nil || r.Notes != notes || len(task) >= 4096 || strings.Contains(string(task), "更新说明") {
		t.Fatal("说明应保留在预览中，不应进入安装助手的任务", err)
	}
	dir := t.TempDir()
	file, err := Download(t.Context(), r, dir)
	if err != nil || file != filepath.Join(dir, name) {
		t.Fatal("未保存至指定目录", err)
	}
	if _, err = Download(t.Context(), r, dir); !errors.Is(err, os.ErrExist) {
		t.Fatal("不应覆盖已有文件", err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != payload {
		t.Fatal("下载内容不一致", err)
	}
}

func TestFeedRejectsUnverifiedFiles(t *testing.T) {
	dir := t.TempDir()
	r := Release{Version: "0.0.2", Name: assetName("0.0.2"), Size: 3, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("abc")))}
	r.URL = assetBase + "v" + r.Version + "/" + r.Name
	var location, payload string
	stubFeed(t, func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != r.URL {
			t.Fatal("请求了无效地址")
		}
		if location != "" {
			resp := feedResponse(302, "")
			resp.Header.Set("Location", location)
			return resp, nil
		}
		return feedResponse(200, payload), nil
	})
	reject := func(bad Release) {
		t.Helper()
		if _, err := Download(t.Context(), bad, dir); !errors.Is(err, ErrInvalid) {
			t.Fatal("无效更新包未被拒绝", err)
		}
		if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
			t.Fatal("遗留未验证文件", err)
		}
	}
	for _, payload = range []string{"abd", "ab", "abcd"} {
		reject(r)
	}
	for _, location = range []string{"https://example.org/x", "https://release-assets.githubusercontent.com.other.org/x", "http://objects.githubusercontent.com/x"} {
		reject(r)
	}
	bad := r
	bad.URL = "https://github.com/other/app/releases/download/v0.0.2/" + r.Name
	reject(bad)
	bad = r
	bad.Name = "../" + bad.Name
	reject(bad)
	bad = r
	bad.Name = "MemoDock-0.0.2-macos-x64.zip"
	if bad.Name == r.Name {
		bad.Name = "MemoDock-0.0.2-macos-arm64.zip"
	}
	bad.URL = assetBase + "v" + bad.Version + "/" + bad.Name
	reject(bad)
}

func TestFeedRateLimitAndCancellation(t *testing.T) {
	calls := 0
	stubFeed(t, func(*http.Request) (*http.Response, error) {
		calls++
		return feedResponse(http.StatusTooManyRequests, ""), nil
	})
	if _, err := Check(t.Context(), "0.0.1"); !errors.Is(err, ErrAuth) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Check(ctx, "0.0.1"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("已取消的检查不应继续", err)
	}
}

func TestLiveRelease(t *testing.T) {
	expected := os.Getenv("MEMODOCK_TEST_LATEST")
	if expected == "" {
		t.Skip("未指定线上验收版本")
	}
	r, err := Check(t.Context(), "0.0.0")
	if err != nil || r.Version != expected {
		t.Fatalf("最新版核对失败，收到版本 %q，错误 %v", r.Version, err)
	}
	path, err := Download(t.Context(), r, t.TempDir())
	if err != nil {
		t.Fatal("未能下载并验证更新包", err)
	}
	payload, err := os.ReadFile(path)
	if err != nil || int64(len(payload)) != r.Size || fmt.Sprintf("%x", sha256.Sum256(payload)) != r.SHA256 {
		t.Fatal("已保存的文件与发布信息不符")
	}
	if same, err := Check(t.Context(), expected); err != nil || same != (Release{}) {
		t.Fatal("同版本检查失败", err)
	}
	t.Logf("Latest %s, bytes %d, SHA256 %s", r.Version, r.Size, r.SHA256)
}

func TestFeedProxyExceptions(t *testing.T) {
	for _, tc := range []struct {
		host, rule string
		skip       bool
	}{
		{"api.github.com", "localhost,127.0.0.1", false},
		{"api.github.com", "localhost;*.github.com", true},
		{"api.github.com", ".github.com", true},
		{"github.com", "GITHUB.COM:443", true},
		{"github.com", "github.com:8443", false},
		{"github.com", "hub.com", false},
		{"release-assets.githubusercontent.com", "*", true},
	} {
		if bypassProxy(tc.host, tc.rule) != tc.skip {
			t.Errorf("代理例外匹配错误 %s %q", tc.host, tc.rule)
		}
	}
}
