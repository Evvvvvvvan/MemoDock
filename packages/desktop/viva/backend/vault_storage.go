package backend

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"
)

const vaultObjectLimit = 9 << 20
const vaultChunk = 8 << 20

var errVaultUnchanged = errors.New("backup not modified")

var vaultIndexName = regexp.MustCompile(`^[A-Z2-7]{26}\.index$`)
var vaultNeedName = regexp.MustCompile(`^mdsync-[0-9a-f]{64}\.need$`)
var errVaultLocation = errors.New("请选择独立同步文件夹、现有HTTPS WebDAV目录或HTTPS索引链接")
var errVaultNetwork = errors.New("无法访问备份位置，请检查地址、权限、容量和网络")
var errVaultData = errors.New("备份不完整或恢复码不匹配，请检查同步进度和恢复码")

type vaultConfig struct {
	Kind, Path, User, Password, ID string
	CloudKind                      string `json:",omitempty"`
	Key                            []byte
	PullOnly, PushOnly             bool
}

type vaultStore struct {
	vaultConfig
	group         *devicelink.Config
	members       []string
	hostIndex     bool
	waitHostIndex bool
	client        *http.Client
	incremental   bool
	skipPush      bool
	etag          string
	bundle        map[string]*zip.File
	linkIndex     []byte
	progress      func(stage string, done, total int)
}

func (v *vaultStore) report(stage string, done, total int) {
	if v.progress != nil {
		v.progress(stage, done, total)
	}
}

