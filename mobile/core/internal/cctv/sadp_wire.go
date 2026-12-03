// SPDX-License-Identifier: GPL-3.0-only

package cctv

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
	"io"
	"net"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/ipv4"
	"netpulse.mobile/internal/hik400"
)

const (
	wireChallenge       = "getencryptstring"
	wireGetCode         = "getcode"
	wireGetQR           = "GetQRcodes"
	wireQuestions       = "getsecurityquestion"
	wirePacketMax       = 32 * 1024
	wireRetryAfter      = 1200 * time.Millisecond
	sadpWriteRetryAfter = 2 * time.Second
	sadpWriteWait       = 7 * time.Second
)

// SADPWireResult contains the device's opaque request, not a reset authorization.
// A valid request is still usable if this firmware does not report question status.
type SADPWireResult struct {
	Challenge        string       `json:"challenge,omitempty"`
	RequestType      string       `json:"requestType,omitempty"`
	QRText           string       `json:"qrText"`
	QuestionsKnown   bool         `json:"questionsKnown"`
	EnabledQuestions []int        `json:"enabledQuestions"`
	QuestionError    string       `json:"questionError,omitempty"`
	XML400           *SADP400File `json:"xml400,omitempty"`
	XML400Error      string       `json:"xml400Error,omitempty"`
}

func wireMAC(s string) string {
	mac, err := net.ParseMAC(strings.TrimSpace(s))
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || bytes.Equal(mac, []byte{0, 0, 0, 0, 0, 0}) {
		return ""
	}
	return strings.ReplaceAll(mac.String(), ":", "-")
}

func newWireUUID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", id[:4], id[4:6], id[6:8], id[8:10], id[10:]), nil
}

type wireQRField struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
}

type wireReply struct {
	XMLName          xml.Name      `xml:"ProbeMatch"`
	UUID             string        `xml:"Uuid"`
	MAC              string        `xml:"MAC"`
	Result           string        `xml:"Result"`
	ErrorCode        string        `xml:"ErrorCode"`
	ErrorDescription string        `xml:"ErrorDescription"`
	Text             string        `xml:"EncryptString"`
	Type             string        `xml:"Types"`
	Code             string        `xml:"Code"`
	Model            string        `xml:"DeviceDescription"`
	Activated        string        `xml:"Activated"`
	Serial           string        `xml:"DeviceSN"`
	QRFields         []wireQRField `xml:",any"`
	Questions        *struct {
		Items []struct {
			ID   int    `xml:"ID"`
			Mark string `xml:"mark"`
		} `xml:"Question"`
	} `xml:"QuestionList"`
}

// SADPRejection carries a stable machine-readable category and a local explanation.
type SADPRejection struct {
	Reason string
	detail string
}

func (e *SADPRejection) Error() string { return "设备明确拒绝：" + e.detail }
func (e *SADPRejection) Unwrap() error { return ErrSADPReceiptRejected }

// Decode only known vendor tokens. Unknown results remain unconfirmed.
func (r wireReply) rejection() error {
	generic := ""
	for _, field := range []string{r.ErrorCode, r.ErrorDescription, r.Result} {
		value := strings.ToLower(strings.TrimSpace(field))
		switch value {
		case "riskpassword":
			return &SADPRejection{"rejected_weak_password", "密码强度不足。请使用 8–16 字节，并组合大小写字母、数字、符号中的至少三种。"}
		case "invalidcode", "codeerror", "expired":
			return &SADPRejection{"rejected_code", "安全码或回执无效或已过期，请重新获取二维码并申请新的安全码。"}
		case "locked", "devicelocked":
			return &SADPRejection{"locked", "设备尝试次数过多，已暂时锁定，请等待设备解锁。"}
		case "failed", "failure", "denied", "refused", "forbidden", "rejected":
			generic = value
		}
	}
	if generic != "" {
		return &SADPRejection{"rejected", "请确认新密码强度，以及安全码或回执的有效期和设备归属（" + generic + "）。"}
	}
	return nil
}

func decodeWireReply(raw []byte) (wireReply, bool) {
	var reply wireReply
	if len(raw) == 0 || len(raw) > wirePacketMax {
		return reply, false
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	dec := xml.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&reply); err != nil {
		return wireReply{}, false
	}
	// Decoder.Decode accepts a second top-level element. Only a complete single
	// ProbeMatch is a reply; trailing whitespace on camera firmware is common.
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return reply, true
		}
		space, ok := tok.(xml.CharData)
		if err != nil || !ok || len(bytes.TrimSpace(space)) != 0 {
			return wireReply{}, false
		}
	}
}

