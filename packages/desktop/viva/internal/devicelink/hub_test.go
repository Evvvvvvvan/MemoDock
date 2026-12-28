package devicelink

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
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
	if _, code := h.join(hubHash(key), joinRequest{Name: "A", Token: rand.Text()}); code != 500 || h.Revoke("peer") == nil || len(h.members) != 2 {
		t.Fatal("注册表写入失败时不应改变授权")
	}
	h.save = nil
	h.until = time.Now().Add(-time.Second)
	if _, code := h.join(hubHash(key), joinRequest{Name: "A", Token: rand.Text()}); code != 401 {
		t.Fatal("过期邀请被接受")
	}
	h.Invite(key)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			_, code := h.join(hubHash(key), joinRequest{Name: fmt.Sprintf("pc%d", i), Token: rand.Text()})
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
		_, code := h.join(hubHash(key), joinRequest{Name: fmt.Sprintf("node%d", i), Token: rand.Text()})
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

func TestAutoDeviceCenter(t *testing.T) {
	for _, ip := range []string{"", "0.0.0.0", "192.0.2.1", "::1", "localhost", "192.168.1.1:1234"} {
		if _, err := CreateAuto("中心", ip); err == nil {
			t.Fatal("自动监听接受了非私网IPv4地址", ip)
		}
	}
	if _, err := Create("中心", "127.0.0.1:0", "127.0.0.1:1234"); err == nil {
		t.Fatal("手动配置应保留原端口校验")
	}
	c, err := CreateAuto("中心", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	_, stop, err := c.Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(c)
	stop()
	addr, e := netip.ParseAddrPort(c.Listen)
	if err != nil || e != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 || c.Listen != c.Endpoint {
		t.Fatal("没有保留绑定网卡及系统分配的端口")
	}
	var resumed Config
	if err := json.Unmarshal(data, &resumed); err != nil {
		t.Fatal(err)
	}
	_, stop, err = resumed.Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if _, err := c.List(t.Context()); err != nil || resumed.Listen != c.Listen {
		t.Fatal("重启后无法通过原地址访问", err)
	}
}

func TestSyncInvitation(t *testing.T) {
	ctx := t.Context()
	c, err := CreateAuto("中心", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h, stop, err := c.Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	key := make([]byte, 32)
	rand.Read(key)
	if _, err := c.SyncInvitation(h, key); err == nil {
		t.Fatal("未托管时不能发出同步邀请")
	}
	if err := h.SetVault(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SyncInvitation(h, key[:31]); err == nil {
		t.Fatal("接受了不完整的同步密钥")
	}
	reject := func(invite string) {
		t.Helper()
		if got, k, err := JoinSync(ctx, "新设备", invite); err == nil || got != nil || k != nil {
			t.Fatal("无效邀请仍可配对或获得密钥")
		}
	}
	ordinary := c.Invitation(h)
	h.RevokeSyncInvite()
	reject("MD3" + ordinary[3:])
	member, err := Join(ctx, "旧设备", ordinary)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := member.SyncInvitation(h, key); err == nil {
		t.Fatal("普通成员能够代替中心发出同步邀请")
	}
	issue := func() string {
		t.Helper()
		invite, err := c.SyncInvitation(h, key)
		if err != nil || !strings.HasPrefix(invite, "MD3/") || strings.Contains(invite, base64.RawURLEncoding.EncodeToString(key)) {
			t.Fatal("同步邀请不符合预期", err)
		}
		return invite
	}
	first := issue()
	invite := issue()
	reject(first)
	if h.RevokeInvite(first) {
		t.Fatal("旧邀请撤销了当前邀请")
	}
	if _, err := Join(ctx, "新设备", "MD2"+invite[3:]); err == nil {
		t.Fatal("同步邀请被降级为普通邀请")
	}
	fields := strings.Split(invite, "/")
	fields[2] = base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	reject(strings.Join(fields, "/"))
	h.mu.Lock()
	h.save = func([]Member, int64) error { return errors.New("disk") }
	h.mu.Unlock()
	reject(invite)
	h.mu.Lock()
	h.save = nil
	h.mu.Unlock()
	results := make(chan *Config, 2)
	for i := range 2 {
		go func() {
			got, k, err := JoinSync(ctx, fmt.Sprintf("电脑%d", i), invite)
			if err == nil && (got == nil || !bytes.Equal(k, key)) || err != nil && (got != nil || k != nil) {
				t.Error("并发领取的密钥或设备身份错误")
			}
			results <- got
		}()
	}
	a, b := <-results, <-results
	if (a == nil) == (b == nil) {
		t.Fatal("并发领取应恰好成功一次")
	}
	reject(invite)
	roster, err := member.List(ctx)
	if err != nil || len(roster.Peers) != 3 || !h.InvitationExpiry().IsZero() {
		t.Fatal("单次邀请未正确注册一台设备", err)
	}
	data, err := json.Marshal([]any{c, member, a, b, roster})
	if err != nil || bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString(key))) {
		t.Fatal("配置或设备列表泄露同步密钥")
	}
	invite = issue()
	h.RevokeSyncInvite()
	reject(invite)
	invite = issue()
	if !h.RevokeInvite(invite) {
		t.Fatal("未能撤销同步邀请")
	}
	reject(invite)
	invite = issue()
	if err := h.SetVault(""); err != nil {
		t.Fatal(err)
	}
	reject(invite)
}

func TestSyncEndpoint(t *testing.T) {
	c := Config{Pin: make([]byte, sha256.Size)}
	secret := rand.Text()
	for endpoint, local := range map[string]bool{
		"192.168.1.20:1234": true, "127.0.0.1:1234": true, "[fd00::1]:443": true,
		"192.0.2.10:1234": false, "hub.example.invalid:443": false,
	} {
		c.Endpoint = endpoint
		if got, private := SyncEndpoint(" " + c.invitation("MD3", secret) + "\n"); got != endpoint || private != local {
			t.Fatal("同步邀请地址预览错误", endpoint, got, private)
		}
	}
	c.Endpoint = "192.168.1.20:1234"
	valid := c.invitation("MD3", secret)
	bad := []string{c.invitation("MD2", secret), valid + "/", valid[:len(valid)-1], valid[:6] + "\n" + valid[6:]}
	c.Endpoint = "0.0.0.0:0"
	bad = append(bad, c.invitation("MD3", secret))
	c.Endpoint, c.Pin = "192.168.1.20:1234", c.Pin[:31]
	bad = append(bad, c.invitation("MD3", secret))
	for _, invite := range bad {
		if got, local := SyncEndpoint(invite); got != "" || local {
			t.Fatal("无效邀请不应显示中心地址")
		}
	}
}

func TestJoinResponseLost(t *testing.T) {
	for _, failure := range []string{"disconnect", "invalid", "leave failed"} {
		t.Run(failure, func(t *testing.T) {
			c := Config{ID: rand.Text(), Token: rand.Text()}
			h := NewHub([]Member{{ID: c.ID, Name: "中心", Hash: hubHash(c.Token)}}, nil)
			defer h.Close()
			if err := h.SetVault(t.TempDir()); err != nil {
				t.Fatal(err)
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/join" {
					result := httptest.NewRecorder()
					h.ServeHTTP(result, r)
					if result.Code != http.StatusOK {
						t.Error("未完成成员登记", result.Code)
					}
					if failure == "disconnect" {
						panic(http.ErrAbortHandler)
					}
					w.Write([]byte("{}"))
					return
				}
				if r.URL.Path == "/leave" && failure == "leave failed" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				h.ServeHTTP(w, r)
			}))
			defer server.Close()
			pin := sha256.Sum256(server.Certificate().Raw)
			c.Endpoint, c.Listen, c.Pin = server.Listener.Addr().String(), server.Listener.Addr().String(), pin[:]
			invite, err := c.SyncInvitation(h, make([]byte, 32))
			if err != nil {
				t.Fatal(err)
			}
			member, key, err := JoinSync(t.Context(), "接收端", invite)
			if err == nil || member != nil || key != nil || !h.InvitationExpiry().IsZero() {
				t.Fatal("失败配对不应返回凭据或重新激活已领取邀请")
			}
			want := 1
			if failure == "leave failed" {
				want = 2
				if !strings.Contains(err.Error(), "核对设备列表") {
					t.Fatal("清退失败时未提示核对设备", err)
				}
			}
			roster, err := c.List(t.Context())
			if err != nil || len(roster.Peers) != want || roster.Peers[0].ID != c.ID {
				t.Fatal("配对失败后的设备组成员不符", err)
			}
		})
	}
}

func TestSyncInvitationExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub([]Member{{ID: "host"}}, nil)
		defer h.Close()
		key := bytes.Repeat([]byte{1}, 32)
		h.mu.Lock()
		h.inviteLocked(rand.Text(), key)
		pending := h.syncKey
		h.mu.Unlock()
		time.Sleep(hubLifetime + time.Second)
		synctest.Wait()
		if h.syncKey != nil || h.inviteTimer != nil || h.invitation != "" || !bytes.Equal(pending, make([]byte, 32)) || key[0] != 1 {
			t.Fatal("过期应仅清除待领取的密钥副本")
		}
	})
}
