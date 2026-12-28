package devicelink

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync"
	"time"
)

const maxRoutes = 8

var sharedIPv4 = netip.MustParsePrefix("100.64.0.0/10")
var globalIPv6 = netip.MustParsePrefix("2000::/3")
var docIPv6 = netip.MustParsePrefix("2001:db8::/32")
var errUnreachable = errors.New(errCenter.Error())

// 仅在没有连通中心时允许回退。证书不符、邀请失效和已发出请求的错误不能自动换通道。
func IsUnreachable(err error) bool {
	return errors.Is(err, errUnreachable)
}

func localRoute(ip netip.Addr) bool {
	return ip.IsPrivate() || sharedIPv4.Contains(ip)
}

func routeIP(ip netip.Addr, public bool) bool {
	if !ip.IsGlobalUnicast() || ip.Is4In6() || ip.Zone() != "" {
		return false
	}
	return localRoute(ip) || public && (publicIPv4(ip) || globalIPv6.Contains(ip) && !docIPv6.Contains(ip))
}

func validRoutes(routes []string) bool {
	if len(routes) == 0 || len(routes) > maxRoutes {
		return false
	}
	for i, endpoint := range routes {
		addr, err := netip.ParseAddrPort(endpoint)
		if len(endpoint) > 64 || err != nil || addr.Port() < 1024 || !routeIP(addr.Addr(), true) || addr.String() != endpoint || slices.Contains(routes[:i], endpoint) {
			return false
		}
	}
	return true
}

// 配置在成员变化时按值复制，运行中的连接状态通过指针共享，不随配置写入磁盘。
type routeSet struct {
	mu        sync.Mutex
	order     []string
	active    string
	mapped    string
	public    bool
	listeners map[string]*routeListener
	hub       *Hub
	tls       *tls.Config
}

func (c *Config) UnmarshalJSON(data []byte) error {
	type saved Config
	var v saved
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if len(v.Endpoint) > 300 || len(v.Listen) > 64 || len(v.Extra) >= maxRoutes || len(v.Extra) > 0 && !validRoutes(append([]string{v.Endpoint}, v.Extra...)) {
		return errAddress
	}
	*c = Config(v)
	c.routes = &routeSet{}
	return nil
}

type routeListener struct {
	server  *http.Server
	stopped chan struct{}
}

func (l *routeListener) stop() {
	l.server.Close()
	// 立即停止时，Serve可能尚未登记监听器。等它释放端口再允许原址重启。
	<-l.stopped
}

func (r *routeSet) serve(ln *net.TCPListener) {
	server := &http.Server{Handler: r.hub, ReadHeaderTimeout: 8 * time.Second, ReadTimeout: time.Minute, WriteTimeout: 2 * time.Minute,
		IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	route := &routeListener{server: server, stopped: make(chan struct{})}
	endpoint := ln.Addr().String()
	r.listeners[endpoint] = route
	go func() {
		err := server.Serve(tls.NewListener(ln, r.tls))
		close(route.stopped)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			// 单个网卡异常时仅移除这一条，下次刷新可以重新监听。
			r.mu.Lock()
			if r.listeners[endpoint] == route {
				delete(r.listeners, endpoint)
				r.order = slices.DeleteFunc(r.order, func(value string) bool { return value == endpoint })
			}
			r.mu.Unlock()
		}
	}()
}

func (r *routeSet) stop() {
	r.mu.Lock()
	for _, listener := range r.listeners {
		listener.stop()
	}
	h := r.hub
	r.listeners, r.order, r.mapped = nil, nil, ""
	r.hub, r.tls = nil, nil
	r.mu.Unlock()
	h.Close()
}

// 公网访问授权只在当前运行期间生效，关闭时同步撤掉公网地址和额外监听。
func (c *Config) AllowPublic(allowed bool) {
	r := c.routes
	if !c.Auto || c.Listen == "" || r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.public = allowed
	if !allowed {
		r.mapped = ""
		r.order = slices.DeleteFunc(r.order, func(endpoint string) bool {
			addr, err := netip.ParseAddrPort(endpoint)
			if err == nil && (localRoute(addr.Addr()) || addr.Addr().IsLoopback()) {
				return false
			}
			r.listeners[endpoint].stop()
			delete(r.listeners, endpoint)
			return true
		})
	}
}