var errWireChallengeDenied = errors.New("设备未同意返回找回申请，请核对设备状态或使用海康官方工具")

func (r wireReply) challenge() (string, error) {
	return r.requestText(wireChallenge)
}

func (r wireReply) requestText(command string) (string, error) {
	result := strings.ToLower(strings.TrimSpace(r.Result))
	if result != "success" && (result != "" || command == wireChallenge) {
		return "", errWireChallengeDenied
	}
	text := r.Text
	switch command {
	case wireGetCode:
		text = r.Code
	case wireGetQR:
		text = ""
		for _, f := range r.QRFields {
			switch strings.ToLower(f.XMLName.Local) {
			case "qrcode", "qrcodes":
				if text != "" && text != f.Text {
					return "", errors.New("设备返回了多份不同二维码，请在海康工具核对")
				}
				text = f.Text
			}
		}
	}
	if err := hik400.ValidateChallenge(text); err != nil {
		return "", fmt.Errorf("%w：%v", errWireChallengeDenied, err)
	}
	return text, nil
}

func (r wireReply) enabledIDs() ([]int, error) {
	if r.Result != "" && !strings.EqualFold(strings.TrimSpace(r.Result), "success") {
		return nil, errors.New("设备拒绝了密保状态查询")
	}
	if r.Questions == nil {
		return nil, errors.New("设备回包缺少密保状态")
	}
	marks := make(map[int]bool)
	for _, q := range r.Questions.Items {
		value := strings.ToLower(strings.TrimSpace(q.Mark))
		if q.ID < 1 || q.ID > 15 || (value != "true" && value != "false") {
			return nil, errors.New("设备回报的密保题号或启用状态无效")
		}
		enabled := value == "true"
		if old, ok := marks[q.ID]; ok && old != enabled {
			return nil, errors.New("设备回报的密保启用状态不一致")
		}
		marks[q.ID] = enabled
	}
	ids := []int{}
	for id, enabled := range marks {
		if enabled {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

type wireSocket struct {
	*ipv4.PacketConn
	udp *net.UDPConn
}

// Bind a reusable wildcard port before joining so replies addressed to either
// our unicast IPv4 or the multicast group reach the same receiver.
func openWireSocket(nic *net.Interface, group *net.UDPAddr) (*wireSocket, error) {
	listener := net.ListenConfig{Control: wireReuseAddr}
	packet, err := listener.ListenPacket(context.Background(), "udp4",
		(&net.UDPAddr{IP: net.IPv4zero, Port: group.Port}).String())
	if err != nil {
		return nil, err
	}
	conn := packet.(*net.UDPConn)
	port := ipv4.NewPacketConn(conn)
	if err = port.JoinGroup(nic, group); err == nil {
		err = port.SetMulticastInterface(nic)
	}
	if err == nil {
		err = port.SetMulticastTTL(1)
	}
	if err == nil {
		err = wireEnablePacketInfo(conn, port)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &wireSocket{port, conn}, nil
}

// ReadSADPWire queries the selected device. A missing read reply allows
// one retransmission of the same request; password writes never use this path.
func ReadSADPWire(parent context.Context, nic *net.Interface, mac string, source net.IP) (SADPWireResult, error) {
	mac = wireMAC(mac)
	if mac == "" || nic == nil || nic.Index <= 0 {
		return SADPWireResult{}, errors.New("请选择有有效 MAC 的设备及其本机网卡")
	}
	if err := parent.Err(); err != nil {
		return SADPWireResult{}, err
	}
	// Android supplies the local address from LinkProperties when the kernel
	// restricts netlink. Desktop callers can resolve it from the selected NIC.
	if source == nil {
		addrs, err := nic.Addrs()
		if err != nil {
			return SADPWireResult{}, fmt.Errorf("无法读取所选网卡的 IPv4 地址：%w", err)
		}
		for _, addr := range addrs {
			if a, ok := addr.(*net.IPNet); ok && a.IP.To4() != nil && !a.IP.IsUnspecified() {
				source = a.IP
				break
			}
		}
	}
	source = source.To4()
	if source == nil || source.IsUnspecified() || source.IsMulticast() || source.Equal(net.IPv4bcast) {
		return SADPWireResult{}, errors.New("所选网卡没有可用的本机 IPv4 地址")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	group := sadpWireGroup()
	conn, err := openWireSocket(nic, group)
	if err != nil {
		return SADPWireResult{}, fmt.Errorf("所选网卡无法监听 SADP 组播端口 37020：%w", err)
	}
	defer conn.Close()
	return readWireWithFallback(ctx, conn, nic.Index, source, group, mac)
}

// WithRecoveryIdentity fills in QR metadata from the selected discovery row if
// the wire reply only includes the challenge.
func (r SADPWireResult) WithRecoveryIdentity(model, serial string) SADPWireResult {
	if r.QRText == r.Challenge {
		switch r.RequestType {
		case wireChallenge:
			r.QRText = hik400.EncryptStringQR(model, r.Challenge, serial)
		case wireGetCode:
			r.QRText = hik400.GetCodeQR(model, r.Challenge)
		}
	}
	return r
}

func readWireWithFallback(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string) (SADPWireResult, error) {
	primary, cancel := context.WithTimeout(ctx, 3*time.Second)
	first, err := exchangeWire(primary, conn, index, source, group, mac)
	cancel()
	result := first
	for _, command := range []string{wireGetCode, wireGetQR} {
		if err == nil || ctx.Err() != nil || (!errors.Is(err, errWireChallengeDenied) && !errors.Is(err, context.DeadlineExceeded)) {
			break
		}
		attempt, stop := context.WithTimeout(ctx, 3*time.Second)
		result, err = exchangeWireCommands(attempt, conn, index, source, group, mac, []string{command})
		stop()
	}
	result.QuestionsKnown, result.EnabledQuestions, result.QuestionError = first.QuestionsKnown, first.EnabledQuestions, first.QuestionError
	if err == nil && !result.QuestionsKnown && result.QuestionError == "" {
		result.QuestionError = "本轮未取得密保状态"
	}
	return result, err
}

func exchangeWire(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string) (SADPWireResult, error) {
	return exchangeWireCommands(ctx, conn, index, source, group, mac, []string{wireChallenge, wireQuestions})
}

func exchangeWireCommands(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string, commands []string) (SADPWireResult, error) {
	var result SADPWireResult
	deadline, ok := ctx.Deadline()
	if !ok {
		return result, errors.New("SADP 查询缺少截止时间")
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return result, err
	}
	deadlineSet := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()); close(deadlineSet) })
	defer func() {
		if !stop() {
			<-deadlineSet
		}
	}()

	// A reply removes its UUID before another delivery can overwrite the result.
	type query struct {
		command string
		packet  []byte
	}
	pending := make(map[string]query, len(commands))
	control := &ipv4.ControlMessage{Src: source, IfIndex: index}
	for _, command := range commands {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		id, err := newWireUUID()
		if err != nil {
			return result, err
		}
		packet := wireProbe(id, mac, command, "", "")
		if _, err = conn.WriteTo(packet, control, group); err != nil {
			if command != wireQuestions {
				return result, fmt.Errorf("所选网卡未能发送设备申请查询：%w", err)
			}
			result.QuestionError = "所选网卡未能发送密保状态查询"
			break
		}
		pending[id] = query{command, packet}
	}
	retryAt := time.Now().Add(wireRetryAfter)
	retry := retryAt.Before(deadline)
	if retry {
		if err := conn.SetReadDeadline(retryAt); err != nil {
			return result, err
		}
	}
	buf := make([]byte, wirePacketMax+1)
	for len(pending) != 0 {
		if retry && !time.Now().Before(retryAt) && ctx.Err() == nil {
			retry = false
			if err := conn.SetReadDeadline(deadline); err != nil {
				return result, err
			}
			for _, q := range pending {
				if ctx.Err() != nil {
					break
				}
				// Keep waiting for the first packet's reply even if this send fails.
				_, _ = conn.WriteTo(q.packet, control, group)
			}
		}
		if err := ctx.Err(); errors.Is(err, context.Canceled) {
			return SADPWireResult{}, err
		}
		n, _, err := conn.readWire(buf)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return SADPWireResult{}, ctx.Err()
			}
			var netErr net.Error
			if retry && ctx.Err() == nil && errors.As(err, &netErr) && netErr.Timeout() {
				continue
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
				if result.QRText == "" {
					return result, fmt.Errorf("未在期限内收到匹配本轮申请与设备 MAC 的回复，请核对网卡和 VLAN：%w", context.DeadlineExceeded)
				}
				result.QuestionError = "未在期限内收到该设备的密保状态"
				return result, nil
			}
			if result.QRText != "" {
				result.QuestionError = "读取密保状态时网卡连接中断"
				return result, nil
			}
			return result, fmt.Errorf("读取 SADP 回包失败：%w", err)
		}
		// Android bridges can report a different interface index. This read
		// accepts only the matching UUID and MAC.
		reply, valid := decodeWireReply(buf[:n])
		if !valid || wireMAC(reply.MAC) != mac {
			continue
		}
		id := strings.ToUpper(reply.UUID)
		q, ok := pending[id]
		if !ok {
			continue
		}
		delete(pending, id)
		if q.command != wireQuestions {
			result.Challenge, err = reply.requestText(q.command)
			if err != nil {
				return result, err
			}
			result.RequestType = q.command
			result.QRText = result.Challenge
			switch q.command {
			case wireChallenge:
				result.QRText = hik400.EncryptStringQR(reply.Model, result.Challenge, reply.Serial)
			case wireGetCode:
				result.QRText = hik400.GetCodeQR(reply.Model, result.Challenge)
			}
		} else {
			result.EnabledQuestions, err = reply.enabledIDs()
			result.QuestionsKnown = err == nil
			if err != nil {
				result.QuestionError = err.Error()
			}
		}
	}
	return result, nil
}

