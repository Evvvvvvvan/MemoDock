package devicelink

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestSyncRoutes(t *testing.T) {
	const primary = "10.0.1.23:43901"
	c, err := Create("中心", primary, primary)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHub(c.Members, nil)
	defer h.Close()
	if err := h.SetVault(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	c.Extra = []string{"100.100.3.4:43901", "[fd00::1]:43901"}
	invite, err := c.SyncInvitation(h, make([]byte, 32))
	if err != nil || !strings.HasPrefix(invite, "MD4/") {
		t.Fatal("多个候选未使用跨网邀请", err)
	}
	if detail, local := SyncEndpoint(invite); !local || detail != strings.Join(c.Routes(), ", ") {
		t.Fatal("多地址预览与实际候选不一致")
	}
	member := parseGroupInvite(invite, "MD3")
	if member == nil || !slices.Equal(member.Routes(), c.Routes()) || !h.RevokeInvite(invite) {
		t.Fatal("解析或撤销跨网邀请失败")
	}
	member.ID, member.Token = rand.Text(), rand.Text()
	raw, err := json.Marshal(member)
	if err != nil {
		t.Fatal(err)
	}
	var restored Config
	if err := json.Unmarshal(raw, &restored); err != nil || !slices.Equal(restored.Routes(), c.Routes()) {
		t.Fatal("重启丢失候选地址", err)
	}
	for _, bad := range []string{"host.example:40000", "127.0.0.1:40000", "[::1]:41000", "169.254.169.254:40000", "[fe80::1%en0]:50000", "198.51.100.2:45000", "[::ffff:127.0.0.1]:15000", "10.0.1.1:443", "0.0.0.0:15000", primary} {
		endpoints := []string{primary, bad}
		invalid := c.encodeInvite("MD4", strings.Join(endpoints, ","), rand.Text())
		if text, _ := SyncEndpoint(invalid); text != "" || restored.UpdateRoutes(endpoints) == nil || !slices.Equal(restored.Routes(), c.Routes()) {
			t.Fatal("不应接受无效或重复的网络地址", bad)
		}
	}
	for _, value := range []Config{
		{Endpoint: strings.Repeat("x", 400)},
		{Endpoint: primary, Extra: make([]string, maxRoutes)},
		{Endpoint: primary, Extra: []string{"[fe80::1]:40000"}},
	} {
		raw, err := json.Marshal(value)
		if err != nil || json.Unmarshal(raw, &restored) == nil || !slices.Equal(restored.Routes(), c.Routes()) {
			t.Fatal("读取非法路由配置时应拒绝且不更新既有配置")
		}
	}
	changed := []string{"[fd00::3]:46900"}
	if err := restored.UpdateRoutes(changed); err != nil {
		t.Fatal(err)
	}
	changed[0] = ""
	after, err := json.Marshal(&restored)
	if err != nil || !bytes.Equal(raw, after) || restored.ActiveEndpoint() != "[fd00::3]:46900" {
		t.Fatal("更新网卡不应修改持久身份或引用外部列表")
	}
}

func TestRosterRoutes(t *testing.T) {
	// 仅在回环上完成真实的证书校验和授权，不连接用于验证名单的候选地址。
	host, token := rand.Text(), rand.Text()
	h := NewHub([]Member{{ID: "host", Hash: hubHash(host)}, {ID: "peer", Hash: hubHash(token)}}, nil)
	defer h.Close()
	endpoints := []string{"10.1.0.1:41000", "100.100.3.4:41000", "[fd00::1]:41000"}
	h.cloudIdentity = &Config{Auto: true, Endpoint: endpoints[0], Extra: endpoints[1:]}
	server := httptest.NewTLSServer(h)
	defer server.Close()
	pin := sha256.Sum256(server.Certificate().Raw)
	origin := server.Listener.Addr().String()
	peer := &Config{Endpoint: origin, ID: "peer", Token: token, Pin: pin[:], routes: &routeSet{}}
	denied := peer.SnapshotRoutes()
	denied.Token = rand.Text()
	if roster, err := denied.List(t.Context()); err == nil || len(roster.Endpoints) != 0 || denied.ActiveEndpoint() != origin {
		t.Fatal("未授权的请求不应获得中心路由")
	}
	roster, err := peer.List(t.Context())
	if err != nil || !slices.Equal(roster.Endpoints, endpoints) || !slices.Equal(peer.Routes(), endpoints) || peer.Endpoint != origin {
		t.Fatal("成员心跳未更新运行中的候选地址", err)
	}
	roster.Endpoints[0] = ""
	snapshot := peer.SnapshotRoutes()
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var restored Config
	if err := json.Unmarshal(data, &restored); err != nil || !slices.Equal(restored.Routes(), endpoints) || restored.ID != peer.ID || restored.Token != token || !bytes.Equal(restored.Pin, pin[:]) {
		t.Fatal("地址快照未保留完整的配对身份和候选地址", err)
	}
	snapshot.Pin[0] ^= 1
	snapshot.Extra[0] = ""
	if !slices.Equal(peer.Routes(), endpoints) || sha256.Sum256(server.Certificate().Raw) != [32]byte(peer.Pin) {
		t.Fatal("配置副本影响运行中的身份或路由")
	}
}

func TestConcurrentRouteSnapshots(t *testing.T) {
	a := []string{"10.1.0.2:41000", "100.100.3.4:41000"}
	b := []string{"[fd00::1]:42000"}
	c := &Config{Endpoint: a[0], Extra: a[1:], ID: "peer", routes: &routeSet{}}
	var wg sync.WaitGroup
	for _, endpoints := range [][]string{a, b} {
		wg.Go(func() {
			for range 100 {
				if err := c.UpdateRoutes(endpoints); err != nil {
					t.Error(err)
					return
				}
				if got := c.SnapshotRoutes().Routes(); !slices.Equal(got, a) && !slices.Equal(got, b) {
					t.Error("地址快照混入不同轮次的网卡")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestRosterRouteValidation(t *testing.T) {
	for _, tc := range []struct {
		id     string
		routes []string
	}{
		{"peer", nil},
		{"peer", []string{"10.1.0.1:41000", "127.0.0.1:41000"}},
		{"other", []string{"10.1.0.1:41000"}},
	} {
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(Roster{Peers: []Peer{{ID: tc.id}}, Endpoints: tc.routes})
		}))
		pin := sha256.Sum256(server.Certificate().Raw)
		origin := server.Listener.Addr().String()
		peer := &Config{Endpoint: origin, ID: "peer", Token: rand.Text(), Pin: pin[:], routes: &routeSet{}}
		_, err := peer.List(t.Context())
		server.Close()
		if (err == nil) != (tc.routes == nil) || IsUnreachable(err) || peer.ActiveEndpoint() != origin {
			t.Fatal("旧版名单应正常读取，非法候选或不含本机的名单不能替换地址或触发网盘回退", err)
		}
	}
}

func TestRouteConsent(t *testing.T) {
	for _, ip := range []string{"10.1.0.1", "100.127.255.255", "fd00::1"} {
		if _, err := CreateAuto("中心", ip); err != nil {
			t.Fatal("无法使用私网或组网地址", err)
		}
	}
	// 这里只验证地址预览和授权，不实际对外监听或发起连接。
	const remote = "2606:4700:4700::1111"
	if _, err := CreateAuto("中心", remote); err == nil {
		t.Fatal("未经授权接受了公网地址")
	}
	if _, err := CreatePublicAuto("中心", remote); err != nil {
		t.Fatal("未接受授权的公网IPv6")
	}
	c, err := CreateAuto("中心", "10.1.0.1")
	if err != nil {
		t.Fatal(err)
	}
	c.Listen, c.Endpoint = "10.1.0.1:41000", "10.1.0.1:41000"
	c.routes = &routeSet{order: []string{c.Listen}, listeners: map[string]*routeListener{}}
	c.SetMapped("1.1.1.1:43901")
	if len(c.Routes()) != 1 {
		t.Fatal("未经同意发送了公网地址")
	}
	c.AllowPublic(true)
	c.SetMapped("1.1.1.1:43901")
	detail, local := SyncEndpoint(c.encodeInvite("MD4", strings.Join(c.Routes(), ","), rand.Text()))
	if local || !strings.Contains(detail, "1.1.1.1:43901") {
		t.Fatal("包含公网地址的邀请未警告")
	}
	c.AllowPublic(false)
	if len(c.Routes()) != 1 {
		t.Fatal("撤销授权后仍有公网地址")
	}
}

func TestRouteHandshake(t *testing.T) {
	center := func() (*Config, func()) {
		t.Helper()
		c, err := CreateAuto("中心", "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		_, stop, err := c.Start(nil)
		if err != nil {
			t.Fatal(err)
		}
		return c, stop
	}
	a, stop := center()
	defer stop()
	b, stopOther := center()
	defer stopOther()
	peer := &Config{Pin: a.Pin, Endpoint: b.Listen, routes: &routeSet{}}
	if _, err := peer.List(t.Context()); err == nil || IsUnreachable(err) {
		t.Fatal("证书不匹配不能回退到网盘")
	}
	conn, err := peer.dialRoutes(t.Context(), []string{b.Listen, a.Listen})
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if peer.ActiveEndpoint() != a.Listen {
		t.Fatal("未选用通过证书验证的中心")
	}
	peer.Endpoint = a.Listen
	if _, err := peer.List(t.Context()); err == nil || IsUnreachable(err) {
		t.Fatal("已失效的凭据不能回退到网盘")
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			a.SetRoutes([]string{"127.0.0.1", "127.0.0.1", "bad"})
			if _, err := a.List(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	a.SetRoutes(nil)
	if _, err := peer.List(t.Context()); !IsUnreachable(err) {
		t.Fatal("中心离线后不能识别网盘回退", err)
	}
	addr := netip.MustParseAddrPort(a.Listen)
	ln, err := net.ListenTCP("tcp4", net.TCPAddrFromAddrPort(addr))
	if err != nil {
		t.Fatal("移除网卡后未释放监听", err)
	}
	ln.Close()
	a.SetRoutes([]string{"127.0.0.1"})
	if _, err := a.List(t.Context()); err != nil {
		t.Fatal("网卡恢复后无法重连", err)
	}
}
