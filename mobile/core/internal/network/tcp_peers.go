// SPDX-License-Identifier: GPL-3.0-only
package network

import (
	"bufio"
	"encoding/binary"
	"io"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type TCPPeer struct {
	Source, Address string
	Port            int
}

func EstablishedTCPPeers() ([]TCPPeer, error) {
	file, err := os.Open("/proc/net/tcp")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return parseTCPPeers(io.LimitReader(file, 2<<20))
}

func parseTCPPeers(reader io.Reader) ([]TCPPeer, error) {
	var peers []TCPPeer
	lines := bufio.NewScanner(reader)
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 4 || fields[3] != "01" {
			continue
		}
		local, _, ok := tcpAddress(fields[1])
		remote, port, valid := tcpAddress(fields[2])
		if ok && valid {
			peers = append(peers, TCPPeer{local, remote, port})
		}
		if len(peers) >= 8192 {
			break
		}
	}
	return peers, lines.Err()
}

func tcpAddress(raw string) (string, int, bool) {
	host, port, ok := strings.Cut(raw, ":")
	if !ok || len(host) != 8 || len(port) != 4 {
		return "", 0, false
	}
	v, err := strconv.ParseUint(host, 16, 32)
	n, numErr := strconv.ParseUint(port, 16, 16)
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	return netip.AddrFrom4(b).String(), int(n), err == nil && numErr == nil
}