func sadpWireGroup() *net.UDPAddr {
	return &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 37020}
}

type SADP400File struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

func BuildSADP400File(challenge, serial string) (*SADP400File, error) {
	name, data, err := (Request400{Serial: serial, Challenge: challenge}).document()
	if err != nil {
		return nil, err
	}
	return &SADP400File{Name: name, Data: data}, nil
}

// ValidateSADPWrite checks the input before opening the multicast socket.
func ValidateSADPWrite(operation, password, code string) error {
	if len(password) < 8 || len(password) > 16 || !utf8.ValidString(password) || strings.ContainsFunc(password, unicode.IsControl) {
		return errors.New("密码须为 8–16 字节，且不能包含控制字符")
	}
	switch operation {
	case "activate":
		if code != "" {
			return errors.New("激活设备不需要重置安全码")
		}
	case "reset":
		if err := hik400.ValidateResetCode(code); err != nil {
			return err
		}
	default:
		return errors.New("未知 SADP 写入操作")
	}
	return nil
}

func wireProbe(id, mac, command, password, code string) []byte {
	var packet strings.Builder
	packet.WriteString(`<?xml version="1.0" encoding="utf-8"?><Probe><Uuid>` + id + `</Uuid>`)
	if mac != "" {
		packet.WriteString("<MAC>" + mac + "</MAC>")
	}
	packet.WriteString("<Types>" + command + "</Types>")
	if password != "" {
		packet.WriteString("<Password>" + password + "</Password>")
	}
	if code != "" {
		packet.WriteString("<Code>")
		_ = xml.EscapeText(&packet, []byte(code))
		packet.WriteString("</Code>")
	}
	packet.WriteString("</Probe>")
	return []byte(packet.String())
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

func decodeSADPSession(private *rsa.PrivateKey, encoded string) ([]byte, error) {
	wrapped, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, errors.New("设备返回的 Base64 密钥格式无效，新密码尚未提交")
	}
	if len(wrapped) != private.Size() {
		return nil, fmt.Errorf("设备返回的 Base64 密钥长度异常（解码后 %d 字节，应为 %d 字节），新密码尚未提交", len(wrapped), private.Size())
	}
	session, err := rsa.DecryptPKCS1v15(rand.Reader, private, wrapped)
	if err != nil {
		return nil, errors.New("RSA 解密设备会话密钥失败，新密码尚未提交")
	}
	return session, nil
}

