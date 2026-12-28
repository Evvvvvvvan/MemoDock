package devicelink

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 仅保存在本机独立文件中，不进入归档、项目接力、MCP或浏览器设置。
type Config struct {
	ID, Name, Endpoint, Token string
	Pin                       []byte
	Listen                    string
	DER, Key                  []byte
	Members                   []Member
	StorageLimit              int64    `json:",omitempty"`
	Extra                     []string `json:",omitempty"`
	Auto                      bool     `json:",omitempty"`
	Public                    bool     `json:"-"`
	autoPort                  bool
	routes                    *routeSet
}

var errCenter = errors.New("无法连接设备中心，请检查地址、证书和网络")
var errAddress = errors.New("请填写设备名、监听IP和其他设备可达的地址，两处地址均需端口")
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)
var memberPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)

func endpointOK(address string) bool {
	host, port, err := net.SplitHostPort(address)
	n, e := strconv.ParseUint(port, 10, 16)
	if e != nil || err != nil || n == 0 {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	return hostPattern.MatchString(host)
}

func Create(name, listen, endpoint string) (*Config, error) {
	addr, err := netip.ParseAddrPort(listen)
	if !ValidName(name) || err != nil || addr.Port() == 0 || addr.Addr().Zone() != "" || addr.Addr().IsMulticast() || !endpointOK(endpoint) {
		return nil, errAddress
	}
	return newConfig(name, listen, endpoint, false)
}

func CreateAuto(name, ip string) (*Config, error) {
	return createAutomatic(name, ip, false)
}

func CreatePublicAuto(name, ip string) (*Config, error) {
	return createAutomatic(name, ip, true)
}

func createAutomatic(name, ip string, public bool) (*Config, error) {
	addr, err := netip.ParseAddr(ip)
	if !ValidName(name) || err != nil || !routeIP(addr, public) && !private(addr) {
		return nil, errAddress
	}
	listen := netip.AddrPortFrom(addr, 0).String()
	c, err := newConfig(name, listen, listen, true)
	if err == nil {
		c.Auto, c.Public = true, public
	}
	return c, err
}

func newConfig(name, listen, endpoint string, autoPort bool) (*Config, error) {
	der, key, err := certificate(time.Now().AddDate(10, 0, 0))
	if err != nil {
		return nil, err
	}
	pin := sha256.Sum256(der)
	c := &Config{ID: rand.Text(), Name: name, Endpoint: endpoint, Token: rand.Text(), Listen: listen, DER: der, Key: key, Pin: pin[:], autoPort: autoPort, routes: &routeSet{}}
	c.Members = []Member{{ID: c.ID, Name: name, Hash: hubHash(c.Token)}}
	return c, nil
}

func (c *Config) Start(save func([]Member, int64) error) (*Hub, func(), error) {
	cert, err := x509.ParseCertificate(c.DER)
	pin := sha256.Sum256(c.DER)
	if err != nil || len(c.Key) != ed25519.PrivateKeySize || !bytes.Equal(pin[:], c.Pin) || !ed25519.PrivateKey(c.Key).Public().(ed25519.PublicKey).Equal(cert.PublicKey) ||
		len(c.Members) == 0 || c.Members[0] != (Member{ID: c.ID, Name: c.Name, Hash: hubHash(c.Token)}) {
		return nil, nil, errCenter
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	if err != nil || c.autoPort != (addr.Port() == 0) || !c.autoPort && !endpointOK(c.Endpoint) ||
		c.Auto && !routeIP(addr.Addr(), c.Public) && !private(addr.Addr()) {
		return nil, nil, errAddress
	}
	if c.routes == nil {
		c.routes = &routeSet{}
	}
	r := c.routes
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listeners != nil {
		return nil, nil, errCenter
	}
	ln, err := net.ListenTCP("tcp", net.TCPAddrFromAddrPort(addr))
	if err != nil {
		return nil, nil, errors.New("设备中心未能启动，请检查监听地址和端口占用")
	}
	if c.autoPort {
		// 直接持有系统分配的监听端口，重启时复用保存的实际地址。
		c.Listen = ln.Addr().String()
		c.Endpoint, c.autoPort = c.Listen, false
	}
	h := NewHub(c.Members, save)
	h.cloudIdentity = c
	h.vaultLimit = c.StorageLimit
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{c.DER}, PrivateKey: ed25519.PrivateKey(c.Key)}}}
	r.hub, r.tls, r.public = h, cfg, c.Public
	r.listeners = make(map[string]*routeListener)
	if c.Auto {
		r.order = []string{c.Listen}
	}
	r.serve(ln)
	return h, sync.OnceFunc(r.stop), nil
}

