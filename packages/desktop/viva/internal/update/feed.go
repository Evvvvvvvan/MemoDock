package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	repository = "Evvvvvvvan/MemoDock"
	releaseAPI = "https://api.github.com/repos/" + repository + "/releases/"
	assetBase  = "https://github.com/" + repository + "/releases/download/"
)

var (
	ErrAuth    = errors.New("GitHub访问受限，请稍后重试或从发布页下载")
	ErrOffline = errors.New("无法连接GitHub，请稍后重试")
	ErrInvalid = errors.New("更新包或版本信息校验失败")
)

type Release struct {
	Version, URL, Name, SHA256 string
	Size                       int64
	// 发布说明仅用于桌面预览，不占用传给安装助手的任务空间。
	Notes string `json:"-"`
}

func versionParts(raw string) ([3]int, bool) {
	var parts [3]int
	fields := strings.Split(raw, ".")
	if len(fields) != len(parts) {
		return parts, false
	}
	for i, field := range fields {
		n, err := strconv.ParseUint(field, 10, 16)
		if err != nil || strconv.FormatUint(n, 10) != field {
			return parts, false
		}
		parts[i] = int(n)
	}
	return parts, true
}

// 只比较三段正式版本。历史预览版即使主版本较大也不参与更新。
func Newer(next, current string) bool {
	a, ok := versionParts(next)
	b, valid := versionParts(current)
	return ok && valid && slices.Compare(a[:], b[:]) > 0
}

func assetNameFor(goos, goarch, version string) string {
	switch goos + "/" + goarch {
	case "darwin/arm64":
		return "MemoDock-" + version + "-macos-arm64.zip"
	case "darwin/amd64":
		return "MemoDock-" + version + "-macos-x64.zip"
	case "windows/amd64":
		return "MemoDock-" + version + "-windows-x64.exe"
	}
	return ""
}

func assetName(version string) string {
	return assetNameFor(runtime.GOOS, runtime.GOARCH, version)
}

func (r Release) valid() bool {
	h, err := hex.DecodeString(r.SHA256)
	return err == nil && len(h) == sha256.Size && hex.EncodeToString(h) == r.SHA256 &&
		Newer(r.Version, "0.0.0") && r.Name != "" && r.Name == assetName(r.Version) &&
		r.URL == assetBase+"v"+r.Version+"/"+r.Name && r.Size > 0 && r.Size <= 128<<20
}

// 仅更新器读取系统代理。桌面从访达或开始菜单打开时通常没有终端的环境变量。
// 代理选择只需要主机名，不能把重定向后的临时下载参数交给系统解析。
func updateTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = func(req *http.Request) (*url.URL, error) {
		if os.Getenv("HTTPS_PROXY") != "" || os.Getenv("https_proxy") != "" {
			return http.ProxyFromEnvironment(req)
		}
		host := req.URL.Hostname()
		if bypassProxy(host, os.Getenv("NO_PROXY")) || bypassProxy(host, os.Getenv("no_proxy")) {
			return nil, nil
		}
		return systemProxy(host), nil
	}
	return t
}

func bypassProxy(host, exceptions string) bool {
	for _, rule := range strings.FieldsFunc(strings.ToLower(exceptions), func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		rule = strings.TrimSuffix(rule, ":443")
		if rule == "*" || rule == host || strings.HasSuffix(host, "."+rule) {
			return true
		}
		if ok, _ := path.Match(rule, host); ok || strings.HasPrefix(rule, ".") && strings.HasSuffix(host, rule) {
			return true
		}
	}
	return false
}

var feedHTTP = &http.Client{Transport: updateTransport(), CheckRedirect: func(req *http.Request, via []*http.Request) error {
	// 只允许本项目版本化下载地址跳转到GitHub官方文件服务。
	req.Header = make(http.Header)
	if len(via) > 3 || !strings.HasPrefix(via[0].URL.String(), assetBase) ||
		req.URL.Scheme != "https" || req.URL.User != nil {
		return ErrInvalid
	}
	switch req.URL.Host {
	case "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return nil
	}
	return ErrInvalid
}}

func fetchRelease(ctx context.Context, url, accept string) (*http.Response, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, ErrInvalid
	}
	req.Header.Set("Accept", accept)
	resp, err := feedHTTP.Do(req)
	if err != nil {
		// 网络错误可能带有临时下载地址，不能直接展示或写入日志。
		if errors.Is(err, ErrInvalid) {
			return nil, ErrInvalid
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, context.Canceled
		}
		return nil, errors.Join(ErrOffline, ctx.Err())
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests:
			return nil, ErrAuth
		}
		return nil, ErrOffline
	}
	return resp, nil
}

func Check(ctx context.Context, current string) (Release, error) {
	if _, ok := versionParts(current); !ok || assetName(current) == "" {
		return Release{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := fetchRelease(ctx, releaseAPI+"latest", "application/vnd.github+json")
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	var latest struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
		Assets            []struct {
			Size                int64
			Name, Digest, State string
		}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil {
		return Release{}, errors.Join(ErrOffline, ctx.Err())
	}
	if len(data) > 1<<20 || json.Unmarshal(data, &latest) != nil || latest.Draft || latest.Prerelease ||
		!strings.HasPrefix(latest.Tag, "v") || !Newer(latest.Tag[1:], "0.0.0") {
		return Release{}, ErrInvalid
	}
	version := latest.Tag[1:]
	if !Newer(version, current) {
		return Release{}, nil
	}
	var result Release
	for _, asset := range latest.Assets {
		if asset.Name != assetName(version) {
			continue
		}
		if result.Version != "" || asset.State != "uploaded" || !strings.HasPrefix(asset.Digest, "sha256:") {
			return Release{}, ErrInvalid
		}
		result = Release{
			Version: version, URL: assetBase + latest.Tag + "/" + asset.Name,
			Name: asset.Name, Size: asset.Size, SHA256: strings.TrimPrefix(asset.Digest, "sha256:"),
		}
	}
	if !result.valid() {
		return Release{}, ErrInvalid
	}
	if len(latest.Body) <= 40_000 {
		result.Notes = latest.Body
	}
	return result, nil
}

func Download(ctx context.Context, r Release, dir string) (string, error) {
	if !r.valid() || dir == "" {
		return "", ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	resp, err := fetchRelease(ctx, r.URL, "application/octet-stream")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.ContentLength >= 0 && resp.ContentLength != r.Size {
		return "", ErrInvalid
	}
	path, err := filepath.Abs(filepath.Join(dir, r.Name))
	if err != nil {
		return "", err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(file, h), io.LimitReader(resp.Body, r.Size+1))
	closeErr := file.Close()
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		err = context.Canceled
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		err = errors.Join(ErrOffline, ctx.Err())
	case copyErr != nil:
		if pathErr, ok := errors.AsType[*os.PathError](copyErr); ok {
			err = pathErr
		} else {
			err = ErrOffline
		}
	case closeErr != nil:
		err = closeErr
	case n != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256:
		err = ErrInvalid
	default:
		return path, nil
	}
	return "", errors.Join(err, os.Remove(path))
}
