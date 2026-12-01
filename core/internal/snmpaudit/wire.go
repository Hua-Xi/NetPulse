// Package snmpaudit reads switch counters with bounded SNMPv1 and SNMPv2c requests.
// Its only write operation cycles one explicitly selected RFC 3621 PSE port.
package snmpaudit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"math/big"
	"net"
	"strconv"
	"strings"
	"time"
)

type atom struct {
	tag byte
	b   []byte
	at  time.Time
}

func (v atom) number() (uint64, bool) {
	if v.tag != 2 && v.tag != 0x41 && v.tag != 0x42 && v.tag != 0x43 && v.tag != 0x46 {
		return 0, false
	}
	b := v.b
	if len(b) == 9 && b[0] == 0 {
		b = b[1:]
	}
	if len(b) == 0 || len(b) > 8 || v.tag == 2 && b[0]&128 != 0 {
		return 0, false
	}
	var n uint64
	for _, x := range b {
		n = n<<8 | uint64(x)
	}
	return n, true
}
func (v atom) signed() (int64, bool) {
	if v.tag != 2 || len(v.b) == 0 || len(v.b) > 8 {
		return 0, false
	}
	n := int64(int8(v.b[0]))
	for _, b := range v.b[1:] {
		n = n<<8 | int64(b)
	}
	return n, true
}
func (v atom) text() string {
	if v.tag != 4 {
		return ""
	}
	return strings.ToValidUTF8(string(v.b[:min(len(v.b), 200)]), "�")
}

var tooBig = errors.New("交换机限制 SNMP 应答大小")
var denied = errors.New("设备未开放该 MIB 或拒绝当前权限")
var invalid = errors.New("交换机返回的 SNMP 报文无效")

type stream []byte

func (s *stream) take() (atom, error) {
	p := *s
	if len(p) < 2 {
		return atom{}, invalid
	}
	i, n := 2, int(p[1])
	if n >= 128 {
		k := n & 127
		if k == 0 || k > 3 || len(p) < 2+k {
			return atom{}, invalid
		}
		n = 0
		for ; i < 2+k; i++ {
			n = n<<8 | int(p[i])
		}
	}
	if n > len(p)-i {
		return atom{}, invalid
	}
	*s = p[i+n:]
	return atom{tag: p[0], b: p[i : i+n]}, nil
}
func (s *stream) next(tag byte) (stream, error) {
	a, e := s.take()
	if e != nil || a.tag != tag {
		return nil, invalid
	}
	return a.b, nil
}
func tlv(tag byte, p []byte) []byte {
	h := []byte{tag}
	switch {
	case len(p) < 128:
		h = append(h, byte(len(p)))
	case len(p) < 256:
		h = append(h, 129, byte(len(p)))
	default:
		h = append(h, 130, byte(len(p)>>8), byte(len(p)))
	}
	return append(h, p...)
}
func sequence(tag byte, fields ...[]byte) []byte { return tlv(tag, bytes.Join(fields, nil)) }
func integer(n int) []byte                       { b, _ := asn1.Marshal(n); return b }
func oidBytes(s string) []byte {
	var o asn1.ObjectIdentifier
	for _, p := range strings.Split(s, ".") {
		v, _ := strconv.Atoi(p)
		o = append(o, v)
	}
	b, _ := asn1.Marshal(o)
	return b
}
func oidString(b []byte) (string, error) {
	var o asn1.ObjectIdentifier
	_, e := asn1.Unmarshal(tlv(6, b), &o)
	return o.String(), e
}
func protocol(versions []string) (int, error) {
	if len(versions) == 0 || len(versions) == 1 && versions[0] == "2c" {
		return 1, nil
	}
	if len(versions) == 1 && versions[0] == "1" {
		return 0, nil
	}
	return 0, errors.New("请选择 SNMPv1 或 SNMPv2c")
}

func envelope(version int, tag byte, id int, key []byte, third int, oid string, value []byte) []byte {
	return sequence(48, integer(version), tlv(4, key), sequence(tag, integer(id), integer(0), integer(third), sequence(48, sequence(48, oidBytes(oid), value))))
}

