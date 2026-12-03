// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"encoding/binary"
	"errors"
	"net"
	"syscall"
	"unsafe"

	"golang.org/x/net/ipv4"
	"golang.org/x/sys/windows"
)

func wireReuseAddr(_, _ string, raw syscall.RawConn) error {
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_REUSEADDR, 1)
	}); err != nil {
		return err
	}
	return sockErr
}

// x/net/ipv4 does not implement Windows IP_PKTINFO. Enable it on the socket
// and let net.UDPConn.ReadMsgUDP receive the Winsock control message.
func wireEnablePacketInfo(conn *net.UDPConn, _ *ipv4.PacketConn) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var sockErr error
	err = raw.Control(func(handle uintptr) {
		sockErr = windows.SetsockoptInt(windows.Handle(handle), windows.IPPROTO_IP, windows.IP_PKTINFO, 1)
	})
	if err != nil {
		return err
	}
	return sockErr
}

// WSACMSGHDR is a SIZE_T followed by two native ints. IN_PKTINFO is an IPv4
// address followed by a native ULONG interface index. Decode using byte slices
// so that the control buffer need not be aligned for a struct pointer.
type wireWSACmsgHeader struct {
	length uintptr
	level  int32
	kind   int32
}

type wireINPktinfo struct {
	addr  [4]byte
	index uint32
}

const (
	wireWord = int(unsafe.Sizeof(uintptr(0)))
	wireHdr  = wireWord + 8
	wireInfo = 8
)

var (
	_ [wireHdr - int(unsafe.Sizeof(wireWSACmsgHeader{}))]byte
	_ [int(unsafe.Sizeof(wireWSACmsgHeader{})) - wireHdr]byte
	_ [wireInfo - int(unsafe.Sizeof(wireINPktinfo{}))]byte
	_ [int(unsafe.Sizeof(wireINPktinfo{})) - wireInfo]byte
)

func wireWindowsIndex(oob []byte) int {
	for len(oob) >= wireHdr {
		size := uint64(binary.LittleEndian.Uint32(oob))
		if wireWord == 8 {
			size = binary.LittleEndian.Uint64(oob)
		}
		if size < uint64(wireHdr) || size > uint64(len(oob)) {
			return 0
		}
		level := binary.LittleEndian.Uint32(oob[wireWord:])
		kind := binary.LittleEndian.Uint32(oob[wireWord+4:])
		if level == windows.IPPROTO_IP && kind == windows.IP_PKTINFO && size >= uint64(wireHdr+wireInfo) {
			return int(binary.LittleEndian.Uint32(oob[wireHdr+4:]))
		}
		step := (int(size) + wireWord - 1) &^ (wireWord - 1)
		if step > len(oob) {
			return 0
		}
		oob = oob[step:]
	}
	return 0
}

func (s *wireSocket) readWire(buf []byte) (int, int, net.IP, error) {
	var oob [128]byte
	n, oobn, flags, peer, err := s.udp.ReadMsgUDP(buf, oob[:])
	if errors.Is(err, windows.WSAEMSGSIZE) || flags&(windows.MSG_CTRUNC|windows.MSG_TRUNC) != 0 {
		// A truncated datagram or interface record cannot identify this reply.
		return 0, 0, nil, nil
	}
	if err != nil {
		return 0, 0, nil, err
	}
	return n, wireWindowsIndex(oob[:oobn]), peer.IP, nil
}
