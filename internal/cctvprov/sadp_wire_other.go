//go:build !windows

// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"net"

	"golang.org/x/net/ipv4"
)

func wireEnablePacketInfo(_ *net.UDPConn, p *ipv4.PacketConn) error {
	return p.SetControlMessage(ipv4.FlagInterface, true)
}

func (s *wireSocket) readWire(buf []byte) (int, int, net.IP, error) {
	n, control, addr, err := s.PacketConn.ReadFrom(buf)
	peer, ok := addr.(*net.UDPAddr)
	if control == nil || !ok {
		return n, 0, nil, err
	}
	return n, control.IfIndex, peer.IP, err
}
