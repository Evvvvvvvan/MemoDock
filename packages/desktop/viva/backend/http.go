package backend

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	validHost  = regexp.MustCompile(`(?i)^(127\.0\.0\.1|localhost|\[::1\])(:[0-9]{1,5})?$`)
	browserUA  = regexp.MustCompile(`(?i)(Mozilla|Chrome|Firefox|Safari|Electron)/`)
	pairDigits = regexp.MustCompile(`^[0-9]{6}$`)
)

func originOK(origin string) bool {
	if origin == "" || strings.HasPrefix(origin, "file://") {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return false
	}
	switch u.Scheme {
	case "chrome-extension", "edge-extension", "moz-extension":
		return true
	case "http", "https":
		return validHost.MatchString(u.Host)
	}
	return false
}
func browser(h http.Header) bool {
	for _, k := range []string{"Origin", "Referer", "Sec-Fetch-Site", "Sec-Fetch-Dest", "Sec-Fetch-User", "Sec-Ch-Ua"} {
		if h.Values(k) != nil {
			return true
		}
	}
	return (h.Values("Sec-Fetch-Mode") != nil && h.Get("Sec-Fetch-Mode") != "cors") || browserUA.MatchString(h.Get("User-Agent"))
}
func (s *service) authorized(r *http.Request) bool {
	token := strings.TrimSpace(r.Header.Get("X-MemoDock-Token"))
	if auth := r.Header.Get("Authorization"); token == "" && strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		token = strings.TrimSpace(auth[7:])
	}
	if token == "" && r.URL.Path == "/api/events" {
		token = strings.TrimSpace(r.URL.Query().Get("token"))
	}
	return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1
}
func sendJSON(w http.ResponseWriter, status int, v any) bool {
	b, e := json.Marshal(v)
	if e != nil {
		http.Error(w, "响应编码失败", 500)
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	n, e := w.Write(b)
	return e == nil && n == len(b) && http.NewResponseController(w).Flush() == nil
}

type inputError struct {
	status  int
	message string
}

func (e inputError) Error() string { return e.message }
func bad(msg string) error         { return inputError{400, msg} }
func (s *service) auth(route string, required, authorized bool, body M) (M, error) {
	s.pairMu.Lock()
	defer s.pairMu.Unlock()
	active := s.code != "" && time.Now().Before(s.expires)
	switch route {
	case "GET /api/health":
		v := M{"ok": true, "app": "MemoDock", "version": version, "port": s.port, "pairingRequired": required}
		if !required || authorized {
			v["dataDir"] = s.Dir
		}
		return v, nil
	case "GET /api/auth/status":
		v := M{"pairingRequired": required, "authenticated": authorized, "hasActivePairingCode": active, "pairingCodeExpiresAt": nil}
		if active {
			v["pairingCodeExpiresAt"] = iso(s.expires)
		}
		return v, nil
	case "POST /api/auth/pairing-code":
		if !authorized {
			return nil, inputError{401, "Unauthorized: valid X-MemoDock-Token required"}
		}
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return nil, err
		}
		s.code = strconv.Itoa(100000 + int(n.Int64()))
		s.expires = time.Now().Add(120 * time.Second)
		s.failures = 0
		return M{"code": s.code, "expiresAt": iso(s.expires), "ttlSec": 120}, nil
	case "POST /api/auth/pair":
		code := strings.TrimSpace(fmt.Sprint(body["code"]))
		if active && pairDigits.MatchString(code) {
			if subtle.ConstantTimeCompare([]byte(code), []byte(s.code)) == 1 {
				s.code = ""
				return M{"ok": true, "token": s.token}, nil
			}
			s.failures++
			if s.failures >= 5 {
				s.code = ""
			}
		}
		return nil, inputError{401, "配对码无效或已过期"}
	}
	return nil, inputError{404, "Not found"}
}
func (s *service) broadcast(ev M) {
	s.eventsMu.Lock()
	defer s.eventsMu.Unlock()
	if len(s.clients) == 0 {
		return
	}
	ev["timestamp"] = now()
	msg := "event: update\ndata: " + jsonText(ev) + "\n\n"
	for client := range s.clients {
		select {
		case client <- msg:
		default:
			close(client)
			delete(s.clients, client)
		}
	}
}
func (s *service) events(ctx context.Context, w http.ResponseWriter) {
	ch := make(chan string, 32)
	s.eventsMu.Lock()
	s.clients[ch] = true
	s.eventsMu.Unlock()
	defer func() { s.eventsMu.Lock(); delete(s.clients, ch); s.eventsMu.Unlock() }()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	msg := "retry: 3000\n\nevent: connected\ndata: " + jsonText(M{"ok": true, "timestamp": now()}) + "\n\n"
	ctrl := http.NewResponseController(w)
	for {
		ctrl.SetWriteDeadline(time.Now().Add(35 * time.Second))
		if _, err := io.WriteString(w, msg); err != nil || ctrl.Flush() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			msg = ": ping\n\n"
		case m, ok := <-ch:
			if !ok {
				return
			}
			msg = m
		}
	}
}
func validateConfig(body M, patch bool) error {
	return validateConfigForStore(body, patch, "")
}

