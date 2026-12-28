package devicelink

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const vaultMagic = "MDVAULT1"
const vaultMinSize = len(vaultMagic) + 12 + 16
const vaultMaxSize = 9 << 20
const DefaultVaultLimit int64 = 8 << 30

var VaultLimits = []int64{1 << 30, DefaultVaultLimit, 32 << 30, 128 << 30}

func (h *Hub) VaultUsage() (int64, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.vaultBytes, h.vaultLimit
}

// 启用时统计已有密文；停用和撤销成员都不移除历史备份。
func vaultUsage(root *os.Root) (int64, error) {
	dir, err := root.Open(".")
	if err != nil {
		return 0, err
	}
	defer dir.Close()
	var size int64
	for {
		entries, err := dir.ReadDir(256)
		if err == io.EOF {
			return size, nil
		}
		if err != nil {
			return 0, err
		}
		for _, entry := range entries {
			if owner, _ := vaultName(entry.Name()); owner == "" {
				continue
			}
			info, err := root.Lstat(entry.Name())
			if err != nil {
				return 0, err
			}
			if info.Mode().IsRegular() {
				size += info.Size()
			}
		}
	}
}

// 只在用户选定的专用目录内处理密文。停用或切换目录时，旧请求不能把文件提交到新目录。
func (h *Hub) SetVault(dir string) error {
	return h.ConfigureVault(dir, DefaultVaultLimit)
}

func (h *Hub) ConfigureVault(dir string, limit int64) error {
	if dir == "" {
		limit = 0
	} else if limit <= 0 {
		return errors.New("请选择备份托管上限")
	}
	// 扫描历史文件时允许成员心跳和撤销，单独调整额度时复用当前统计。
	h.mu.Lock()
	old := h.vault
	h.mu.Unlock()
	root := old
	var used int64
	if dir == "" {
		root = nil
	} else if old == nil || old.Name() != dir {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			return errors.New("备份位置必须是本机独立目录")
		}
		root, err = os.OpenRoot(dir)
		if err != nil {
			return err
		}
		opened, err := root.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			root.Close()
			return errors.New("备份目录已变化")
		}
		used, err = vaultUsage(root)
		if err != nil {
			root.Close()
			return err
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var err error
	if len(h.members) == 0 && dir != "" {
		err = errors.New("设备中心已停用")
	} else if h.vault != old {
		err = errors.New("备份目录已变化")
	} else if h.save != nil && limit != h.vaultLimit {
		err = h.save(slices.Clone(h.members), limit)
	}
	if err != nil {
		if root != nil && root != old {
			root.Close()
		}
		return err
	}
	h.vaultLimit = limit
	if root == old {
		return nil
	}
	if h.syncKey != nil {
		h.clearInviteLocked()
	}
	h.vault, h.vaultBytes = root, used
	if old != nil {
		return old.Close()
	}
	return nil
}

func vaultName(name string) (owner, digest string) {
	if id, ok := strings.CutSuffix(name, ".index"); ok && memberPattern.MatchString(id) {
		return id, ""
	}
	base, ok := strings.CutSuffix(name, ".mdv")
	id, hash, found := strings.Cut(base, "-")
	if !ok || !found || !memberPattern.MatchString(id) || len(hash) != 64 || strings.ToLower(hash) != hash {
		return "", ""
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return "", ""
	}
	return id, hash
}

func openCipher(root *os.Root, name string) (*os.File, int64, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() || info.Size() < int64(vaultMinSize) || info.Size() > vaultMaxSize {
		return nil, 0, os.ErrInvalid
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err == nil && os.SameFile(st, info) && st.Size() == info.Size() {
		var header [len(vaultMagic)]byte
		if _, err = io.ReadFull(f, header[:]); err == nil && string(header[:]) == vaultMagic {
			return f, st.Size(), nil
		}
	}
	f.Close()
	return nil, 0, os.ErrInvalid
}

func listVault(root *os.Root) ([]string, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names := []string{}
	for {
		entries, err := dir.ReadDir(256)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".index") {
				continue
			}
			if owner, _ := vaultName(name); owner == "" {
				continue
			}
			f, _, err := openCipher(root, name)
			if errors.Is(err, os.ErrInvalid) || errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if err = f.Close(); err != nil {
				return nil, err
			}
			names = append(names, name)
			if len(names) > 16384 {
				return nil, errors.New("备份索引数量超过上限")
			}
		}
	}
	slices.Sort(names)
	return names, nil
}

