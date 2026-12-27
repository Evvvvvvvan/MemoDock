package devicelink

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDeviceHub(t *testing.T) {
	host, a, b, c := rand.Text(), rand.Text(), rand.Text(), rand.Text()
	seed := []Member{{ID: "home", Name: "中心", Hash: hubHash(host)}}
	var saved []Member
	var storage sync.Mutex
	h := NewHub(seed, func(v []Member, _ int64) error {
		storage.Lock()
		defer storage.Unlock()
		saved = v
		return nil
	})
	defer h.Close()
	server := httptest.NewTLSServer(h)
	defer server.Close()
	client := server.Client()
	client.Timeout = 5 * time.Second
	request := func(token, path, raw string, want int, dst any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status=%d want %d, err=%v", path, resp.StatusCode, want, err)
		}
		if bytes.Contains(body, []byte(token)) || bytes.Contains(body, []byte(hubHash(token))) {
			t.Fatal("不应回传设备凭据")
		}
		if text, ok := dst.(string); ok {
			if string(body) != text {
				t.Fatal("收件内容不完整")
			}
		} else if dst != nil && json.Unmarshal(body, dst) != nil {
			t.Fatal("响应格式不符", path)
		}
	}
	var p, q, r Peer
	join := func(secret, name, token string, want int, dst *Peer) {
		t.Helper()
		data, _ := json.Marshal(map[string]string{"name": name, "token": token})
		if dst == nil {
			request(secret, "/join", string(data), want, nil)
		} else {
			request(secret, "/join", string(data), want, dst)
		}
	}
	invite := rand.Text()
	h.Invite(invite)
	h.Invite("")
	join(invite, "A", a, 401, nil)
	h.Invite(invite)
	current := rand.Text()
	h.Invite(current)
	h.RevokeInvite("MD2/old/" + invite)
	if h.InvitationExpiry().IsZero() {
		t.Fatal("旧页面撤销了新的邀请")
	}
	join(invite, "A", a, 401, nil)
	join(current, "A\n", a, 400, nil)
	join(current, "中心", a, 409, nil)
	join(current, "A", host, 409, nil)
	join(current, "A", a, 200, &p)
	if !h.InvitationExpiry().IsZero() {
		t.Fatal("已使用的邀请仍显示有效")
	}
	join(current, "B", b, 401, nil)
	h.Invite(invite)
	join(invite, "B", b, 200, &q)
	h.Invite(current)
	join(current, "C", c, 200, &r)
	storage.Lock()
	members := slices.Clone(saved)
	storage.Unlock()
	if len(members) != 4 || members[1].ID != p.ID || members[1].Hash != hubHash(a) || !p.Online || p.Name != "A" {
		t.Fatal("设备注册表与已确认的设备不一致")
	}
	request(rand.Text(), "/list", "", 401, nil)
	request(a, "/revoke?id="+q.ID, "", 404, nil)
	request(a, "/send?to="+p.ID, "batch", 400, nil)
	request(a, "/send?to=home&to=missing", "batch", 400, nil)
	request(a, "/send?to=home&to=home", "batch", 400, nil)
	body := strings.Repeat("片段", 16000)
	var batch Delivery
	request(a, "/send?to=home&to="+q.ID, body, 200, &batch)
	expiry, err := time.Parse(time.RFC3339Nano, batch.Expires)
	if err != nil || time.Until(expiry) > hubLifetime || time.Until(expiry) < 4*time.Minute || batch.Size != len(body) || batch.From != p.ID || batch.Name != "A" {
		t.Fatal("发送回执错误")
	}
	id := "?id=" + batch.ID
	var roster Roster
	request(c, "/list", "", 200, &roster)
	if len(roster.Peers) != 4 || len(roster.Inbox) != 0 {
		t.Fatal("未指定的第三方可见收件箱")
	}
	for _, op := range []string{"/get", "/ack", "/cancel", "/status"} {
		request(c, op+id, "", 404, nil)
	}
	request(host, "/list", "", 200, &roster)
	if !slices.Equal(roster.Inbox, []Delivery{batch}) {
		t.Fatal("指定收件人的批次不一致")
	}
	request(host, "/cancel"+id, "", 404, nil)
	request(a, "/get"+id, "", 404, nil)
	request(a, "/status"+id, "", 200, nil)
	request(host, "/get"+id, "", 200, body)
	request(host, "/get"+id, "", 200, body)
	request(host, "/ack"+id, "", 204, nil)
	request(host, "/get"+id, "", 404, nil)
	request(a, "/status"+id, "", 200, nil)
	request(b, "/get"+id, "", 200, body)
	request(b, "/ack"+id, "", 204, nil)
	request(a, "/status"+id, "", 204, nil)
	h.mu.Lock()
	remaining := h.used
	h.seen[q.ID] = time.Now().Add(-46 * time.Second)
	h.mu.Unlock()
	if remaining != 0 {
		t.Fatal("最后一个收件人确认后仍保留内容")
	}
	request(host, "/list", "", 200, &roster)
	if roster.Peers[2].Online || len(roster.Inbox) != 0 {
		t.Fatal("失去心跳后仍显示在线")
	}
	request(b, "/list", "", 200, &roster)
	if !roster.Peers[2].Online {
		t.Fatal("心跳没有恢复在线状态")
	}

	request(host, "/send?to="+p.ID, "withdraw", 200, &batch)
	request(host, "/cancel?id="+batch.ID, "", 204, nil)
	request(a, "/get?id="+batch.ID, "", 404, nil)
	request(host, "/status?id="+batch.ID, "", 404, nil)
	var partial Delivery
	request(a, "/send?to=home&to="+r.ID, "cancel after revoke", 200, &partial)
	request(a, "/send?to=home&to="+r.ID, "second", 200, &batch)
	if h.Revoke("home") == nil || h.Revoke(r.ID) != nil {
		t.Fatal("中心或成员权限异常")
	}
	request(c, "/list", "", 401, nil)
	request(c, "/get?id="+batch.ID, "", 401, nil)
	request(a, "/status?id="+partial.ID, "", 200, nil)
	request(a, "/cancel?id="+partial.ID, "", 204, nil)
	request(host, "/get?id="+partial.ID, "", 404, nil)
	request(host, "/get?id="+batch.ID, "", 200, "second")
	request(host, "/ack?id="+batch.ID, "", 204, nil)
	request(a, "/status?id="+batch.ID, "", 404, nil)
	request(a, "/send?to=home", "third", 200, &batch)
	if err := h.Revoke(p.ID); err != nil {
		t.Fatal(err)
	}
	request(host, "/get?id="+batch.ID, "", 404, nil)
	request(a, "/list", "", 401, nil)
	request(host, "/leave", "", 403, nil)
	request(b, "/leave", "", 204, nil)
	request(b, "/list", "", 401, nil)
	h.Close()
	request(host, "/list", "", 401, nil)
}

