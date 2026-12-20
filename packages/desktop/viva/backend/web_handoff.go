package backend

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

const handoffPage = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>MemoDock</title>
<style>:root{color-scheme:light dark}body{max-width:34em;padding:12vh 7vw;margin:auto;font:16px/1.65 system-ui}h1{font-size:21px}p{opacity:.8}hr{border:0;border-top:1px solid #8885;margin:1.8em 0}</style>
<h1>记忆坞 · 正在连接浏览器扩展</h1><p>配对后，扩展会打开目标网页并填入新对话，由你决定是否发送。</p><p>如果停在这里，请在本浏览器启用最新扩展，在「数据与设置 → 配对与安全」完成配对，再回到记忆坞重试。</p>
<hr><section lang="en"><h1>MemoDock · Connecting to the extension</h1><p>Your paired extension opens a new chat and fills the composer. You decide when to send.</p><p>If this page stays open, enable the latest extension here, pair it under Settings → Pairing &amp; security, then retry in MemoDock.</p></section></html>`

type webHandoff struct {
	id, target, text string
	expires          time.Time
	done             chan string
}

func (s *service) handoffText(opts M) (string, error) {
	source, err := s.transferSource(opts)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for i, line := range source.lines {
		if i > 0 {
			b.WriteString("\n\n")
		}
		role := "User"
		if line.role == "assistant" {
			role = "Assistant"
		}
		if opts["english"] != true {
			if line.role == "user" {
				role = "用户"
			} else {
				role = "助手"
			}
		}
		fmt.Fprintf(&b, "[%s]\n%s", role, line.text)
	}
	return b.String(), nil
}

func (s *service) sendToWeb(ctx context.Context, opts M, ready func(M)) (M, error) {
	target := str(opts["target"])
	if platforms[target]["category"] != "web" {
		return nil, errors.New("不支持的网页目标")
	}
	text, err := s.handoffText(opts)
	if err != nil {
		return nil, err
	}
	req := &webHandoff{id: importUUID(), target: target, text: text, expires: time.Now().Add(time.Minute), done: make(chan string, 1)}
	s.webMu.Lock()
	if s.webDraft != nil {
		s.webMu.Unlock()
		return nil, errors.New("另一条对话正在交给浏览器，请稍后重试")
	}
	s.webDraft = req
	s.webMu.Unlock()
	defer func() {
		s.webMu.Lock()
		if s.webDraft == req {
			s.webDraft = nil
		}
		s.webMu.Unlock()
	}()
	ready(M{"id": req.id, "port": s.port})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Until(req.expires)):
		return M{"status": "expired"}, nil
	case status := <-req.done:
		return M{"status": status}, nil
	}
}

func (s *service) finishWeb(id, status string) (M, error) {
	s.webMu.Lock()
	defer s.webMu.Unlock()
	if s.webDraft == nil || s.webDraft.id != id {
		return nil, inputError{410, "Expired"}
	}
	if status == "filled" && s.webDraft.text != "" {
		return nil, bad("Not claimed")
	}
	s.webDraft.done <- status
	s.webDraft = nil
	return M{"ok": true}, nil
}

// 交接号只在本机页的片段中出现，网页地址不携带正文或配对令牌。只有目标匹配且首次领取时返回正文。
func (s *service) webRequest(w http.ResponseWriter, r *http.Request, body M) {
	w.Header().Set("Cache-Control", "no-store")
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() || !s.authorized(r) {
		failHTTP(w, inputError{403, "Local pairing required"})
		return
	}
	action, id := str(body["action"]), str(body["id"])
	if action == "finish" {
		status := str(body["status"])
		switch status {
		case "filled", "occupied", "truncated", "missing", "wrongPage", "rejected":
		default:
			failHTTP(w, bad("Invalid status"))
			return
		}
		result, err := s.finishWeb(id, status)
		if err != nil {
			failHTTP(w, err)
			return
		}
		sendJSON(w, 200, result)
		return
	}
	s.webMu.Lock()
	req := s.webDraft
	if req == nil || req.id != id || req.text == "" || !time.Now().Before(req.expires) {
		s.webMu.Unlock()
		failHTTP(w, inputError{410, "Expired"})
		return
	}
	result := M{"target": req.target}
	switch action {
	case "prepare":
		result["url"] = platforms[req.target]["homeUrl"]
	case "take":
		if body["target"] != req.target {
			s.webMu.Unlock()
			failHTTP(w, bad("Wrong target"))
			return
		}
		result["text"] = req.text
		req.text = ""
	default:
		s.webMu.Unlock()
		failHTTP(w, bad("Invalid action"))
		return
	}
	s.webMu.Unlock()
	sendJSON(w, 200, result)
}