func (cfg vaultConfig) storage(dir string, group *devicelink.Config) (*vaultStore, error) {
	if len(cfg.Key) != 32 || !vaultIndexName.MatchString(cfg.ID+".index") || cfg.PullOnly && cfg.PushOnly {
		return nil, errVaultData
	}
	switch cfg.Kind {
	case "group":
		if group == nil || cfg.ID != group.ID {
			return nil, errGroup
		}
	case "folder":
		base, err := filepath.EvalSymlinks(dir)
		dest, e := filepath.EvalSymlinks(cfg.Path)
		info, statErr := os.Stat(dest)
		if err != nil || e != nil || statErr != nil || !info.IsDir() || !filepath.IsAbs(dest) {
			return nil, errVaultLocation
		}
		for _, pair := range [][2]string{{base, dest}, {dest, base}} {
			if rel, e := filepath.Rel(pair[0], pair[1]); e == nil && filepath.IsLocal(rel) {
				return nil, errVaultLocation
			}
		}
		cfg.Path = dest
	case "webdav", "url":
		u, err := url.Parse(cfg.Path)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			cfg.Kind == "url" && !cfg.PullOnly {
			return nil, errVaultLocation
		}
		if cfg.Kind == "webdav" {
			cfg.Path = strings.TrimRight(cfg.Path, "/") + "/"
		}
	default:
		return nil, errVaultLocation
	}
	return &vaultStore{vaultConfig: cfg, group: group, client: &http.Client{Timeout: 90 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// 凭据只随请求送往用户指定的目录，不跟随重定向，也不回显服务端错误正文。
func (v *vaultStore) remote(ctx context.Context, method, name string, raw []byte) ([]byte, error) {
	pair := v.Kind == "webdav" && isPairObject(name)
	if method == "DELETE" && !pair {
		return nil, errVaultLocation
	}
	target := v.Path
	if name != "" {
		base, _ := url.Parse(v.Path)
		target = base.ResolveReference(&url.URL{Path: name}).String()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(raw))
	if err != nil {
		return nil, errVaultLocation
	}
	if v.Kind == "webdav" && v.User != "" {
		req.SetBasicAuth(v.User, v.Password)
	}
	switch method {
	case "PROPFIND":
		req.Header.Set("Depth", "1")
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	case "PUT":
		req.Header.Set("Content-Type", "application/octet-stream")
		if pair {
			req.Header.Set("If-None-Match", "*")
		}
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, errVaultNetwork
	}
	defer resp.Body.Close()
	switch method {
	case "DELETE":
		if resp.StatusCode == 200 || resp.StatusCode == 204 || resp.StatusCode == 404 {
			return nil, nil
		}
		return nil, errVaultNetwork
	case "PUT":
		if resp.StatusCode == 200 || resp.StatusCode == 201 || resp.StatusCode == 204 {
			return nil, nil
		}
		return nil, errVaultNetwork
	case "PROPFIND":
		if resp.StatusCode != 207 {
			return nil, errVaultNetwork
		}
	default:
		// 没有配对申请或备用同步请求时，网盘为空是正常状态。归档和成员清单缺失仍须报错。
		if method == "GET" && resp.StatusCode == 404 && v.Kind == "webdav" && (pair || vaultNeedName.MatchString(name)) {
			return nil, nil
		}
		if resp.StatusCode != 200 {
			return nil, errVaultNetwork
		}
		if pair {
			return readPairFile(resp.Body)
		}
	}
	return readVaultObject(resp.Body)
}

func readVaultObject(r io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(r, vaultObjectLimit+1))
	if err != nil || len(raw) > vaultObjectLimit {
		return nil, errVaultData
	}
	return raw, nil
}

func (v *vaultStore) cloudNames(ctx context.Context, match func(string) bool) ([]string, error) {
	var names []string
	switch v.Kind {
	case "folder":
		files, err := os.ReadDir(v.Path)
		if err != nil {
			return nil, errVaultNetwork
		}
		for _, item := range files {
			if match(item.Name()) {
				names = append(names, item.Name())
			}
		}
	case "webdav":
		raw, err := v.remote(ctx, "PROPFIND", "", []byte(`<propfind xmlns="DAV:"><prop><resourcetype/></prop></propfind>`))
		if err != nil {
			return nil, err
		}
		var result struct {
			Hrefs []string `xml:"response>href"`
		}
		if xml.Unmarshal(raw, &result) != nil {
			return nil, errVaultNetwork
		}
		for _, href := range result.Hrefs {
			u, err := url.Parse(href)
			if err == nil && match(path.Base(u.Path)) {
				names = append(names, path.Base(u.Path))
			}
		}
	}
	return names, nil
}

func (v *vaultStore) list(ctx context.Context) ([]string, error) {
	var names []string
	switch v.Kind {
	case "url":
		if v.bundle == nil {
			return []string{""}, nil
		}
		for name := range v.bundle {
			if vaultIndexName.MatchString(name) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			return nil, errVaultData
		}
	case "group":
		if err := v.group.Vault(ctx, "vaultList", "", nil, &names); err != nil {
			return nil, err
		}
	case "folder", "webdav":
		var err error
		names, err = v.cloudNames(ctx, vaultIndexName.MatchString)
		if err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if !vaultIndexName.MatchString(name) {
			return nil, errVaultData
		}
	}
	// 备用位置可能留有已撤销设备的旧清单。只合入本轮中心确认仍在组内的设备。
	if v.members != nil {
		names = slices.DeleteFunc(names, func(name string) bool {
			return !slices.Contains(v.members, strings.TrimSuffix(name, ".index"))
		})
		v.hostIndex = len(v.members) > 0 && slices.Contains(names, v.members[0]+".index")
		if v.waitHostIndex && !v.hostIndex {
			return nil, errStandbyWaiting
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func (v *vaultStore) get(ctx context.Context, name string) ([]byte, error) {
	if name == "" && v.linkIndex != nil {
		return v.linkIndex, nil
	}
	if v.bundle != nil {
		part := v.bundle[name]
		if part == nil {
			return nil, errVaultData
		}
		f, err := part.Open()
		if err != nil {
			return nil, errVaultData
		}
		defer f.Close()
		return readVaultObject(f)
	}
	switch v.Kind {
	case "group":
		var raw []byte
		err := v.group.Vault(ctx, "vaultGet", name, nil, &raw)
		return raw, err
	case "folder":
		f, err := os.OpenInRoot(v.Path, name)
		if os.IsNotExist(err) && vaultNeedName.MatchString(name) {
			return nil, nil
		}
		if err != nil {
			return nil, errVaultNetwork
		}
		defer f.Close()
		if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
			return nil, errVaultLocation
		}
		return readVaultObject(f)
	default:
		return v.remote(ctx, "GET", name, nil)
	}
}

func (v *vaultStore) put(ctx context.Context, name string, data []byte) error {
	if len(data) > vaultObjectLimit {
		return errVaultData
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch v.Kind {
	case "group":
		return v.group.Vault(ctx, "vaultPut", name, data, nil)
	case "folder":
		return writeAtomic(filepath.Join(v.Path, name), data)
	case "webdav":
		_, err := v.remote(ctx, "PUT", name, data)
		return err
	}
	return errVaultLocation
}

// 一个地址可以直接返回用户打包的多设备密文，也可以返回单个设备的索引。文件名只用于内存查找。
func (v *vaultStore) openLink(ctx context.Context) (func(), error) {
	req, err := http.NewRequestWithContext(ctx, "GET", v.Path, nil)
	if err != nil {
		return nil, errVaultLocation
	}
	if v.incremental && v.etag != "" {
		req.Header.Set("If-None-Match", v.etag)
	}
	resp, err := v.client.Do(req)
	if err != nil {
		return nil, errVaultNetwork
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && req.Header.Get("If-None-Match") != "" {
		return nil, errVaultUnchanged
	}
	v.etag = resp.Header.Get("ETag")
	if resp.StatusCode != 200 {
		return nil, errVaultNetwork
	}
	var header [8]byte
	if _, err = io.ReadFull(resp.Body, header[:]); err != nil {
		return nil, errVaultData
	}
	r := io.MultiReader(bytes.NewReader(header[:]), resp.Body)
	if string(header[:]) == vaultHeader {
		v.linkIndex, err = readVaultObject(r)
		return func() { v.linkIndex = nil }, err
	}
	const maxBundle = 8 << 30
	if string(header[:4]) != "PK\x03\x04" || resp.ContentLength > maxBundle {
		return nil, errVaultData
	}
	f, err := os.CreateTemp("", "memodock-vault-*.zip")
	if err != nil {
		return nil, err
	}
	closeFile := func() {
		v.bundle = nil
		f.Close()
		os.Remove(f.Name())
	}
	size, err := io.Copy(f, io.LimitReader(r, maxBundle+1))
	if err != nil || size > maxBundle {
		closeFile()
		return nil, errVaultNetwork
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		closeFile()
		return nil, errVaultData
	}
	v.bundle = map[string]*zip.File{}
	for _, item := range z.File {
		name := path.Base(item.Name)
		if strings.HasPrefix(item.Name, "__MACOSX/") || (!vaultIndexName.MatchString(name) && !strings.HasSuffix(name, ".mdv")) {
			continue
		}
		if v.bundle[name] != nil || item.UncompressedSize64 > vaultObjectLimit {
			closeFile()
			return nil, errVaultData
		}
		v.bundle[name] = item
	}
	return closeFile, nil
}
