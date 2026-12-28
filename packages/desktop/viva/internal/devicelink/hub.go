package devicelink

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	hubLifetime   = 5 * time.Minute
	hubMaxPayload = 32 << 20
	hubMaxBytes   = 128 << 20
	hubMaxBatches = 128
)

type Member struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Hash string `json:"hash"`
}

type Peer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Online bool   `json:"online"`
}

type joinRequest struct {
	Name  string `json:"name"`
	Token string `json:"token"`
	Sync  bool   `json:"sync,omitempty"`
}

// 同步密钥仅随本次配对响应返回，不进入成员名单或注册表。
type joinResponse struct {
	Peer
	Key []byte `json:"key,omitempty"`
}

type Delivery struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	Name    string `json:"name"`
	Expires string `json:"expires"`
	Size    int    `json:"size"`
}

type Roster struct {
	Peers          []Peer     `json:"peers"`
	Inbox          []Delivery `json:"inbox"`
	StorageEnabled bool       `json:"storageEnabled"`
	Endpoints      []string   `json:"endpoints,omitempty"`
}

type hubBatch struct {
	delivery Delivery
	pending  map[string]bool
	payload  []byte
	expiry   time.Time
	timer    *time.Timer
	revoked  bool
}

// 注册表只持久化设备名、编号与凭据摘要。每批内容由收件人共享，最后一次确认即释放。
type Hub struct {
	cloudIdentity          *Config
	mu                     sync.Mutex
	members                []Member
	save                   func([]Member, int64) error
	seen                   map[string]time.Time
	invitation             string
	until                  time.Time
	syncKey                []byte
	inviteTimer            *time.Timer
	batches                map[string]*hubBatch
	used, uploading        int
	vault                  *os.Root
	vaultSlots             chan struct{}
	vaultBytes, vaultLimit int64
}

func NewHub(members []Member, save func([]Member, int64) error) *Hub {
	return &Hub{members: slices.Clone(members), save: save, seen: map[string]time.Time{}, batches: map[string]*hubBatch{}, vaultSlots: make(chan struct{}, 8)}
}

func ValidName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 48 &&
		strings.IndexFunc(name, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
		}) < 0
}

func hubHash(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func (h *Hub) Invite(secret string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.inviteLocked(secret, nil)
}

func (h *Hub) inviteLocked(secret string, key []byte) {
	h.clearInviteLocked()
	if secret == "" || len(h.members) == 0 {
		return
	}
	h.invitation = hubHash(secret)
	h.until = time.Now().Add(hubLifetime)
	if key == nil {
		return
	}
	h.syncKey = slices.Clone(key)
	h.inviteTimer = time.AfterFunc(hubLifetime, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if !time.Now().Before(h.until) {
			h.clearInviteLocked()
		}
	})
}

func (h *Hub) clearInviteLocked() {
	if h.inviteTimer != nil {
		h.inviteTimer.Stop()
		h.inviteTimer = nil
	}
	clear(h.syncKey)
	h.syncKey = nil
	h.invitation = ""
}

func (h *Hub) CurrentSyncInvite(code string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := strings.LastIndexByte(code, '/')
	return i >= 0 && h.syncKey != nil && time.Now().Before(h.until) && hubHash(code[i+1:]) == h.invitation
}

func (h *Hub) RevokeSyncInvite() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.syncKey != nil {
		h.clearInviteLocked()
	}
}

func (h *Hub) InvitationExpiry() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.invitation != "" && time.Now().Before(h.until) {
		return h.until
	}
	return time.Time{}
}

// 旧页面晚到的撤销只对应那份邀请，不能影响之后生成的新邀请。
func (h *Hub) RevokeInvite(invite string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if i := strings.LastIndexByte(invite, '/'); i >= 0 && hubHash(invite[i+1:]) == h.invitation && time.Now().Before(h.until) {
		h.clearInviteLocked()
		return true
	}
	return false
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clearInviteLocked()
	h.members = nil
	if h.vault != nil {
		h.vault.Close()
		h.vault = nil
	}
	for id := range h.batches {
		h.drop(id)
	}
}

func (h *Hub) drop(id string) {
	b := h.batches[id]
	if b != nil {
		b.timer.Stop()
		h.used -= len(b.payload)
		b.payload = nil
		delete(h.batches, id)
	}
}