func sadpEncryptedPassword(session []byte, password string) (string, error) {
	if len(session) < aes.BlockSize {
		return "", errors.New("设备返回的会话密钥不足 16 字节，新密码尚未提交")
	}
	if unpadded := bytes.TrimRight(session, "\x00"); len(unpadded) >= aes.BlockSize {
		session = unpadded
	}
	block, err := aes.NewCipher(session[:aes.BlockSize])
	if err != nil {
		return "", err
	}
	var plain [32]byte
	copy(plain[:16], session[:aes.BlockSize])
	copy(plain[16:], password)
	var ciphertext [32]byte
	block.Encrypt(ciphertext[:16], plain[:16])
	block.Encrypt(ciphertext[16:], plain[16:])
	return base64.StdEncoding.EncodeToString(ciphertext[:]), nil
}

// WriteSADPWire performs one explicitly requested reset or activation. An
// entirely silent socket permits one retransmission of the same datagram.
func WriteSADPWire(parent context.Context, nic *net.Interface, mac string, source net.IP,
	operation, password, code string) error {
	if err := ValidateSADPWrite(operation, password, code); err != nil {
		return err
	}
	return writeSADPSession(parent, nic, mac, source, operation, password, code, "", true)
}

func writeSADPSession(parent context.Context, nic *net.Interface, mac string, source net.IP,
	operation, password, code, receiptSerial string, retryWrite bool) error {
	mac = wireMAC(mac)
	source = source.To4()
	if mac == "" || nic == nil || nic.Index <= 0 || source == nil ||
		source.IsUnspecified() || source.IsMulticast() || source.Equal(net.IPv4bcast) {
		return errors.New("请选择有有效 MAC 的设备及其本机 IPv4 网卡")
	}
	ctx, cancel := context.WithTimeout(parent, 16*time.Second)
	defer cancel()
	group := sadpWireGroup()
	conn, err := openWireSocket(nic, group)
	if err != nil {
		return fmt.Errorf("所选网卡无法监听 SADP 端口：%w", err)
	}
	defer conn.Close()
	return exchangeSADPSession(ctx, conn, nic.Index, source, group, mac, operation, password, code, receiptSerial, retryWrite)
}

