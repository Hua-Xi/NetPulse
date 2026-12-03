// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
)

func readIPv6Neighbors(index int) []ipv6Neighbor {
	raw, err := syscall.NetlinkRIB(syscall.RTM_GETNEIGH, syscall.AF_INET6)
	if err != nil {
		return nil
	}
	msgs, err := syscall.ParseNetlinkMessage(raw)
	if err != nil {
		return nil
	}
	var result []ipv6Neighbor
	for _, msg := range msgs {
		data := msg.Data
		if msg.Header.Type != syscall.RTM_NEWNEIGH || len(data) < 12 || data[0] != syscall.AF_INET6 ||
			int(binary.NativeEndian.Uint32(data[4:])) != index || binary.NativeEndian.Uint16(data[8:])&0xde == 0 {
			continue
		}
		var ip netip.Addr
		var hardware string
		for attrs := data[12:]; len(attrs) >= 4; {
			n := int(binary.NativeEndian.Uint16(attrs))
			step := (n + 3) &^ 3
			if n < 4 || step > len(attrs) {
				break
			}
			value := attrs[4:n]
			switch binary.NativeEndian.Uint16(attrs[2:]) & 0x3fff {
			case 1:
				if len(value) == 16 {
					ip, _ = netip.AddrFromSlice(value)
				}
			case 2:
				if len(value) == 6 {
					hardware = mac(net.HardwareAddr(value).String())
				}
			}
			attrs = attrs[step:]
		}
		if ip.IsLinkLocalUnicast() && hardware != "" {
			result = append(result, ipv6Neighbor{ip, hardware})
		}
		if len(result) >= 512 {
			break
		}
	}
	return result
}

func nativeMulticastEcho(context.Context, netip.Addr, int) netip.Addr { return netip.Addr{} }
