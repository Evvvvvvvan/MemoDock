package backend

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"memodock/desktop/internal/devicelink"
)

var groupSharedRange = netip.MustParsePrefix("100.64.0.0/10")

func groupPrivate(ip netip.Addr) bool {
	return ip.IsPrivate() || groupSharedRange.Contains(ip)
}

// 物理网卡优先，保留用户自己的组网隧道。仅在用户授权期间使用公网接口。
func groupAddresses(public bool) []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var lan, other, wan []string
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if slices.ContainsFunc([]string{"bridge", "vmnet", "vbox", "vethernet", "docker", "virbr", "br-", "veth", "awdl", "llw"}, func(prefix string) bool {
			return strings.HasPrefix(name, prefix)
		}) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, item := range addrs {
			prefix, err := netip.ParsePrefix(item.String())
			ip := prefix.Addr()
			if err != nil || !ip.IsGlobalUnicast() || ip.Is4In6() || ip.Zone() != "" {
				continue
			}
			switch {
			case ip.Is4() && ip.IsPrivate() && iface.Flags&net.FlagPointToPoint == 0 && len(iface.HardwareAddr) > 0:
				lan = append(lan, ip.String())
			case groupPrivate(ip):
				other = append(other, ip.String())
			case public:
				wan = append(wan, ip.String())
			}
		}
	}
	return append(append(lan, other...), wan...)
}

func localGroupAddress() string {
	if ips := groupAddresses(false); len(ips) > 0 {
		return ips[0]
	}
	return ""
}

type groupNetwork struct {
	public bool
	lease  string
	cancel context.CancelFunc
	ready  chan struct{}
}

func (n *groupNetwork) reset() {
	if n.cancel != nil {
		n.cancel()
	}
	*n = groupNetwork{}
}