func (c *Config) Invitation(h *Hub) string {
	secret := rand.Text()
	h.Invite(secret)
	return c.invitation("MD2", secret)
}

func (c *Config) SyncInvitation(h *Hub, key []byte) (string, error) {
	routes := c.Routes()
	if len(routes) == 0 || len(routes) > 1 && !validRoutes(routes) {
		return "", errAddress
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(key) != 32 || h.vault == nil || len(h.members) == 0 || c.Listen == "" || h.members[0].ID != c.ID || h.members[0].Hash != hubHash(c.Token) {
		return "", ErrInvitation
	}
	secret := rand.Text()
	h.inviteLocked(secret, key)
	version := "MD3"
	if len(routes) > 1 {
		version = "MD4"
	}
	return c.encodeInvite(version, strings.Join(routes, ","), secret), nil
}

func (c *Config) invitation(version, secret string) string {
	return c.encodeInvite(version, c.ActiveEndpoint(), secret)
}

func (c *Config) encodeInvite(version, address, secret string) string {
	return version + "/" + base64.RawURLEncoding.EncodeToString([]byte(address)) + "/" + base64.RawURLEncoding.EncodeToString(c.Pin) + "/" + secret
}

func Join(ctx context.Context, name, invite string) (*Config, error) {
	c, _, err := joinGroup(ctx, name, invite, "MD2")
	return c, err
}

func JoinSync(ctx context.Context, name, invite string) (*Config, []byte, error) {
	return joinGroup(ctx, name, invite, "MD3")
}

func parseGroupInvite(invite, version string) *Config {
	invite = strings.TrimSpace(invite)
	if len(invite) > 1024 {
		return nil
	}
	if version == "MD3" && strings.HasPrefix(invite, "MD4/") {
		version = "MD4"
	}
	fields := strings.Split(invite, "/")
	if len(fields) != 4 || fields[0] != version || !memberPattern.MatchString(fields[3]) ||
		version != "MD2" && strings.ContainsAny(invite, "\r\n") {
		return nil
	}
	address, err := base64.RawURLEncoding.Strict().DecodeString(fields[1])
	pin, e := base64.RawURLEncoding.Strict().DecodeString(fields[2])
	if err != nil || e != nil || len(pin) != sha256.Size {
		return nil
	}
	routes := strings.Split(string(address), ",")
	if version == "MD4" {
		if len(routes) < 2 || !validRoutes(routes) {
			return nil
		}
	} else if len(routes) != 1 || !endpointOK(routes[0]) {
		return nil
	}
	return &Config{Endpoint: routes[0], Extra: routes[1:], Pin: pin, Token: fields[3], routes: &routeSet{}}
}

// 预览仅返回中心地址，域名不做解析，也不向中心发送邀请。
func SyncEndpoint(invite string) (string, bool) {
	c := parseGroupInvite(invite, "MD3")
	if c == nil {
		return "", false
	}
	routes := c.Routes()
	local := true
	for _, endpoint := range routes {
		addr, err := netip.ParseAddrPort(endpoint)
		if err != nil || !localRoute(addr.Addr()) && !addr.Addr().IsLoopback() {
			local = false
		}
	}
	return strings.Join(routes, ", "), local
}

func joinGroup(ctx context.Context, name, invite, version string) (*Config, []byte, error) {
	c := parseGroupInvite(invite, version)
	if c == nil || !ValidName(name) {
		return nil, nil, ErrInvitation
	}
	c.Name = name
	input := joinRequest{Name: name, Token: rand.Text(), Sync: version == "MD3"}
	body, _ := json.Marshal(input)
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil {
			sent.Store(true)
		}
	}}
	var result joinResponse
	status, err := c.request(httptrace.WithClientTrace(ctx, trace), "join", nil, body, &result)
	c.Token = input.Token
	if err == nil && memberPattern.MatchString(result.ID) && result.Name == name &&
		(input.Sync && len(result.Key) == 32 || !input.Sync && result.Key == nil) {
		c.ID = result.ID
		return c, result.Key, nil
	}
	clear(result.Key)
	if err == nil {
		err = ErrInvitation
	}
	// 中心先登记成员再返回身份。请求发出后响应丢失时，仅用本次生成的成员凭据退出。
	if status == http.StatusOK || status == http.StatusNoContent || status == 0 && sent.Load() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if _, leaveErr := c.Action(cleanup, "leave", ""); leaveErr != nil {
			return nil, nil, errors.New("配对未完成，请在中心核对设备列表并重新邀请")
		}
	}
	return nil, nil, err
}