func exchangeSADPWrite(ctx context.Context, conn *wireSocket, index int, source net.IP,
	group *net.UDPAddr, mac, operation, password, code string) error {
	return exchangeSADPSession(ctx, conn, index, source, group, mac, operation, password, code, "", true)
}

func exchangeSADPSession(ctx context.Context, conn *wireSocket, index int, source net.IP,
	group *net.UDPAddr, mac, operation, password, code, receiptSerial string, retryWrite bool) error {
	if receiptSerial != "" {
		reply, err := wireRoundTrip(ctx, conn, index, source, group, mac, "inquiry", "", "", false)
		if err != nil {
			return fmt.Errorf("未能核对设备序列号，未提交：%w", err)
		}
		if reply.Serial != receiptSerial || (reply.Result != "" && !strings.EqualFold(strings.TrimSpace(reply.Result), "success")) {
			return errors.New("设备回报序列号或状态与所选设备不符，未提交")
		}
	}
	if operation == "activate" {
		reply, err := wireRoundTrip(ctx, conn, index, source, group, mac, "inquiry", "", "", false)
		if err != nil {
			return fmt.Errorf("未能核对设备激活状态：%w", err)
		}
		if strings.EqualFold(strings.TrimSpace(reply.Activated), "true") {
			return errors.New("设备已激活，本次跳过")
		}
		if !strings.EqualFold(strings.TrimSpace(reply.Activated), "false") ||
			(reply.Result != "" && !strings.EqualFold(strings.TrimSpace(reply.Result), "success")) {
			return errors.New("设备激活状态未确认，本次跳过")
		}
	}

	private, err := newSADPExchangeKey(ctx)
	if err != nil {
		return err
	}
	public := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&private.PublicKey))
	keyReply, err := wireRoundTrip(ctx, conn, index, source, group, mac, "exchangecode", "", public, false)
	if err != nil {
		return fmt.Errorf("SADP 密钥交换未完成：%w", err)
	}
	if refused := keyReply.rejection(); refused != nil {
		return fmt.Errorf("密钥交换失败，新密码尚未提交：%w", refused)
	}
	if keyReply.Result != "" && !strings.EqualFold(strings.TrimSpace(keyReply.Result), "success") {
		return errors.New("设备拒绝了 SADP 密钥交换")
	}
	session, err := decodeSADPSession(private, keyReply.Code)
	if err != nil {
		return err
	}
	defer clear(session)
	encrypted, err := sadpEncryptedPassword(session, password)
	if err != nil {
		return err
	}
	reply, err := wireRoundTrip(ctx, conn, index, source, group, mac, operation, encrypted, code, retryWrite)
	if err != nil {
		if errors.Is(err, errSADPNotSent) {
			return err
		}
		var timeout net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
			return fmt.Errorf("%w：超时未收到设备回包。请核对网线、网卡及同一二层网段：%w", ErrSADPReceiptUnconfirmed, err)
		}
		return fmt.Errorf("%w：%w", ErrSADPReceiptUnconfirmed, err)
	}
	if refused := reply.rejection(); refused != nil {
		return refused
	}
	switch strings.ToLower(strings.TrimSpace(reply.Result)) {
	case "success":
		return nil
	case "":
		return fmt.Errorf("%w：设备回包未提供有效的 <Result>", ErrSADPReceiptUnconfirmed)
	default:
		return fmt.Errorf("%w：设备返回 <Result> %q", ErrSADPReceiptUnconfirmed, reply.Result)
	}
}

