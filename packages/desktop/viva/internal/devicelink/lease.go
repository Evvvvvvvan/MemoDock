package devicelink

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/netip"
	"time"
)

// 路由器报告的上游地址可能仍处于运营商内网，不能作为公网入口发给其他设备。
func publicIPv4(ip netip.Addr) bool {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	b := ip.As4()
	switch b[0] {
	case 0:
		return false
	case 100:
		return b[1] < 64 || b[1] > 127
	case 192:
		return !(b[1] == 0 && (b[2] == 0 || b[2] == 2) || b[1] == 88 && b[2] == 99)
	case 198:
		return b[1] != 18 && b[1] != 19 && !(b[1] == 51 && b[2] == 100)
	case 203:
		return b[1] != 0 || b[2] != 113
	}
	return b[0] < 224
}

// 只信任系统提供的直连默认网关，拒绝经其他接口或隧道转发映射请求。
func mappingGateway(ctx context.Context, ip netip.Addr) netip.AddrPort {
	list, err := net.Interfaces()
	if err != nil {
		return netip.AddrPort{}
	}
	for _, iface := range list {
		const active = net.FlagUp | net.FlagRunning | net.FlagBroadcast
		if iface.Flags&active != active || iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			network, err := netip.ParsePrefix(addr.String())
			if err != nil || network.Addr() != ip {
				continue
			}
			gateway := defaultGateway(ctx, iface)
			if gateway != ip && gateway.IsPrivate() && network.Contains(gateway) {
				return netip.AddrPortFrom(gateway, 5351)
			}
		}
	}
	return netip.AddrPort{}
}

// MaintainMapping 仅由用户授权的中心调用。租约与当前监听地址绑定，取消时撤销该端口的映射。
func MaintainMapping(ctx context.Context, listen string, changed func(endpoint string)) {
	local, err := netip.ParseAddrPort(listen)
	if err != nil || !local.Addr().Is4() || !local.Addr().IsPrivate() || local.Port() < 1024 {
		changed("")
		return
	}
	for ctx.Err() == nil {
		gateway := mappingGateway(ctx, local.Addr())
		if gateway.IsValid() && ctx.Err() == nil {
			keepLease(ctx, local, gateway, changed, mappingGateway)
		}
		changed("")
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}

// PCP MAP（RFC 6887）每个监听器只申请一个短期TCP映射。续期和释放必须沿用同一随机标识。
func keepLease(ctx context.Context, local, gateway netip.AddrPort, changed func(string), current func(context.Context, netip.Addr) netip.AddrPort) {
	conn, err := net.DialUDP("udp4", &net.UDPAddr{IP: local.Addr().AsSlice()}, net.UDPAddrFromAddrPort(gateway))
	if err != nil {
		return
	}
	defer conn.Close()
	var req [60]byte
	req[0], req[1], req[36] = 2, 1, 6
	binary.BigEndian.PutUint32(req[4:8], 300)
	addr := local.Addr().As16()
	copy(req[8:24], addr[:])
	rand.Read(req[24:36])
	binary.BigEndian.PutUint16(req[40:42], local.Port())
	zero := netip.IPv4Unspecified().As16()
	copy(req[44:], zero[:])
	// 即使应答丢失也尝试释放；网关不可达时依靠短租到期回收。
	defer func() {
		clear(req[4:8])
		clear(req[42:44])
		copy(req[44:], zero[:])
		if conn.SetWriteDeadline(time.Now().Add(200*time.Millisecond)) == nil {
			conn.Write(req[:])
		}
	}()
	for ctx.Err() == nil {
		if conn.SetDeadline(time.Now().Add(2*time.Second)) != nil {
			return
		}
		if _, err := conn.Write(req[:]); err != nil {
			return
		}
		stop := context.AfterFunc(ctx, func() { conn.SetReadDeadline(time.Now()) })
		var reply [61]byte
		n, err := conn.Read(reply[:])
		stop()
		if err != nil || ctx.Err() != nil || n != 60 || reply[0] != 2 || reply[1] != 129 || reply[3] != 0 ||
			!bytes.Equal(req[24:37], reply[24:37]) || !bytes.Equal(req[40:42], reply[40:42]) {
			return
		}
		lifetime := binary.BigEndian.Uint32(reply[4:8])
		port := binary.BigEndian.Uint16(reply[42:44])
		ip := netip.AddrFrom16([16]byte(reply[44:60])).Unmap()
		if lifetime < 2 || lifetime > 300 || port < 1024 || !publicIPv4(ip) {
			return
		}
		copy(req[42:], reply[42:60])
		changed(netip.AddrPortFrom(ip, port).String())
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Duration(lifetime) * time.Second / 2):
		}
		if current(ctx, local.Addr()) != gateway {
			return
		}
	}
}