func (h *Hub) acknowledge(b *hubBatch, id string) {
	delete(b.pending, id)
	if len(b.pending) == 0 {
		h.used -= len(b.payload)
		b.payload = nil
	}
}

func (h *Hub) replace(next []Member) error {
	if h.save != nil {
		if err := h.save(slices.Clone(next), h.vaultLimit); err != nil {
			return err
		}
	}
	h.members = next
	return nil
}

func (h *Hub) Revoke(id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := slices.IndexFunc(h.members, func(m Member) bool { return m.ID == id })
	if i <= 0 {
		return errors.New("请选择一台已注册的其他设备")
	}
	if err := h.replace(slices.Delete(slices.Clone(h.members), i, i+1)); err != nil {
		return err
	}
	delete(h.seen, id)
	for key, b := range h.batches {
		if b.delivery.From == id {
			h.drop(key)
		} else if b.pending[id] {
			b.revoked = true
			h.acknowledge(b, id)
		}
	}
	return nil
}

func (h *Hub) member(hash string) Member {
	for _, m := range h.members {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(m.Hash)) == 1 {
			return m
		}
	}
	return Member{}
}

func (h *Hub) join(hash string, input joinRequest) (joinResponse, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	// 口令与授权范围同时校验，改写邀请前缀不能升级或降级为另一种配对。
	if len(h.members) == 0 || input.Sync != (h.syncKey != nil) || input.Sync && h.vault == nil ||
		subtle.ConstantTimeCompare([]byte(hash), []byte(h.invitation)) != 1 || !time.Now().Before(h.until) {
		return joinResponse{}, http.StatusUnauthorized
	}
	name, token := input.Name, input.Token
	if !ValidName(name) || len(token) < 22 || len(token) > 128 || strings.IndexFunc(token, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return joinResponse{}, http.StatusBadRequest
	}
	next := Member{ID: rand.Text(), Name: name, Hash: hubHash(token)}
	if len(h.members) >= 64 || next.Hash == hash || h.member(next.Hash).ID != "" || slices.ContainsFunc(h.members, func(m Member) bool { return strings.EqualFold(m.Name, name) }) {
		return joinResponse{}, http.StatusConflict
	}
	if err := h.replace(append(slices.Clone(h.members), next)); err != nil {
		return joinResponse{}, http.StatusInternalServerError
	}
	result := joinResponse{Peer: Peer{ID: next.ID, Name: name, Online: true}, Key: slices.Clone(h.syncKey)}
	h.clearInviteLocked()
	h.seen[next.ID] = time.Now()
	return result, http.StatusOK
}

func (h *Hub) recipients(ids []string, from string) map[string]bool {
	if len(ids) == 0 || len(ids) >= len(h.members) {
		return nil
	}
	to := map[string]bool{}
	for _, id := range ids {
		if id == from || to[id] || !slices.ContainsFunc(h.members, func(m Member) bool { return m.ID == id }) {
			return nil
		}
		to[id] = true
	}
	return to
}

// 先预留容量再读正文。上传中不占用注册表锁，提交前重查收发双方的注册状态。
func (h *Hub) send(r *http.Request, hash string) (Delivery, int) {
	ids := r.URL.Query()["to"]
	n := r.ContentLength
	if n <= 0 || n > hubMaxPayload {
		return Delivery{}, http.StatusRequestEntityTooLarge
	}
	h.mu.Lock()
	from := h.member(hash)
	if from.ID == "" {
		h.mu.Unlock()
		return Delivery{}, http.StatusUnauthorized
	}
	if h.recipients(ids, from.ID) == nil {
		h.mu.Unlock()
		return Delivery{}, http.StatusBadRequest
	}
	if h.used+int(n) > hubMaxBytes || len(h.batches)+h.uploading >= hubMaxBatches {
		h.mu.Unlock()
		return Delivery{}, http.StatusTooManyRequests
	}
	h.used += int(n)
	h.uploading++
	h.mu.Unlock()

	raw := make([]byte, n)
	_, err := io.ReadFull(r.Body, raw)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.uploading--
	h.used -= len(raw)
	if err != nil || r.Context().Err() != nil {
		return Delivery{}, http.StatusBadRequest
	}
	to := h.recipients(ids, from.ID)
	if h.member(hash).ID != from.ID || to == nil {
		return Delivery{}, http.StatusForbidden
	}
	until := time.Now().Add(hubLifetime)
	d := Delivery{ID: rand.Text(), From: from.ID, Name: from.Name, Size: len(raw), Expires: until.UTC().Format(time.RFC3339Nano)}
	b := &hubBatch{delivery: d, pending: to, payload: raw, expiry: until}
	b.timer = time.AfterFunc(time.Until(until), func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.drop(d.ID)
	})
	h.batches[d.ID] = b
	h.used += len(raw)
	return d, http.StatusOK
}

