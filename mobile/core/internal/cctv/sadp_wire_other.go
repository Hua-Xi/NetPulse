//go:build !windows

// SPDX-License-Identifier: GPL-3.0-only

package cctv

import (
	"net"
	"syscall"

	"golang.org/x/net/ipv4"
	"golang.org/x/sys/unix"
)

func wireReuseAddr(_, _ string, raw syscall.RawConn) error {
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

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