// 仅对自动中心更新当前可用的网卡。监听具体地址，未取得公网授权时不绑定公网地址。
func (c *Config) SetRoutes(ips []string) {
	r := c.routes
	if !c.Auto || c.Listen == "" || r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.listeners == nil {
		return
	}
	primary := netip.MustParseAddrPort(c.Listen)
	var next []string
	for _, raw := range ips {
		ip, err := netip.ParseAddr(raw)
		if err != nil || !routeIP(ip, r.public) && !(ip == primary.Addr() && ip.IsLoopback()) {
			continue
		}
		addr := netip.AddrPortFrom(ip, primary.Port())
		endpoint := addr.String()
		if slices.Contains(next, endpoint) {
			continue
		}
		if r.listeners[endpoint] == nil {
			ln, err := net.ListenTCP("tcp", net.TCPAddrFromAddrPort(addr))
			if err != nil {
				continue
			}
			r.serve(ln)
		}
		next = append(next, endpoint)
		// 为路由器授权映射预留最后一个地址。
		if len(next) == maxRoutes-1 {
			break
		}
	}
	for endpoint, listener := range r.listeners {
		if !slices.Contains(next, endpoint) {
			listener.stop()
			delete(r.listeners, endpoint)
		}
	}
	r.order = next
	if len(next) == 0 {
		r.mapped = ""
	}
}

func (c *Config) SetMapped(endpoint string) {
	r := c.routes
	if !c.Auto || c.Listen == "" || r == nil {
		return
	}
	addr, err := netip.ParseAddrPort(endpoint)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.mapped = ""
	if r.public && r.listeners != nil && err == nil && addr.Port() >= 1024 && publicIPv4(addr.Addr()) {
		r.mapped = addr.String()
	}
}

func (c *Config) Routes() []string {
	if r := c.routes; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if c.Auto && c.Listen != "" && r.listeners != nil || len(r.order) > 0 {
			all := slices.Clone(r.order)
			if len(all) > 0 && r.mapped != "" && !slices.Contains(all, r.mapped) {
				all = append(all, r.mapped)
			}
			return all
		}
	}
	return append([]string{c.Endpoint}, c.Extra...)
}

// 地址更新只改变已配对成员的候选列表，身份和证书指纹仍来自首次邀请。
func (c *Config) UpdateRoutes(endpoints []string) error {
	r := c.routes
	if c.Listen != "" || c.ID == "" || r == nil || !validRoutes(endpoints) {
		return errAddress
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.order = slices.Clone(endpoints)
	if !slices.Contains(endpoints, r.active) {
		r.active = ""
	}
	return nil
}

// 持久化时复制当前候选，已发出的请求仍使用原来的配置和证书。
func (c *Config) SnapshotRoutes() *Config {
	next := *c
	next.routes = &routeSet{}
	next.Pin = slices.Clone(c.Pin)
	next.DER = slices.Clone(c.DER)
	next.Key = slices.Clone(c.Key)
	next.Members = slices.Clone(c.Members)
	next.Extra = slices.Clone(c.Extra)
	if c.Listen == "" {
		if routes := c.Routes(); validRoutes(routes) {
			next.Endpoint, next.Extra = routes[0], routes[1:]
		}
	}
	return &next
}

func (c *Config) ActiveEndpoint() string {
	if r := c.routes; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.active != "" && c.Listen == "" {
			return r.active
		}
		if len(r.order) > 0 {
			return r.order[0]
		}
	}
	return c.Endpoint
}

// 握手时不发送邀请或成员凭据。先试上次成功的地址，短暂等待后并发尝试备选，只有胜出的连接交给HTTP。
func (c *Config) dialRoutes(ctx context.Context, candidates []string) (net.Conn, error) {
	if len(candidates) == 0 {
		return nil, errUnreachable
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	dialer := tls.Dialer{Config: pinned(c.Pin)}
	type result struct {
		conn     net.Conn
		endpoint string
		err      error
	}
	done := make(chan result)
	for i, endpoint := range candidates {
		go func() {
			if i > 0 {
				select {
				case <-time.After(200 * time.Millisecond):
				case <-ctx.Done():
					return
				}
			}
			conn, err := dialer.DialContext(ctx, "tcp", endpoint)
			select {
			case done <- result{conn, endpoint, err}:
			case <-ctx.Done():
				if conn != nil {
					conn.Close()
				}
			}
		}()
	}
	failure := errUnreachable
	for range candidates {
		select {
		case <-ctx.Done():
			return nil, failure
		case result := <-done:
			if result.err != nil {
				var op *net.OpError
				if !errors.As(result.err, &op) || op.Op != "dial" {
					failure = errCenter
				}
				continue
			}
			if r := c.routes; r != nil && c.Listen == "" {
				r.mu.Lock()
				if len(r.order) == 0 || slices.Contains(r.order, result.endpoint) {
					r.active = result.endpoint
				}
				r.mu.Unlock()
			}
			return result.conn, nil
		}
	}
	return nil, failure
}
