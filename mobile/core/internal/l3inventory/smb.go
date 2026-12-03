// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"unicode/utf16"
)

func smbHeader(command uint16, sequence uint64) []byte {
	b := make([]byte, 64)
	copy(b, "\xfeSMB")
	binary.LittleEndian.PutUint16(b[4:], 64)
	binary.LittleEndian.PutUint16(b[12:], command)
	binary.LittleEndian.PutUint16(b[14:], 1)
	binary.LittleEndian.PutUint64(b[24:], sequence)
	return b
}

func smbPacket(c net.Conn, request []byte) []byte {
	packet := make([]byte, 4+len(request))
	binary.BigEndian.PutUint32(packet, uint32(len(request)))
	copy(packet[4:], request)
	if n, err := c.Write(packet); err != nil || n != len(packet) {
		return nil
	}
	var prefix [4]byte
	if _, err := io.ReadFull(c, prefix[:]); err != nil || prefix[0] != 0 {
		return nil
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n < 64 || n > 65536 {
		return nil
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(c, b); err != nil || !bytes.Equal(b[:4], []byte("\xfeSMB")) ||
		binary.LittleEndian.Uint16(b[4:]) != 64 || !bytes.Equal(b[12:14], request[12:14]) || !bytes.Equal(b[24:32], request[24:32]) {
		return nil
	}
	return b
}

func readSMBIdentity(ctx context.Context, ip, source string) *SMBIdentity {
	dial := deviceDialer(source)
	c, err := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip, "445"))
	if err != nil {
		return nil
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(deadline)
	}

	dialects := []uint16{0x0202, 0x0210, 0x0300, 0x0302}
	body := make([]byte, 36+2*len(dialects))
	binary.LittleEndian.PutUint16(body, 36)
	binary.LittleEndian.PutUint16(body[2:], uint16(len(dialects)))
	binary.LittleEndian.PutUint16(body[4:], 1)
	if _, err := rand.Read(body[12:28]); err != nil {
		return nil
	}
	for i, v := range dialects {
		binary.LittleEndian.PutUint16(body[36+i*2:], v)
	}
	b := smbPacket(c, append(smbHeader(0, 0), body...))
	if len(b) < 128 || binary.LittleEndian.Uint32(b[8:]) != 0 {
		return nil
	}

	// SPNEGO NegTokenInit advertising NTLMSSP and a Type 1 message. No account,
	// credential or Type 3 authentication message is sent on this connection.
	token := []byte{
		0x60, 0x48, 0x06, 0x06, 0x2b, 0x06, 0x01, 0x05, 0x05, 0x02, 0xa0, 0x3e,
		0x30, 0x3c, 0xa0, 0x0e, 0x30, 0x0c, 0x06, 0x0a, 0x2b, 0x06, 0x01, 0x04,
		0x01, 0x82, 0x37, 0x02, 0x02, 0x0a, 0xa2, 0x2a, 0x04, 0x28,
		'N', 'T', 'L', 'M', 'S', 'S', 'P', 0, 1, 0, 0, 0, 0x05, 0x82, 0x88, 0xa2,
		0, 0, 0, 0, 0x28, 0, 0, 0, 0, 0, 0, 0, 0x28, 0, 0, 0, 10, 0, 0, 0, 0, 0, 0, 15,
	}
	body = make([]byte, 24)
	binary.LittleEndian.PutUint16(body, 25)
	body[3] = 1
	binary.LittleEndian.PutUint16(body[12:], 88)
	binary.LittleEndian.PutUint16(body[14:], uint16(len(token)))
	b = smbPacket(c, append(append(smbHeader(1, 1), body...), token...))
	if len(b) < 72 || binary.LittleEndian.Uint32(b[8:]) != 0xc0000016 || binary.LittleEndian.Uint16(b[64:]) != 9 {
		return nil
	}
	offset := int(binary.LittleEndian.Uint16(b[68:]))
	size := int(binary.LittleEndian.Uint16(b[70:]))
	if offset < 72 || offset+size > len(b) {
		return nil
	}
	return parseNTLMChallenge(b[offset : offset+size])
}

func parseNTLMChallenge(security []byte) *SMBIdentity {
	at := bytes.Index(security, []byte("NTLMSSP\x00"))
	if at < 0 {
		return nil
	}
	raw := security[at:]
	if len(raw) < 48 || binary.LittleEndian.Uint32(raw[8:]) != 2 {
		return nil
	}
	size := uint64(binary.LittleEndian.Uint16(raw[40:]))
	offset := uint64(binary.LittleEndian.Uint32(raw[44:]))
	if (size != 0 && offset < 48) || offset+size > uint64(len(raw)) {
		return nil
	}
	out := SMBIdentity{}
	if len(raw) >= 56 && binary.LittleEndian.Uint32(raw[20:])&0x02000000 != 0 {
		out.Version = fmt.Sprintf("%d.%d.%d", raw[48], raw[49], binary.LittleEndian.Uint16(raw[50:]))
	}
	av := raw[offset : offset+size]
	for len(av) >= 4 {
		kind := binary.LittleEndian.Uint16(av)
		length := int(binary.LittleEndian.Uint16(av[2:]))
		av = av[4:]
		if kind == 0 {
			break
		}
		if length > len(av) {
			return nil
		}
		if (kind == 1 || kind == 2 || kind == 3) && length%2 == 0 && length <= 512 {
			chars := make([]uint16, length/2)
			for i := range chars {
				chars[i] = binary.LittleEndian.Uint16(av[2*i:])
			}
			text := deviceText(string(utf16.Decode(chars)))
			switch kind {
			case 1:
				out.Computer = text
			case 2:
				out.Domain = text
			case 3:
				out.DNSHost = text
			}
		}
		av = av[length:]
	}
	if out == (SMBIdentity{}) {
		return nil
	}
	return &out
}
