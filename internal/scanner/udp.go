package scanner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"net"
	"strconv"
	"syscall"
	"time"
)

type snmpHeader struct {
	ID, Max int
	Flags   []byte
	Model   int
}
type snmpSecurity struct {
	Engine              []byte
	Boots, Time         int
	User, Auth, Privacy []byte
}
type snmpMessage struct {
	Version  int
	Header   snmpHeader
	Security []byte
	Data     asn1.RawValue
}
type pdu struct {
	ID, Status, Index int
	Bindings          []asn1.RawValue
}
type scoped struct {
	Engine, Name []byte
	PDU          asn1.RawValue
}

func snmpRequest(id int) ([]byte, error) {
	security, e := asn1.Marshal(snmpSecurity{})
	if e != nil {
		return nil, e
	}
	req, e := asn1.MarshalWithParams(pdu{ID: id, Bindings: []asn1.RawValue{}}, "tag:0")
	if e != nil {
		return nil, e
	}
	scope, e := asn1.Marshal(scoped{PDU: asn1.RawValue{FullBytes: req}})
	if e != nil {
		return nil, e
	}
	return asn1.Marshal(snmpMessage{3, snmpHeader{id, 65507, []byte{4}, 3}, security, asn1.RawValue{FullBytes: scope}})
}
func udpPayload(port int) ([]byte, func([]byte) bool, error) {
	var token [8]byte
	if _, e := rand.Read(token[:]); e != nil {
		return nil, nil, e
	}
	switch port {
	case 53:
		// A root NS question without recursion does not forward a client hostname.
		q := []byte{token[0], token[1], 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1}
		return q, func(b []byte) bool { return len(b) >= 12 && bytes.Equal(q[:2], b[:2]) && b[2]&0x80 != 0 }, nil
	case 123:
		q := make([]byte, 48)
		q[0] = 0x23
		now := time.Now()
		binary.BigEndian.PutUint32(q[40:44], uint32(now.Unix()+2208988800))
		binary.BigEndian.PutUint32(q[44:], uint32(uint64(now.Nanosecond())<<32/1000000000))
		return q, func(b []byte) bool { return len(b) >= 48 && b[0]&7 == 4 && bytes.Equal(b[24:32], q[40:]) }, nil
	case 161:
		id := int(binary.BigEndian.Uint32(token[:4]) & 0x7fffffff)
		q, e := snmpRequest(id)
		return q, func(b []byte) bool {
			var m snmpMessage
			rest, e := asn1.Unmarshal(b, &m)
			if e != nil || len(rest) > 0 || m.Version != 3 || m.Header.ID != id || m.Header.Model != 3 {
				return false
			}
			var scope scoped
			rest, e = asn1.Unmarshal(m.Data.FullBytes, &scope)
			return e == nil && len(rest) == 0 && scope.PDU.Class == 2 && (scope.PDU.Tag == 8 || scope.PDU.Tag == 2)
		}, e
	case 500:
		// Transport check only. No IKE SA or credentials are created.
		return []byte{0}, func(b []byte) bool {
			return len(b) >= 28 && binary.BigEndian.Uint32(b[24:28]) == uint32(len(b)) && (b[17]>>4 == 1 || b[17]>>4 == 2)
		}, nil
	}
	return nil, nil, errors.New("未知 UDP 服务")
}
func checkUDP(ctx context.Context, ip string, port int, timeout time.Duration) Service {
	return udpEndpoint(ctx, net.JoinHostPort(ip, strconv.Itoa(port)), port, timeout)
}
func udpEndpoint(ctx context.Context, addr string, port int, timeout time.Duration) Service {
	names := map[int]string{53: "dns", 123: "ntp", 161: "snmp", 500: "ike"}
	s := Service{Port: port, Protocol: "udp", Name: names[port], State: "unknown", Reason: "UDP 核验未完成"}
	c, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	q, match, e := udpPayload(port)
	if e != nil {
		return s
	}
	cn, e := new(net.Dialer).DialContext(c, "udp", addr)
	if e == nil {
		defer cn.Close()
		end, _ := c.Deadline()
		cn.SetDeadline(end)
		finished := make(chan struct{})
		stop := context.AfterFunc(c, func() { defer close(finished); cn.SetDeadline(time.Now()) })
		defer func() {
			if !stop() {
				<-finished
			}
		}()
		if _, e = cn.Write(q); e == nil {
			var buf [4096]byte
			var n int
			n, e = cn.Read(buf[:])
			if e == nil {
				if match(buf[:n]) {
					s.State = "open"
					s.Reason = "收到匹配的协议答复"
				} else {
					s.State = "open"
					s.Reason = "收到来自指定 UDP 端口的答复，协议待核实"
					s.Name = "udp"
				}
				return s
			}
		}
	}
	var ne net.Error
	switch {
	case refused(e) || errors.Is(e, syscall.Errno(10054)):
		s.State = "closed"
		s.Reason = "系统报告目标端口不可达"
	case errors.As(e, &ne) && ne.Timeout():
		s.State = "open|filtered"
		s.Reason = "无 UDP 答复，开放与过滤均有可能"
	}
	return s
}