func sourceDirValues(v any) ([]string, bool) {
	switch x := v.(type) {
	case []string:
		return x, true
	case []any:
		out := make([]string, len(x))
		for i, item := range x {
			value, ok := item.(string)
			if !ok {
				return nil, false
			}
			out[i] = value
		}
		return out, true
	default:
		return nil, false
	}
}

func validateConfigForStore(body M, patch bool, dataDir string) error {
	for k, v := range body {
		switch k {
		case "port", "syncIntervalSec":
			lo, hi := 1024, 65535
			if k == "syncIntervalSec" {
				lo, hi = 15, 86400
			}
			n, ok := v.(float64)
			if !ok || n != float64(integer(n)) || integer(n) < lo || integer(n) > hi {
				return bad(fmt.Sprintf("%s必须为%d~%d之间的整数", k, lo, hi))
			}
		case "autoSyncAgents", "requirePairingToken":
			if _, ok := v.(bool); !ok {
				return bad(k + "必须为布尔值")
			}
		case "theme":
			if v != "light" && v != "dark" && v != "system" {
				return bad("theme仅支持 system | light | dark")
			}
		case "enabledAgents":
			if obj(v) == nil {
				return bad("enabledAgents必须为对象")
			}
			for a, x := range obj(v) {
				if patch && !IsLocalAgent(a) {
					return bad("非法的本地Agent配置键：" + a)
				}
				if _, ok := x.(bool); !ok {
					return bad("enabledAgents." + a + "必须为布尔值")
				}
			}
		case "extraSourceDirs":
			if obj(v) == nil {
				return bad("extraSourceDirs必须为对象")
			}
			for agent, raw := range obj(v) {
				if patch && !supportsExtraSourceDirs(agent) {
					return bad("非法的额外来源Agent配置键：" + agent)
				}
				dirs, ok := sourceDirValues(raw)
				if !ok || len(dirs) > 20 {
					return bad("extraSourceDirs." + agent + "必须为不超过20项的数组")
				}
				home, err := os.UserHomeDir()
				if err != nil {
					return bad("无法确定用户目录")
				}
				for _, dir := range dirs {
					if dir == "" || strings.IndexByte(dir, 0) >= 0 || !filepath.IsAbs(dir) {
						return bad("extraSourceDirs." + agent + "包含无效绝对路径")
					}
					clean := filepath.Clean(dir)
					if filepath.Dir(clean) == clean || clean == filepath.Clean(home) {
						return bad("extraSourceDirs." + agent + "不得指向根目录或用户目录")
					}
					if dataDir != "" {
						base := filepath.Clean(dataDir)
						relToData, relErr := filepath.Rel(base, clean)
						relFromData, parentErr := filepath.Rel(clean, base)
						if (relErr == nil && (relToData == "." || filepath.IsLocal(relToData) && !strings.HasPrefix(relToData, ".."+string(filepath.Separator)))) || (parentErr == nil && filepath.IsLocal(relFromData) && !strings.HasPrefix(relFromData, ".."+string(filepath.Separator))) {
							return bad("extraSourceDirs不得与MemoDock数据目录互相包含")
						}
					}
					slash := filepath.ToSlash(clean)
					if strings.Contains(slash, "/Contents/Resources") || strings.Contains(slash, ".app/") || strings.HasSuffix(slash, ".app") {
						return bad("extraSourceDirs不得指向应用包")
					}
				}
			}
		default:
			if patch {
				return bad("不允许的配置字段：" + k)
			}
		}
	}
	return nil
}
func (s *service) configure(body M) (M, error) {
	if err := validateConfigForStore(body, true, s.Dir); err != nil {
		return nil, err
	}
	cfg, err := s.SaveConfig(body)
	if err == nil {
		select {
		case s.changed <- struct{}{}:
		default:
		}
		s.broadcast(M{"type": "config_changed"})
		if s.notify != nil {
			s.notify("configChanged", cfg)
		}
	}
	return cfg, err
}
func failHTTP(w http.ResponseWriter, err error) {
	var e inputError
	status := 500
	if errors.As(err, &e) {
		status = e.status
	}
	sendJSON(w, status, M{"error": err.Error()})
}
func (s *service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handlers.RLock()
	defer s.handlers.RUnlock()
	if s.ctx.Err() != nil {
		http.Error(w, "服务正在关闭", http.StatusServiceUnavailable)
		return
	}
	if !validHost.MatchString(r.Host) {
		failHTTP(w, inputError{403, "Forbidden host"})
		return
	}
	origin := r.Header.Get("Origin")
	if len(r.Header.Values("Origin")) > 1 || !originOK(origin) {
		failHTTP(w, inputError{403, "Forbidden origin"})
		return
	}
	h := w.Header()
	if origin != "" {
		h.Set("Access-Control-Allow-Origin", origin)
		h.Set("Vary", "Origin")
	}
	h.Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type, X-MemoDock-Filename, X-MemoDock-Format, X-MemoDock-Token, Authorization, Mcp-Session-Id, Accept")
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if s.projectHTTP(w, r) {
		return
	}
	route := r.Method + " " + r.URL.Path
	if route == "GET /handoff" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		fmt.Fprint(w, handoffPage)
		return
	}
	public := route == "GET /api/health" || route == "GET /api/auth/status" || route == "POST /api/auth/pair" || route == "POST /api/auth/pairing-code"
	required := route == "POST /api/handoff" || browser(r.Header) || truth(s.Config()["requirePairingToken"])
	authorized := s.authorized(r)
	if required && !authorized && !public {
		sendJSON(w, 401, M{"error": "Pairing token required", "pairingRequired": true})
		return
	}
	if route == "GET /api/events" {
		s.events(r.Context(), w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 200<<20)
	if r.URL.Path == "/mcp" || strings.HasPrefix(r.URL.Path, "/mcp/") {
		s.httpMCP(w, r, "")
		return
	}
	body := M{}
	var data []byte
	var err error
	if r.Method == "POST" || r.Method == "PATCH" {
		data, err = io.ReadAll(r.Body)
		if err != nil {
			failHTTP(w, inputError{413, "请求体过大或读取失败"})
			return
		}
		if route != "POST /api/import" && len(data) > 0 && (json.Unmarshal(data, &body) != nil || body == nil) {
			failHTTP(w, bad("请求需要JSON对象"))
			return
		}
	}
	if route == "POST /api/handoff" {
		s.webRequest(w, r, body)
		return
	}
	if route == "POST /api/recall" {
		result, commit, err := s.recall(r.Context(), body)
		if err != nil {
			failHTTP(w, err)
			return
		}
		ok := sendJSON(w, 200, result)
		commit(ok)
		return
	}
	var result any
	if public {
		result, err = s.auth(route, required, authorized, body)
	} else {
		result, err = s.api(w, r, route, body, data)
	}
	if err != nil {
		failHTTP(w, err)
	} else if result != nil {
		sendJSON(w, 200, result)
	}
}
func (s *service) recall(ctx context.Context, opts M) (M, func(bool), error) {
	caller := []rune(strings.TrimSpace(str(opts["callerId"])))
	if len(caller) == 0 {
		caller = []rune("desktop")
	}
	opts["callerId"] = string(caller[:min(64, len(caller))])
	var filters []string
	for _, p := range texts(opts["platforms"]) {
		if platforms[p] != nil {
			filters = append(filters, p)
		}
	}
	if len(filters) > 0 {
		opts["platforms"] = filters
	} else {
		delete(opts, "platforms")
	}
	if _, ok := opts["includeThinking"].(bool); !ok {
		opts["includeThinking"] = true
	}
	res, done, err := s.memory.Recall(ctx, opts)
	if err != nil {
		return nil, nil, err
	}
	return res, func(ok bool) {
		if done != nil {
			done(ok)
			if ok {
				s.broadcast(M{"type": "recall_recorded", "callerId": opts["callerId"]})
			}
		}
	}, nil
}
func (s *service) file(w http.ResponseWriter, r *http.Request, id string) error {
	a, err := s.Attachment(id)
	if err != nil {
		return err
	}
	path := str(a["localPath"])
	if path == "" {
		return inputError{404, "Attachment file not found"}
	}
	rel, err := filepath.Rel(filepath.Join(s.Dir, "attachments"), path)
	if err != nil || !filepath.IsLocal(rel) {
		return inputError{403, "Forbidden attachment path"}
	}
	f, err := os.OpenInRoot(filepath.Join(s.Dir, "attachments"), rel)
	if err != nil {
		if os.IsNotExist(err) {
			return inputError{404, "Attachment file not found"}
		}
		return inputError{403, "Forbidden attachment path"}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return inputError{404, "Attachment file not found"}
	}
	mime := str(a["mimeType"])
	if mime == "" {
		mime = "application/octet-stream"
	}
	h := w.Header()
	if AttachmentHTML(str(a["filename"]), mime) || AttachmentHTML(path, "") {
		mime = "application/octet-stream"
		h.Set("Content-Disposition", `attachment; filename="attachment.bin"`)
		h.Set("X-Frame-Options", "DENY")
	}
	h.Set("Content-Type", mime)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	return nil
}
func (s *service) zip(w http.ResponseWriter, r *http.Request, body M) error {
	var ids []string
	if v, exists := body["ids"]; exists {
		if array(v) == nil {
			return bad("ids must be an array of conversation IDs")
		}
		ids = texts(v)
		if len(ids) != len(array(v)) {
			return bad("无效的对话ID")
		}
	}
	f, err := os.CreateTemp("", "memodock-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := s.ExportZIP(r.Context(), ids, f); err != nil {
		return err
	}
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="memodock-export-`+now()[:10]+`.zip"`)
	http.ServeContent(w, r, "backup.zip", time.Time{}, f)
	return nil
}
func queryParams(q url.Values) M {
	v := M{"starred": q.Get("starred") == "true"}
	for _, key := range []string{"q", "platform", "tag", "from", "to", "kind", "sourceArchive"} {
		if val := q.Get(key); val != "" {
			v[key] = val
		}
	}
	for _, key := range []string{"limit", "offset"} {
		if val, err := strconv.Atoi(q.Get(key)); err == nil {
			v[key] = val
		}
	}
	return v
}
