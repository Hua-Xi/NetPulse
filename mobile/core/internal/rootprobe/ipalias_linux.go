//go:build linux

// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func aliasInterfaces() ([]aliasInterface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []aliasInterface
	for _, nic := range ifaces {
		if nic.Flags&net.FlagLoopback != 0 || !aliasNIC.MatchString(nic.Name) {
			continue
		}
		addrs, err := nic.Addrs()
		if err != nil {
			return nil, err
		}
		entry := aliasInterface{name: nic.Name, index: nic.Index}
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() {
				entry.addrs = append(entry.addrs, p.Addr())
			}
		}
		out = append(out, entry)
	}
	return out, nil
}

func changeAlias(index int, prefix netip.Prefix, add bool) error {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_ROUTE)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err = unix.Bind(fd, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return err
	}
	timeout := unix.NsecToTimeval(int64(750 * time.Millisecond))
	if err = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &timeout); err != nil {
		return err
	}
	// An IPv4 address request consists of the interface address header and
	// two four-byte address attributes. No route, gateway or DNS is replaced.
	const header = unix.NLMSG_HDRLEN
	const attribute = header + unix.SizeofIfAddrmsg
	var body [attribute + 16]byte
	order := binary.NativeEndian
	order.PutUint32(body[:4], uint32(len(body)))
	kind, flags := uint16(unix.RTM_DELADDR), uint16(unix.NLM_F_REQUEST|unix.NLM_F_ACK)
	if add {
		kind = unix.RTM_NEWADDR
		flags |= unix.NLM_F_CREATE | unix.NLM_F_EXCL
	}
	order.PutUint16(body[4:6], kind)
	order.PutUint16(body[6:8], flags)
	order.PutUint32(body[8:12], 1)
	body[header] = unix.AF_INET
	body[header+1] = byte(prefix.Bits())
	if prefix.Addr().IsLinkLocalUnicast() {
		body[header+3] = unix.RT_SCOPE_LINK
	}
	order.PutUint32(body[header+4:attribute], uint32(index))
	ip := prefix.Addr().As4()
	for i, t := range []uint16{unix.IFA_LOCAL, unix.IFA_ADDRESS} {
		off := attribute + i*8
		order.PutUint16(body[off:off+2], 8)
		order.PutUint16(body[off+2:off+4], t)
		copy(body[off+4:off+8], ip[:])
	}
	if err = unix.Sendto(fd, body[:], 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return err
	}
	var buf [4096]byte
	n, from, err := unix.Recvfrom(fd, buf[:], 0)
	if err != nil {
		return err
	}
	kernel, ok := from.(*unix.SockaddrNetlink)
	if !ok || kernel.Pid != 0 {
		return errors.New("无法验证内核地址回执")
	}
	msgs, err := syscall.ParseNetlinkMessage(buf[:n])
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if m.Header.Seq != 1 || m.Header.Type != unix.NLMSG_ERROR || len(m.Data) < 4 {
			continue
		}
		code := int32(order.Uint32(m.Data[:4]))
		if code == 0 || (!add && (code == -int32(unix.EADDRNOTAVAIL) || code == -int32(unix.ENODEV))) {
			return nil
		}
		return syscall.Errno(-code)
	}
	return errors.New("内核未确认地址变更")
}