func (h *Hub) roster(id string, now time.Time) Roster {
	h.seen[id] = now
	result := Roster{Peers: []Peer{}, Inbox: []Delivery{}, StorageEnabled: h.vault != nil}
	for i, m := range h.members {
		result.Peers = append(result.Peers, Peer{ID: m.ID, Name: m.Name, Online: i == 0 || now.Sub(h.seen[m.ID]) < 45*time.Second})
	}
	for _, b := range h.batches {
		if b.pending[id] && now.Before(b.expiry) {
			result.Inbox = append(result.Inbox, b.delivery)
		}
	}
	slices.SortFunc(result.Inbox, func(a, b Delivery) int { return strings.Compare(a.Expires, b.Expires) })
	return result
}

// 慢连接不能阻塞撤销。写下一块之前重新核对收件资格，失去授权后停止继续写出。
func (h *Hub) download(w http.ResponseWriter, recipient, id string) {
	var buf [32 << 10]byte
	for offset := 0; ; {
		h.mu.Lock()
		b := h.batches[id]
		if b == nil || !b.pending[recipient] || !time.Now().Before(b.expiry) {
			h.mu.Unlock()
			if offset == 0 {
				w.WriteHeader(http.StatusNotFound)
			}
			return
		}
		size := len(b.payload)
		n := copy(buf[:], b.payload[offset:])
		h.mu.Unlock()
		if offset == 0 {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(size))
		}
		if _, err := w.Write(buf[:n]); err != nil {
			return
		}
		offset += n
		if offset == size {
			return
		}
	}
}

func (h *Hub) control(hash, path, id string) (any, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	actor := h.member(hash)
	if actor.ID == "" {
		return nil, http.StatusUnauthorized
	}
	now := time.Now()
	if path == "/list" {
		return h.roster(actor.ID, now), http.StatusOK
	}
	b := h.batches[id]
	if b == nil || !now.Before(b.expiry) {
		return nil, http.StatusNotFound
	}
	if path == "/ack" && b.pending[actor.ID] {
		h.acknowledge(b, actor.ID)
		return nil, http.StatusNoContent
	}
	if actor.ID == b.delivery.From {
		switch path {
		case "/cancel":
			h.drop(id)
			return nil, http.StatusNoContent
		case "/status":
			if len(b.pending) != 0 {
				return b.delivery, http.StatusOK
			}
			if !b.revoked {
				return nil, http.StatusNoContent
			}
		}
	}
	return nil, http.StatusNotFound
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || secret == "" || len(r.Header.Values("Authorization")) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	hash := hubHash(secret)
	var result any
	var status int
	switch r.URL.Path {
	case "/vaultList", "/vaultGet", "/vaultPut":
		h.serveVault(w, r, hash)
		return
	case "/join":
		var input joinRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		joined, code := h.join(hash, input)
		defer clear(joined.Key)
		result, status = joined, code
	case "/send":
		result, status = h.send(r, hash)
	case "/get", "/leave":
		h.mu.Lock()
		actor := h.member(hash)
		h.mu.Unlock()
		if actor.ID == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/leave" {
			if err := h.Revoke(actor.ID); err != nil {
				w.WriteHeader(http.StatusForbidden)
			} else {
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		h.download(w, actor.ID, r.URL.Query().Get("id"))
		return
	default:
		result, status = h.control(hash, r.URL.Path, r.URL.Query().Get("id"))
		// 身份校验成功后再取网卡快照，避免持有成员锁时等待监听器切换。
		if roster, ok := result.(Roster); ok && h.cloudIdentity != nil && (h.cloudIdentity.Auto || h.cloudIdentity.Listen == h.cloudIdentity.Endpoint) {
			if endpoints := h.cloudIdentity.Routes(); validRoutes(endpoints) {
				roster.Endpoints = endpoints
				result = roster
			}
		}
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}