type binding struct {
	name  string
	value atom
}

func response(data, key []byte, id int, version int) ([]binding, error) {
	top := stream(data)
	m, e := top.next(48)
	if e != nil || len(top) != 0 {
		return nil, invalid
	}
	v, e := m.next(2)
	if e != nil || !bytes.Equal(v, []byte{byte(version)}) {
		return nil, invalid
	}
	comm, e := m.next(4)
	if e != nil || !bytes.Equal(comm, key) {
		return nil, invalid
	}
	p, e := m.next(0xa2)
	if e != nil || len(m) != 0 {
		return nil, invalid
	}
	r, e := p.next(2)
	if e != nil || len(r) > 5 || new(big.Int).SetBytes(r).Int64() != int64(id) {
		return nil, invalid
	}
	status, e := p.next(2)
	if e != nil || len(status) != 1 {
		return nil, invalid
	}
	switch status[0] {
	case 0:
	case 1:
		return nil, tooBig
	case 2, 4, 6, 16, 17:
		return nil, denied
	default:
		return nil, errors.New("交换机处理 MIB 请求时返回错误")
	}
	if _, e = p.next(2); e != nil {
		return nil, e
	}
	items, e := p.next(48)
	if e != nil || len(p) != 0 {
		return nil, invalid
	}
	var out []binding
	for len(items) > 0 {
		if len(out) >= 32 {
			return nil, invalid
		}
		row, e := items.next(48)
		if e != nil {
			return nil, e
		}
		b, e := row.next(6)
		if e != nil {
			return nil, e
		}
		name, e := oidString(b)
		if e != nil {
			return nil, invalid
		}
		v, e := row.take()
		if e != nil || len(row) != 0 {
			return nil, invalid
		}
		if v.tag == 4 && len(v.b) > 1024 {
			v.b = v.b[:1024]
		}
		v.b = bytes.Clone(v.b)
		v.at = time.Now()
		out = append(out, binding{name, v})
	}
	return out, nil
}

type client struct {
	conn    net.Conn
	key     []byte
	id      int
	version int
}
type column map[string]atom

func (c *client) walk(ctx context.Context, root string) (column, error) {
	rows := column{}
	cursor := root
	reps := 16
	buf := make([]byte, 65535)
	maxRequests := 256
	if c.version == 0 {
		maxRequests = 4096
	}
	for count := 0; count < maxRequests; count++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		c.id = (c.id + 1) & 0x7fffffff
		c.conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))
		pdu, limit := byte(0xa5), reps
		if c.version == 0 {
			pdu, limit = 0xa1, 0
		} // v1 uses GetNext with exactly one returned row.
		if _, e := c.conn.Write(envelope(c.version, pdu, c.id, c.key, limit, cursor, tlv(5, nil))); e != nil {
			return nil, errors.New("SNMP 只读请求发送失败")
		}
		n, e := c.conn.Read(buf)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("SNMP 未应答，请核对版本、团体名、UDP 161 与设备授权")
		}
		batch, e := response(buf[:n], c.key, c.id, c.version)
		if c.version == 1 && errors.Is(e, tooBig) && reps > 1 {
			reps /= 2
			continue
		}
		if errors.Is(e, denied) {
			return rows, nil
		}
		if e != nil {
			return nil, e
		}
		if len(batch) == 0 {
			return rows, nil
		}
		for _, b := range batch {
			if b.value.tag >= 0x80 || !strings.HasPrefix(b.name, root+".") {
				return rows, nil
			}
			k := strings.TrimPrefix(b.name, root+".")
			if _, ok := rows[k]; ok {
				return nil, invalid
			}
			rows[k] = b.value
			cursor = b.name
		}
	}
	return nil, errors.New("接口或传感器表超过采样上限")
}
func nextID() int {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return int(binary.BigEndian.Uint32(b[:]) & 0x3fffffff)
}
