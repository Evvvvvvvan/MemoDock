package devicelink

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestMappingAddresses(t *testing.T) {
	for _, raw := range []string{"", "0.0.0.0:43210", "127.0.0.1:43210", "192.168.0.9:0", "192.168.0.9:53", "100.64.0.1:43210", "[::1]:43210"} {
		got := "unexpected"
		MaintainMapping(t.Context(), raw, func(s string) { got = s })
		if got != "" {
			t.Fatal("不可映射的地址未被拒绝", raw)
		}
	}
	for _, raw := range []string{"0.1.2.3", "10.0.0.1", "100.96.1.1", "127.0.0.1", "169.254.1.1", "172.16.0.1", "192.168.0.1", "192.0.2.1", "198.18.1.1", "198.51.100.4", "203.0.113.8", "224.0.0.1", "255.255.255.255", "::1"} {
		if publicIPv4(netip.MustParseAddr(raw)) {
			t.Fatal("保留或内网地址被当作公网地址", raw)
		}
	}
}

// 网关和客户端只在回环上收发，公网地址只用于校验报文，测试不会读取系统默认路由。
func TestMappingLease(t *testing.T) {
	for _, mode := range []string{"renew", "cancel", "nonce", "port", "upstream", "lifetime", "denied"} {
		t.Run(mode, func(t *testing.T) {
			local := netip.MustParseAddrPort("127.0.0.1:42315")
			server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			gateway := server.LocalAddr().(*net.UDPAddr).AddrPort()
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			endpoints := make(chan string, 3)
			go func() {
				defer close(endpoints)
				keepLease(ctx, local, gateway, func(s string) { endpoints <- s }, func(context.Context, netip.Addr) netip.AddrPort { return gateway })
			}()
			var nonce []byte
			read := func(life uint32, hint uint16) ([]byte, *net.UDPAddr) {
				t.Helper()
				if err := server.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Fatal(err)
				}
				var msg [64]byte
				n, peer, err := server.ReadFromUDP(msg[:])
				if err != nil || n != 60 {
					t.Fatal("未收到映射请求", n, err)
				}
				if msg[0] != 2 || msg[1] != 1 || msg[36] != 6 || binary.BigEndian.Uint32(msg[4:]) != life ||
					netip.AddrFrom16([16]byte(msg[8:24])).Unmap() != local.Addr() ||
					binary.BigEndian.Uint16(msg[40:]) != local.Port() || binary.BigEndian.Uint16(msg[42:]) != hint {
					t.Fatal("映射请求范围或租约不符")
				}
				if nonce == nil {
					nonce = bytes.Clone(msg[24:36])
				} else if !bytes.Equal(nonce, msg[24:36]) {
					t.Fatal("续约或释放修改了随机标识")
				}
				return msg[:n], peer
			}
			reply := func(hint uint16) {
				t.Helper()
				msg, peer := read(300, hint)
				msg[1] = 129
				clear(msg[8:24])
				binary.BigEndian.PutUint32(msg[4:], 2)
				binary.BigEndian.PutUint16(msg[42:], 54321)
				ip := netip.MustParseAddr("8.8.8.8").As16()
				switch mode {
				case "cancel":
					return
				case "nonce":
					msg[24] ^= 1
				case "port":
					msg[41] ^= 1
				case "upstream":
					ip = netip.MustParseAddr("100.64.1.2").As16()
				case "lifetime":
					binary.BigEndian.PutUint32(msg[4:], 7200)
				case "denied":
					msg[3] = 2
				}
				copy(msg[44:], ip[:])
				if _, err := server.WriteToUDP(msg, peer); err != nil {
					t.Fatal(err)
				}
			}
			reply(0)
			if mode == "renew" {
				if got := <-endpoints; got != "8.8.8.8:54321" {
					t.Fatal("网关分配结果不符", got)
				}
				reply(54321)
				if got := <-endpoints; got != "8.8.8.8:54321" {
					t.Fatal("续期失败", got)
				}
			}
			if mode == "renew" || mode == "cancel" {
				cancel()
			}
			read(0, 0)
			if got, ok := <-endpoints; ok {
				t.Fatal("错误应答产生了可用公网入口", got)
			}
		})
	}
}
