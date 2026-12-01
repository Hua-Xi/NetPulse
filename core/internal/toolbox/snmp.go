package toolbox

import (
	"context"
	"crypto/rand"
	"encoding/asn1"
	"errors"
	"math/big"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// SNMPv3 engine discovery requires no community or user credentials.
type snmpHeader struct {
	ID, MaxSize int
	Flags       []byte
	Model       int
}
type snmpPacket struct {
	Version  int
	Header   snmpHeader
	Security []byte
	Data     asn1.RawValue
}
type usm struct {
	Engine           []byte
	Boots, Clock     int
	User, Auth, Priv []byte
}
type scoped struct {
	Engine, Context []byte
	PDU             asn1.RawValue
}

func rawDER(value any) (asn1.RawValue, error) {
	b, err := asn1.Marshal(value)
	if err != nil {
		return asn1.RawValue{}, err
	}
	var raw asn1.RawValue
	_, err = asn1.Unmarshal(b, &raw)
	return raw, err
}
func discoveryPacket(id int) ([]byte, error) {
	security, e := asn1.Marshal(usm{})
	if e != nil {
		return nil, e
	}
	pdu, e := rawDER(struct {
		Request, Status, Index int
		Bindings               []asn1.RawValue
	}{id, 0, 0, nil})
	if e != nil {
		return nil, e
	}
	pdu.FullBytes = nil
	pdu.Class = asn1.ClassContextSpecific
	pdu.Tag = 0
	data, e := rawDER(scoped{PDU: pdu})
	if e != nil {
		return nil, e
	}
	return asn1.Marshal(snmpPacket{3, snmpHeader{id, 1500, []byte{4}, 3}, security, data})
}
func engineResponse(b []byte, id int) bool {
	var m snmpPacket
	tail, err := asn1.Unmarshal(b, &m)
	if err != nil || len(tail) != 0 || m.Version != 3 || m.Header.ID != id || m.Header.Model != 3 {
		return false
	}
	var auth usm
	rest, err := asn1.Unmarshal(m.Security, &auth)
	if err != nil || len(rest) != 0 || len(auth.Engine) < 5 {
		return false
	}
	var data scoped
	rest, err = asn1.Unmarshal(m.Data.FullBytes, &data)
	return err == nil && len(rest) == 0 && data.PDU.Class == asn1.ClassContextSpecific && (data.PDU.Tag == 8 || data.PDU.Tag == 2)
}
func snmpPort(ctx context.Context, src, peer netip.Addr) string {
	unknown := "未确认。设备可能仅启用 SNMPv1/v2c、过滤 UDP 或未回应。"
	id, e := rand.Int(rand.Reader, big.NewInt(1<<30))
	if e != nil {
		return unknown
	}
	raw, e := discoveryPacket(int(id.Int64()))
	if e != nil {
		return unknown
	}
	d := net.Dialer{LocalAddr: &net.UDPAddr{IP: net.IP(src.AsSlice())}, Timeout: 650 * time.Millisecond}
	c, e := d.DialContext(ctx, "udp4", net.JoinHostPort(peer.String(), "161"))
	if e != nil {
		return unknown
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(650 * time.Millisecond))
	if _, e = c.Write(raw); e != nil {
		return unknown
	}
	var buf [4096]byte
	n, e := c.Read(buf[:])
	if errors.Is(e, syscall.ECONNREFUSED) {
		return "拒绝连接（ICMP 端口不可达）"
	}
	if e == nil && engineResponse(buf[:n], int(id.Int64())) {
		return "收到 SNMPv3 引擎发现响应"
	}
	return unknown
}
