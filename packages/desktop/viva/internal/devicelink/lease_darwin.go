package devicelink

import (
	"context"
	"net"
	"net/netip"
	"os/exec"
	"strings"
	"time"
)

func defaultGateway(ctx context.Context, iface net.Interface) netip.Addr {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "/sbin/route", "-n", "get", "-inet", "default").Output()
	if err != nil {
		return netip.Addr{}
	}
	var gateway netip.Addr
	var name string
	for line := range strings.SplitSeq(string(raw), "\n") {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		switch key {
		case "gateway":
			gateway, _ = netip.ParseAddr(strings.TrimSpace(value))
		case "interface":
			name = strings.TrimSpace(value)
		}
	}
	if name != iface.Name {
		return netip.Addr{}
	}
	return gateway
}