func (c *Config) request(ctx context.Context, action string, params url.Values, body []byte, out any) (int, error) {
	candidates := c.Routes()
	if len(candidates) == 0 {
		return 0, errUnreachable
	}
	if c.Listen != "" && !c.Auto {
		// 中心本机不依赖路由器回环或公网域名解析。
		local, err := netip.ParseAddrPort(c.Listen)
		if err != nil {
			return 0, errAddress
		}
		if local.Addr().IsUnspecified() {
			ip := netip.IPv6Loopback()
			if local.Addr().Is4() {
				ip = netip.AddrFrom4([4]byte{127, 0, 0, 1})
			}
			local = netip.AddrPortFrom(ip, local.Port())
		}
		candidates = []string{local.String()}
	} else if c.Listen != "" && len(candidates) > 1 {
		candidates = candidates[:1]
	} else if i := slices.Index(candidates, c.ActiveEndpoint()); i > 0 {
		candidates[0], candidates[i] = candidates[i], candidates[0]
	}
	address := candidates[0]
	if !endpointOK(address) || len(c.Pin) != sha256.Size || len(candidates) > 1 && !validRoutes(candidates) {
		return 0, errCenter
	}
	u := url.URL{Scheme: "https", Host: address, Path: "/" + action, RawQuery: params.Encode()}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return 0, errAddress
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	timeout := 12 * time.Second
	if action == "send" || action == "get" || action == "vaultPut" || action == "vaultGet" {
		timeout = time.Minute
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true,
			DialTLSContext: func(_ context.Context, _, _ string) (net.Conn, error) {
				return c.dialRoutes(ctx, candidates)
			}}}
	resp, err := client.Do(req)
	if err != nil {
		if IsUnreachable(err) && ctx.Err() == nil {
			return 0, errUnreachable
		}
		return 0, errCenter
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	switch status {
	case 200, 204:
	case 401, 403:
		return status, errors.New("设备授权或邀请已失效，请重新配对")
	case 409:
		return status, errors.New("设备名已使用或设备组已满")
	case 404:
		if action == "vaultList" {
			return status, errors.New("中心未开启备份托管，请在中心的管理设备页开启")
		}
		return status, errors.New("内容已失效或没有接收权限")
	case http.StatusInsufficientStorage:
		return status, errors.New("中心备份空间不足或无法写入，请检查托管上限和可用磁盘空间")
	case http.StatusTooManyRequests:
		return status, errors.New("设备中心繁忙，请稍后重试")
	default:
		return status, errors.New("设备中心拒绝请求，请刷新成员并检查容量")
	}
	if out == nil {
		return status, nil
	}
	raw, binary := out.(*[]byte)
	limit := 1 << 20
	if binary {
		limit = hubMaxPayload
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit+1)))
	if err != nil || len(data) > limit {
		return status, errCenter
	}
	if binary {
		*raw = data
	} else if json.Unmarshal(data, out) != nil {
		return status, errCenter
	}
	return status, nil
}

func (c *Config) List(ctx context.Context) (Roster, error) {
	var result Roster
	_, err := c.request(ctx, "list", nil, nil, &result)
	if err == nil && c.Listen == "" && len(result.Endpoints) > 0 {
		if !slices.ContainsFunc(result.Peers, func(p Peer) bool { return p.ID == c.ID }) || c.UpdateRoutes(result.Endpoints) != nil {
			return Roster{}, errCenter
		}
	}
	return result, err
}

func (c *Config) Send(ctx context.Context, targets []string, raw []byte) (Delivery, error) {
	var result Delivery
	_, err := c.request(ctx, "send", url.Values{"to": targets}, raw, &result)
	return result, err
}

func (c *Config) Get(ctx context.Context, id string) ([]byte, error) {
	var raw []byte
	_, err := c.request(ctx, "get", url.Values{"id": {id}}, nil, &raw)
	return raw, err
}

func (c *Config) Action(ctx context.Context, action, id string) (int, error) {
	return c.request(ctx, action, url.Values{"id": {id}}, nil, nil)
}

func (c *Config) Vault(ctx context.Context, action, name string, data []byte, out any) error {
	_, err := c.request(ctx, action, url.Values{"name": {name}}, data, out)
	return err
}