func TestDeviceHubBoundaries(t *testing.T) {
	host, peer := rand.Text(), rand.Text()
	members := []Member{{ID: "host", Name: "主机", Hash: hubHash(host)}, {ID: "peer", Name: "客机", Hash: hubHash(peer)}}
	h := NewHub(members, func([]Member, int64) error { return errors.New("disk") })
	defer h.Close()
	key := rand.Text()
	h.Invite(key)
	if _, code := h.join(hubHash(key), "A", rand.Text()); code != 500 || h.Revoke("peer") == nil || len(h.members) != 2 {
		t.Fatal("注册表写入失败时不应改变授权")
	}
	h.save = nil
	h.until = time.Now().Add(-time.Second)
	if _, code := h.join(hubHash(key), "A", rand.Text()); code != 401 {
		t.Fatal("过期邀请被接受")
	}
	h.Invite(key)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			_, code := h.join(hubHash(key), fmt.Sprintf("pc%d", i), rand.Text())
			if code != 200 && code != 401 {
				t.Error("并发入组状态异常")
			}
		})
	}
	wg.Wait()
	if len(h.members) != 3 {
		t.Fatal("单次邀请重复使用")
	}
	for i := 3; i < 65; i++ {
		h.Invite(key)
		_, code := h.join(hubHash(key), fmt.Sprintf("node%d", i), rand.Text())
		if i < 64 && code != 200 || i == 64 && code != 409 {
			t.Fatal("设备数量上限错误", i)
		}
	}

	send := func(n int64, want int) Delivery {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/send?to=peer", strings.NewReader("ab"))
		req.ContentLength = n
		d, status := h.send(req, hubHash(host))
		if status != want {
			t.Fatal("上传状态异常", status)
		}
		return d
	}
	send(hubMaxPayload+1, 413)
	send(3, 400)
	if h.used != 0 || h.uploading != 0 {
		t.Fatal("读取失败未释放配额")
	}
	h.used = hubMaxBytes - 1
	send(2, 429)
	h.used = 0
	d := send(2, 200)
	h.mu.Lock()
	h.batches[d.ID].expiry = time.Now().Add(-time.Second)
	h.batches[d.ID].timer.Reset(time.Millisecond)
	h.mu.Unlock()
	if _, code := h.control(hubHash(host), "/status", d.ID); code != 404 {
		t.Fatal("已过期消息仍可见")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.mu.Lock()
		clean := len(h.batches) == 0 && h.used == 0
		h.mu.Unlock()
		if clean {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("没有自动释放过期内容")
		}
		time.Sleep(time.Millisecond)
	}

	reader, writer := io.Pipe()
	req := httptest.NewRequest(http.MethodPost, "/send?to=peer", reader)
	req.ContentLength = 2
	done := make(chan int, 1)
	go func() {
		_, status := h.send(req, hubHash(host))
		done <- status
	}()
	defer reader.Close()
	defer writer.Close()
	if _, err := writer.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := h.Revoke("peer"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("b")); err != nil {
		t.Fatal(err)
	}
	if <-done != 403 || len(h.batches) != 0 || h.uploading != 0 || h.used != 0 {
		t.Fatal("撤销后在途上传仍被投递")
	}
}