var errSADPNotSent = errors.New("SADP 请求未发送")

type wireRoundTripSocket interface {
	SetDeadline(time.Time) error
	SetReadDeadline(time.Time) error
	WriteTo([]byte, *ipv4.ControlMessage, net.Addr) (int, error)
	readWire([]byte) (int, int, error)
}

func wireRoundTrip(ctx context.Context, conn wireRoundTripSocket, index int, source net.IP,
	group *net.UDPAddr, mac, command, password, code string, retryWrite bool) (wireReply, error) {
	if err := ctx.Err(); err != nil {
		return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
	}
	id, err := newWireUUID()
	if err != nil {
		return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
	}
	started := time.Now()
	wait := 4 * time.Second
	var retryAfter time.Duration
	isWrite := command == "reset" || command == "activate"
	switch {
	case isWrite:
		wait = sadpWriteWait
		if retryWrite {
			retryAfter = sadpWriteRetryAfter
		}
	case command == "inquiry" || command == "exchangecode":
		retryAfter = wireRetryAfter
	}
	deadline := started.Add(wait)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
	}
	retryAt := started.Add(retryAfter)
	retry := retryAfter > 0 && retryAt.Before(deadline)
	if retry {
		if err := conn.SetReadDeadline(retryAt); err != nil {
			return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
		}
	}
	deadlineSet := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()); close(deadlineSet) })
	defer func() {
		if !stop() {
			<-deadlineSet
		}
	}()

	target := mac
	if command == "inquiry" {
		target = ""
	}
	control := &ipv4.ControlMessage{Src: source, IfIndex: index}
	packet := wireProbe(id, target, command, password, code)
	defer clear(packet)
	if err := ctx.Err(); err != nil {
		return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
	}
	if _, err = conn.WriteTo(packet, control, group); err != nil {
		return wireReply{}, fmt.Errorf("%w：%v", errSADPNotSent, err)
	}
	buf := make([]byte, wirePacketMax+1)
	defer clear(buf)
	var retryErr error
	for {
		n, _, err := conn.readWire(buf)
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
			retry = false
		}
		if err != nil {
			var timeout net.Error
			if !retry || !errors.As(err, &timeout) || !timeout.Timeout() {
				if retryErr != nil {
					err = fmt.Errorf("%w；同一报文补发失败：%w", err, retryErr)
				}
				return wireReply{}, err
			}
			retry = false
			if err := conn.SetReadDeadline(deadline); err != nil {
				return wireReply{}, err
			}
			if err := ctx.Err(); err != nil {
				return wireReply{}, err
			}
			// The first send may succeed even if the retransmission fails.
			_, retryErr = conn.WriteTo(packet, control, group)
			continue
		}
		// A multicast socket may receive its own request. It is not a reply.
		if bytes.Equal(buf[:n], packet) {
			continue
		}
		// Android bridges can report another interface. Match the random UUID
		// and require the reported MAC and command to match when present.
		reply, ok := decodeWireReply(buf[:n])
		if ok && strings.EqualFold(reply.UUID, id) && (strings.TrimSpace(reply.MAC) == "" || wireMAC(reply.MAC) == mac) &&
			(reply.Type == "" || strings.EqualFold(reply.Type, command)) {
			return reply, nil
		}
		if isWrite && retry {
			// A datagram arrived, even if it does not confirm this write.
			// Continue waiting to the original deadline without resending.
			retry = false
			if err := conn.SetReadDeadline(deadline); err != nil {
				return wireReply{}, err
			}
		}
	}
}