// 自动中心切换网卡时沿用原端口和身份，手填地址始终按用户的设置监听。
func (s *service) refreshRoutes() {
	g := &s.group
	c := g.cfg
	if c == nil || !c.Auto || c.Listen == "" || g.hub == nil {
		return
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	if err != nil || addr.Addr().IsLoopback() {
		return
	}
	n := &g.network
	c.AllowPublic(n.public)
	c.SetRoutes(groupAddresses(n.public))
	var local string
	if n.public {
		for _, ep := range c.Routes() {
			if ap, e := netip.ParseAddrPort(ep); e == nil && ap.Addr().Is4() && ap.Addr().IsPrivate() {
				local = ep
				break
			}
		}
	}
	if local == n.lease {
		return
	}
	if n.cancel != nil {
		n.cancel()
	}
	n.lease = local
	c.SetMapped("")
	if local == "" {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	ready := make(chan struct{})
	n.cancel, n.ready = cancel, ready
	go devicelink.MaintainMapping(ctx, local, func(ep string) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if ctx.Err() != nil || g.cfg != c || n.ready != ready {
			return
		}
		c.SetMapped(ep)
		select {
		case <-ready:
		default:
			close(ready)
		}
	})
}

func (g *deviceGroup) stopInternet() {
	g.network.reset()
	if g.cfg != nil && g.cfg.Auto && g.cfg.Listen != "" {
		g.cfg.AllowPublic(false)
	}
}

// 旧版自动中心没有网卡选择标志，只有明确同意后才扩展原本监听单个私网地址的设备组。
func canSelectRoutes(c *devicelink.Config) bool {
	if c == nil || c.Listen == "" {
		return false
	}
	addr, err := netip.ParseAddrPort(c.Listen)
	return c.Auto || c.Endpoint == c.Listen && err == nil && addr.Port() >= 1024 && groupPrivate(addr.Addr())
}

func (s *service) changeInternet(ctx context.Context, enable bool) (M, error) {
	g := &s.group
	g.mu.Lock()
	c := g.cfg
	if !canSelectRoutes(c) {
		g.mu.Unlock()
		return nil, errGroup
	}
	if enable {
		s.vault.mu.Lock()
		allowed := s.vault.groupSync(c)
		s.vault.mu.Unlock()
		if !allowed {
			g.mu.Unlock()
			return nil, errGroup
		}
	}
	if g.hub == nil {
		// 仅有公网网卡时，重启后需要本次授权才能恢复原有中心。
		if !enable || !c.Auto || !errors.Is(g.problem, errDirectUnavailable) {
			g.mu.Unlock()
			return nil, errGroup
		}
		g.network.public = true
		g.problem = s.restartGroup(c)
		if g.problem != nil {
			g.network.reset()
			err := g.problem
			g.mu.Unlock()
			return nil, err
		}
		c = g.cfg
	}
	g.hub.RevokeSyncInvite()
	g.stopCloudPairing()
	if !enable {
		g.stopInternet()
		s.refreshCloudRoster()
		g.mu.Unlock()
		return s.groupAction(ctx, M{"type": "group"})
	}
	if !c.Auto {
		next := *c
		next.Auto = true
		c = &next
		g.cfg = c
	}
	g.network.public = true
	s.refreshRoutes()
	ready := g.network.ready
	g.mu.Unlock()
	if ready != nil {
		select {
		case <-ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(4 * time.Second):
		}
	}
	g.mu.Lock()
	same := g.cfg == c && g.network.public == enable
	g.mu.Unlock()
	if !same {
		return nil, errGroup
	}
	return s.groupAction(ctx, M{"type": "invite", "automatic": true})
}

func publicGroupEndpoint(ep string) bool {
	addr, err := netip.ParseAddrPort(ep)
	return err != nil || !groupPrivate(addr.Addr()) && !addr.Addr().IsLoopback()
}

func groupConnection(ep string) string {
	addr, err := netip.ParseAddrPort(ep)
	if err != nil || !groupPrivate(addr.Addr()) && !addr.Addr().IsLoopback() {
		return "跨网直连"
	}
	if groupSharedRange.Contains(addr.Addr()) || addr.Addr().Is6() {
		return "私网直连"
	}
	interfaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range interfaces {
			if iface.Flags&net.FlagPointToPoint != 0 {
				continue
			}
			addrs, _ := iface.Addrs()
			for _, a := range addrs {
				if p, e := netip.ParsePrefix(a.String()); e == nil && p.Contains(addr.Addr()) {
					return "局域网直连"
				}
			}
		}
	}
	return "私网直连"
}

func (s *service) restartGroup(c *devicelink.Config) error {
	if c.Auto && c.Listen != "" {
		next := *c
		c = &next
		addr, err := netip.ParseAddrPort(c.Listen)
		if err != nil {
			return errGroup
		}
		if !addr.Addr().IsLoopback() {
			ips := groupAddresses(s.group.network.public)
			if len(ips) == 0 {
				return errDirectUnavailable
			}
			if !slices.Contains(ips, addr.Addr().String()) {
				c.Listen = netip.AddrPortFrom(netip.MustParseAddr(ips[0]), addr.Port()).String()
				c.Endpoint = c.Listen
			}
		}
		c.Public = s.group.network.public
	}
	return s.startGroup(c)
}

// 只保存已通过原中心证书验证的候选地址，离组或切换身份后的迟到回包不能重新建立配对。
func (s *service) saveMemberRoutes(c *devicelink.Config) {
	g := &s.group
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cfg != c || c.Listen != "" {
		return
	}
	next := c.SnapshotRoutes()
	routes := append([]string{next.Endpoint}, next.Extra...)
	if slices.Equal(g.savedRoutes, routes) {
		g.saveIssue = ""
		return
	}
	if err := writeAtomic(s.groupPath(), []byte(jsonText(next))); err != nil {
		g.saveIssue = "无法保存新地址，将在下次连接时重试"
		return
	}
	g.savedRoutes, g.saveIssue = routes, ""
}
