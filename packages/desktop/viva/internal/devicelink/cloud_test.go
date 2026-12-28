package devicelink

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCloudPairIdentity(t *testing.T) {
	c, err := CreateAuto("主机", "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	h, stop, err := c.Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := h.SetVault(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	rand.Read(key)
	issue := func() string {
		t.Helper()
		code, err := c.SyncInvitation(h, key)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	makeRequest := func(invite string) (*CloudPair, []byte) {
		t.Helper()
		p, err := NewCloudPair(invite)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := p.Request("另一台电脑")
		if err != nil {
			t.Fatal(err)
		}
		return p, raw
	}
	if _, err := NewCloudPair(c.Invitation(h)); err == nil {
		t.Fatal("普通邀请不能授予网盘同步权限")
	}
	revoked := issue()
	a, raw := makeRequest(revoked)
	if !h.RevokeInvite(revoked) {
		t.Fatal("无法撤销")
	}
	if _, _, err := a.Answer(h, raw); !errors.Is(err, ErrInvitation) {
		t.Fatal("已撤销的申请仍能配对")
	}
	expired := issue()
	a, raw = makeRequest(expired)
	h.mu.Lock()
	h.until = time.Now().Add(-time.Second)
	h.mu.Unlock()
	if _, _, err := a.Answer(h, raw); !errors.Is(err, ErrInvitation) {
		t.Fatal("已过期的申请仍能配对")
	}
	invite := issue()
	a, raw = makeRequest(invite)
	b, _ := makeRequest(invite)
	bad := bytes.Clone(raw)
	bad[len(bad)-1] ^= 1
	if _, _, err := a.Answer(h, bad); !errors.Is(err, ErrInvitation) {
		t.Fatal("被篡改的申请被接受")
	}
	var wg sync.WaitGroup
	results := make(chan []byte, 2)
	for range 2 {
		wg.Go(func() {
			issuer, err := NewCloudPair(invite)
			if err != nil {
				t.Error(err)
				return
			}
			reply, _, err := issuer.Answer(h, raw)
			if err == nil {
				results <- reply
			}
		})
	}
	wg.Wait()
	if len(results) != 1 {
		t.Fatal("并发申请没有且仅有一台成功", len(results))
	}
	reply := <-results
	if _, _, err := b.Complete(reply); err == nil {
		t.Fatal("相同邀请的其他设备能解开回信")
	}
	bad = bytes.Clone(reply)
	bad[len(bad)-1] ^= 1
	if _, _, err := a.Complete(bad); err == nil {
		t.Fatal("错误回信通过验证")
	}
	member, k, err := a.Complete(reply)
	if err != nil || !bytes.Equal(k, key) || member.Name != "另一台电脑" {
		t.Fatal("申请者未能取得中心授权", err)
	}
	if _, _, err := a.Complete(reply); err == nil {
		t.Fatal("重复领取了凭据")
	}
	if _, _, err := JoinSync(t.Context(), "未授权设备", invite); err == nil {
		t.Fatal("网盘已消耗的邀请还能在直连领取")
	}
	for _, secret := range [][]byte{key, c.Pin, []byte(c.Endpoint), []byte(member.Name), []byte(member.Token), []byte(strings.Split(invite, "/")[3])} {
		if bytes.Contains(raw, secret) || bytes.Contains(reply, secret) {
			t.Fatal("配对文件泄露明文")
		}
	}
	checkOnline := func(want bool) {
		t.Helper()
		roster, err := c.List(t.Context())
		if err != nil || len(roster.Peers) != 2 || roster.Peers[1].ID != member.ID || roster.Peers[1].Online != want {
			t.Fatal("中心未按实际直连状态选择备用同步", want, err)
		}
	}
	checkOnline(false)
	var names []string
	if err := member.Vault(t.Context(), "vaultList", "", nil, &names); err != nil {
		t.Fatal(err)
	}
	checkOnline(true)
	if roster, err := member.List(t.Context()); err != nil || len(roster.Peers) != 2 {
		t.Fatal("网盘授予的身份无法连接中心", err)
	}
}
