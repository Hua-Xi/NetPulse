// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/ipv4"
	"netpulse/internal/hik400"
)

// ErrSADPResetUnconfirmed means the write was sent but its outcome is unknown.
// Sending a second write automatically could consume an already used recovery code.
var ErrSADPResetUnconfirmed = errors.New("结果待核对：写入请求已发出，未收到明确回执。请先用新密码核对登录结果，避免重复提交")

var ErrSADPResetRejected = errors.New("设备明确拒绝了写入")

func validateResetSelection(index int, mac, ip, serial, securityCode, password string) error {
	if err := hik400.ValidateResetCode(securityCode); err != nil {
		return err
	}
	return validateResetTarget(index, mac, ip, serial, password)
}

func validateResetTarget(index int, mac, ip, serial, password string) error {
	addr, err := netip.ParseAddr(ip)
	if index <= 0 || wireMAC(mac) == "" || err != nil || !addr.Is4() || !(addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast()) {
		return errors.New("请选择有 IPv4 和 MAC 的海康设备及其网卡")
	}
	if strings.TrimSpace(serial) == "" || checkRequestSerial(serial, serial) != nil {
		return errors.New("请重新发现并选择有完整序列号的设备")
	}
	if len(password) < 8 || len(password) > 16 || !utf8.ValidString(password) || strings.IndexFunc(password, unicode.IsControl) >= 0 {
		return errors.New("新密码须为 8–16 字节，且不得包含控制字符")
	}
	return nil
}

// ResetSADPPassword submits a single device-issued recovery code to the selected
// camera. The device verifies the code. No challenge is renewed during reset.
func ResetSADPPassword(ctx context.Context, index int, mac, ip, serial, securityCode, password string) error {
	return resetSelectedPassword(ctx, index, mac, ip, serial, securityCode, password, false, false, "reset")
}

// ResetActivatedSADPPassword requires a fresh explicit activation state for a batch row.
func ResetActivatedSADPPassword(ctx context.Context, index int, mac, ip, serial, securityCode, password string) error {
	return resetSelectedPassword(ctx, index, mac, ip, serial, securityCode, password, true, false, "reset")
}

func ActivateSADPDevice(ctx context.Context, index int, mac, ip, serial, password string) error {
	return resetSelectedPassword(ctx, index, mac, ip, serial, "", password, false, false, "activate")
}

func resetSelectedPassword(ctx context.Context, index int, mac, ip, serial, securityCode, password string, requireActive, receipt bool, operation string) error {
	if receipt || operation == "activate" {
		if err := validateResetTarget(index, mac, ip, serial, password); err != nil {
			return err
		}
		// Bound the XML-escaped packet before asking the device for an exchange.
		fixture, err := xml.Marshal(sadpResetProbe{UUID: strings.Repeat("0", 36), MAC: wireMAC(mac),
			Command: "reset", Password: strings.Repeat("X", 44), Code: securityCode})
		if err != nil || len(xml.Header)+len(fixture) > sadpDatagramLimit {
			return errors.New("回执无法放入单个 SADP 数据报，未提交")
		}
	} else if err := validateResetSelection(index, mac, ip, serial, securityCode, password); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	nic, err := net.InterfaceByIndex(index)
	if err != nil || nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagMulticast == 0 {
		return errors.New("所选网卡无法进行组播，请重新选择设备所在网卡")
	}
	source, err := wireSource(nic, nil)
	if err != nil {
		return err
	}
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 37020}
	socket, err := openWireSocket(nic, group)
	if err != nil {
		return fmt.Errorf("所选网卡无法监听 SADP 组播端口 37020：%w", err)
	}
	defer socket.Close()
	return exchangeSelectedSADPWrite(ctx, socket, index, source, group, wireMAC(mac), net.ParseIP(ip), serial, securityCode, password, requireActive, operation)
}

type sadpResetProbe struct {
	XMLName  xml.Name `xml:"Probe"`
	UUID     string   `xml:"Uuid"`
	MAC      string   `xml:"MAC,omitempty"`
	Command  string   `xml:"Types"`
	Password string   `xml:"Password,omitempty"`
	Code     string   `xml:"Code,omitempty"`
}

type resetPeer struct {
	conn  *wireSocket
	index int
	src   net.IP
	group *net.UDPAddr
	mac   string
	ip    net.IP
}

// roundTrip sends once and skips other requests' unicast/multicast replies.
// sent tracks whether the packet was accepted by the socket, independently of
// receiving a result.
func (p resetPeer) roundTrip(ctx context.Context, q sadpResetProbe) (wireReply, bool, error) {
	var reply wireReply
	id, err := newWireUUID()
	if err != nil {
		return reply, false, err
	}
	q.UUID = id
	body, err := xml.Marshal(q)
	if err != nil {
		return reply, false, err
	}
	defer clear(body)
	packet := append([]byte(`<?xml version="1.0" encoding="utf-8"?>`), body...)
	defer clear(packet)
	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := p.conn.SetDeadline(deadline); err != nil {
		return reply, false, err
	}
	stop := context.AfterFunc(ctx, func() { p.conn.SetDeadline(time.Now()) })
	defer stop()
	if err := ctx.Err(); err != nil {
		return reply, false, err
	}
	if _, err = p.conn.WriteTo(packet, &ipv4.ControlMessage{Src: p.src, IfIndex: p.index}, p.group); err != nil {
		return reply, false, errors.New("无法通过所选网卡发送 SADP 请求")
	}
	buf := make([]byte, wirePacketMax+1)
	defer clear(buf)
	for {
		if err := ctx.Err(); err != nil {
			return reply, true, err
		}
		n, index, peer, err := p.conn.readWire(buf)
		if err != nil {
			if ctx.Err() != nil {
				return reply, true, ctx.Err()
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return reply, true, fmt.Errorf("等待设备回执超时，请核对网线、网卡及同一二层网段：%w", context.DeadlineExceeded)
			}
			return reply, true, errors.New("接收设备回执时网卡连接中断")
		}
		if index != p.index || !p.ip.Equal(peer) {
			continue
		}
		r, ok := decodeWireReply(buf[:n])
		if ok && strings.EqualFold(r.UUID, id) && (strings.TrimSpace(r.MAC) == "" || wireMAC(r.MAC) == p.mac) && (r.IP == "" || p.ip.Equal(net.ParseIP(r.IP))) {
			return r, true, nil
		}
	}
}

