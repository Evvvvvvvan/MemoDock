package devicelink

import (
	"context"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

func defaultGateway(_ context.Context, iface net.Interface) netip.Addr {
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &table) != nil {
		return netip.Addr{}
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	var gateway netip.Addr
	var metric uint32
	for _, row := range table.Rows() {
		if int(row.InterfaceIndex) != iface.Index || row.DestinationPrefix.PrefixLength != 0 ||
			row.NextHop.Family != windows.AF_INET || row.Loopback != 0 || row.ValidLifetime == 0 {
			continue
		}
		if !gateway.IsValid() || row.Metric < metric {
			next := (*windows.RawSockaddrInet4)(unsafe.Pointer(&row.NextHop))
			gateway, metric = netip.AddrFrom4(next.Addr), row.Metric
		}
	}
	return gateway
}
