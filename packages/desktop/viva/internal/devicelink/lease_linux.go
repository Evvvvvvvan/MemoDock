package devicelink

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

func defaultGateway(_ context.Context, iface net.Interface) netip.Addr {
	raw, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return netip.Addr{}
	}
	var gateway netip.Addr
	var metric int
	for line := range strings.SplitSeq(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[0] != iface.Name || fields[1] != "00000000" || fields[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil || flags&3 != 3 {
			continue
		}
		next, err := strconv.ParseUint(fields[2], 16, 32)
		cost, e := strconv.Atoi(fields[6])
		if err == nil && e == nil && (!gateway.IsValid() || cost < metric) {
			var ip [4]byte
			binary.NativeEndian.PutUint32(ip[:], uint32(next))
			gateway, metric = netip.AddrFrom4(ip), cost
		}
	}
	return gateway
}
