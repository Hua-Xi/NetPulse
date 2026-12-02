//go:build !windows

// SPDX-License-Identifier: GPL-3.0-only

package cctv

import (
	"net"

	"golang.org/x/net/ipv4"
)

func wireEnablePacketInfo(_ *net.UDPConn, p *ipv4.PacketConn) error {
	return p.SetControlMessage(ipv4.FlagInterface, true)
}

func (s *wireSocket) readWire(buf []byte) (int, int, error) {
	n, control, _, err := s.PacketConn.ReadFrom(buf)
	if control == nil {
		return n, 0, err
	}
	return n, control.IfIndex, err
}
