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
)

const vaultMagic = "MDVAULT1"
const vaultMinSize = len(vaultMagic) + 12 + 16
const vaultMaxSize = 9 << 20

// 只在用户选定的专用目录内处理密文。停用或切换目录时，旧请求不能把文件提交到新目录。
func (h *Hub) SetVault(dir string) error {
	var root *os.Root
	if dir != "" {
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
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.members) == 0 && root != nil {
		root.Close()
		return errors.New("设备中心已停用")
	}
	old := h.vault
	h.vault = root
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
	if digest == "" {
		if err = root.Rename(tmp, name); err != nil {
			return http.StatusInsufficientStorage
		}
		return http.StatusNoContent
	}
	err = root.Link(tmp, name)
	if err == nil {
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
	h.mu.Unlock()
	if actor.ID == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if origin == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	select {
	case h.vaultSlots <- struct{}{}:
		defer func() { <-h.vaultSlots }()
	default:
		w.WriteHeader(http.StatusTooManyRequests)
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