func (h *Hub) vaultAllowed(origin *os.Root, hash, id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.vault == origin && h.member(hash).ID == id
}

// 同一设备的索引按完整文件替换，历史密文按摘要只写一次；重试时也要核对磁盘中的内容。
func (h *Hub) putVault(r *http.Request, root, origin *os.Root, hash, id, name, digest string) int {
	n := r.ContentLength
	if n < int64(vaultMinSize) || n > vaultMaxSize {
		return http.StatusRequestEntityTooLarge
	}
	var header [len(vaultMagic)]byte
	if _, err := io.ReadFull(r.Body, header[:]); err != nil || string(header[:]) != vaultMagic {
		return http.StatusBadRequest
	}
	tmp := ".upload-" + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return http.StatusInsufficientStorage
	}
	defer root.Remove(tmp)
	check := sha256.New()
	out := io.MultiWriter(f, check)
	_, err = out.Write(header[:])
	if err == nil {
		_, err = io.CopyN(out, r.Body, n-int64(len(header)))
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return http.StatusInsufficientStorage
	}
	if digest != "" && hex.EncodeToString(check.Sum(nil)) != digest {
		return http.StatusBadRequest
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.vault != origin || h.member(hash).ID != id || r.Context().Err() != nil {
		return http.StatusForbidden
	}
	// 与文件提交共用一把锁。重复上传不重复扣减容量，替换索引只计算差额。
	delta := n
	if existing, e := root.Lstat(name); e == nil {
		if !existing.Mode().IsRegular() {
			return http.StatusConflict
		}
		delta -= existing.Size()
	} else if !errors.Is(e, os.ErrNotExist) {
		return http.StatusInsufficientStorage
	}
	if delta > 0 && delta > h.vaultLimit-h.vaultBytes {
		return http.StatusInsufficientStorage
	}
	if digest == "" {
		if err = root.Rename(tmp, name); err != nil {
			return http.StatusInsufficientStorage
		}
		h.vaultBytes += delta
		return http.StatusNoContent
	}
	err = root.Link(tmp, name)
	if err == nil {
		h.vaultBytes += n
		return http.StatusNoContent
	}
	if !errors.Is(err, os.ErrExist) {
		return http.StatusInsufficientStorage
	}
	existing, size, err := openCipher(root, name)
	if err != nil {
		return http.StatusConflict
	}
	defer existing.Close()
	check.Reset()
	check.Write(header[:])
	if _, err = io.CopyN(check, existing, size-int64(len(header))); err != nil || size != n || hex.EncodeToString(check.Sum(nil)) != digest {
		return http.StatusConflict
	}
	return http.StatusNoContent
}

func (h *Hub) serveVault(w http.ResponseWriter, r *http.Request, hash string) {
	h.mu.Lock()
	actor := h.member(hash)
	origin := h.vault
	// 成员可能先恢复备份直连，再发下一次心跳。中心此时不应按旧的离线请求上传到网盘。
	if actor.ID != "" && origin != nil && r.URL.Path == "/vaultList" {
		h.seen[actor.ID] = time.Now()
	}
	h.mu.Unlock()
	if actor.ID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if origin == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// 同一时刻启动的成员会集中提交清单。短暂排队，保持文件传输并发上限，并响应取消。
	select {
	case h.vaultSlots <- struct{}{}:
		defer func() { <-h.vaultSlots }()
	case <-r.Context().Done():
		return
	case <-time.After(5 * time.Second):
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if !h.vaultAllowed(origin, hash, actor.ID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	root, err := origin.OpenRoot(".")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	defer root.Close()
	if r.URL.Path == "/vaultList" {
		names, err := listVault(root)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if !h.vaultAllowed(origin, hash, actor.ID) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
		return
	}
	name := r.URL.Query().Get("name")
	owner, digest := vaultName(name)
	if owner == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if r.URL.Path == "/vaultPut" {
		if owner != actor.ID {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(h.putVault(r, root, origin, hash, owner, name, digest))
		return
	}
	f, size, err := openCipher(root, name)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer f.Close()
	if !h.vaultAllowed(origin, hash, actor.ID) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if _, err = io.WriteString(w, vaultMagic); err != nil {
		return
	}
	for left := size - int64(len(vaultMagic)); left > 0; {
		if !h.vaultAllowed(origin, hash, actor.ID) {
			return
		}
		n, e := io.CopyN(w, f, min(left, 64<<10))
		if e != nil {
			return
		}
		left -= n
	}
}