func exchangeSADPReset(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string, peer net.IP, serial, securityCode, password string, requireActive bool) error {
	return exchangeSelectedSADPWrite(ctx, conn, index, source, group, mac, peer, serial, securityCode, password, requireActive, "reset")
}

func exchangeSelectedSADPWrite(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string, peer net.IP, serial, securityCode, password string, requireActive bool, operation string) error {
	device := resetPeer{conn: conn, index: index, src: source, group: group, mac: mac, ip: peer}
	inquiry, _, err := device.roundTrip(ctx, sadpResetProbe{Command: "inquiry"})
	if err != nil {
		return err
	}
	if inquiry.Result != "" && !strings.EqualFold(strings.TrimSpace(inquiry.Result), "success") {
		return errors.New("设备未确认发现请求，请重新发现并核对所选设备")
	}
	if err := checkRequestSerial(inquiry.Serial, serial); err != nil {
		return err
	}

	if requireActive && !strings.EqualFold(strings.TrimSpace(inquiry.Activated), "true") {
		return errors.New("已跳过：设备本轮没有明确报告已激活，请重新扫描核对")
	}

	if operation == "activate" && !strings.EqualFold(strings.TrimSpace(inquiry.Activated), "false") {
		return errors.New("已跳过：本轮应答显示已激活或未明确报告未激活")
	}

	privateKey, err := newSADPExchangeKey(ctx)
	if err != nil {
		return err
	}
	publicCode := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&privateKey.PublicKey))
	exchange, _, err := device.roundTrip(ctx, sadpResetProbe{MAC: mac, Command: "exchangecode", Code: publicCode})
	if err != nil {
		return err
	}
	if refused := exchange.rejection(); refused != nil {
		return fmt.Errorf("密钥交换失败，新密码尚未提交：%w", refused)
	}
	if !strings.EqualFold(strings.TrimSpace(exchange.Result), "success") {
		return errors.New("设备未确认密钥交换，新密码尚未提交")
	}
	encryptedPassword, err := sadpEncryptedPassword(privateKey, exchange.Code, password)
	if err != nil {
		return err
	}

	response, sent, err := device.roundTrip(ctx, sadpResetProbe{MAC: mac, Command: operation, Password: encryptedPassword, Code: securityCode})
	if err != nil {
		if sent {
			return fmt.Errorf("%w（%w）", ErrSADPResetUnconfirmed, err)
		}
		return err
	}
	if refused := response.rejection(); refused != nil {
		return refused
	}
	switch strings.ToLower(strings.TrimSpace(response.Result)) {
	case "success":
		return nil
	default:
		return ErrSADPResetUnconfirmed
	}
}

// SADP exchanges require a full-width RSA-1024 modulus.
func newSADPExchangeKey(ctx context.Context) (*rsa.PrivateKey, error) {
	const bits = 1024
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		private, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			return nil, errors.New("无法生成本轮 SADP 临时 RSA 密钥")
		}
		if private.N.BitLen() == bits {
			return private, nil
		}
	}
}

// sadpEncryptedPassword is specific to the camera recovery wire format.
func sadpEncryptedPassword(priv *rsa.PrivateKey, encoded, password string) (string, error) {
	wrapped, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", errors.New("设备返回的 Base64 密钥格式无效，新密码尚未提交")
	}
	if len(wrapped) != priv.Size() {
		return "", fmt.Errorf("设备返回的 Base64 密钥长度异常（解码后 %d 字节，应为 %d 字节），新密码尚未提交", len(wrapped), priv.Size())
	}
	secret, err := rsa.DecryptPKCS1v15(rand.Reader, priv, wrapped)
	defer clear(secret)
	if err != nil {
		return "", errors.New("RSA 解密设备会话密钥失败，新密码尚未提交")
	}
	if len(secret) < aes.BlockSize {
		return "", errors.New("设备返回的会话密钥不足 16 字节，新密码尚未提交")
	}
	if unpadded := bytes.TrimRight(secret, "\x00"); len(unpadded) >= aes.BlockSize {
		secret = unpadded
	}
	key := secret[:aes.BlockSize]
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	var data [2 * aes.BlockSize]byte
	defer clear(data[:])
	copy(data[:aes.BlockSize], key)
	copy(data[aes.BlockSize:], password)
	block.Encrypt(data[:aes.BlockSize], data[:aes.BlockSize])
	block.Encrypt(data[aes.BlockSize:], data[aes.BlockSize:])
	return base64.StdEncoding.EncodeToString(data[:]), nil
}
