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
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/ipv4"
)

const (
	wireChallenge = "getencryptstring"
	wireQuestions = "getsecurityquestion"
	wirePacketMax = 32 * 1024
)

// SADPWireResult contains the device's opaque request, not a reset authorization.
// A valid request is still usable if this firmware does not report question status.
type SADPWireResult struct {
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

type wireReply struct {
	XMLName   xml.Name `xml:"ProbeMatch"`
	UUID      string   `xml:"Uuid"`
	MAC       string   `xml:"MAC"`
	Result    string   `xml:"Result"`
	Text      string   `xml:"EncryptString"`
	Type      string   `xml:"Types"`
	Code      string   `xml:"Code"`
	Activated string   `xml:"Activated"`
	Questions *struct {
		Items []struct {
			ID   int    `xml:"ID"`
			Mark string `xml:"mark"`
		} `xml:"Question"`
	} `xml:"QuestionList"`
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

func (r wireReply) challenge() (string, error) {
	if !strings.EqualFold(strings.TrimSpace(r.Result), "success") {
		return "", errors.New("设备未同意返回找回申请，请核对设备状态或使用海康官方工具")
	}
	if len(r.Text) < 64 || len(r.Text) > 2048 || strings.ContainsAny(r.Text, "\r\n") {
		return "", errors.New("设备返回的 EncryptString 须为 64–2048 字节的单行 Base64 申请串")
	}
	if _, err := base64.StdEncoding.DecodeString(r.Text); err != nil {
		if _, err = base64.RawStdEncoding.DecodeString(r.Text); err != nil {
			return "", errors.New("设备返回的 EncryptString 不是有效的 Base64 申请串")
		}
	}
	return r.Text, nil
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

// Passing the multicast address to ListenUDP creates a reusable wildcard port
// for both unicast and multicast. JoinGroup uses the interface index on Linux
// and Android, including when the handset restricts Go's netlink address lookup.
func openWireSocket(nic *net.Interface, group *net.UDPAddr) (*wireSocket, error) {
	conn, err := net.ListenUDP("udp4", group)
	if err != nil {
		return nil, err
	}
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

// ReadSADPWire queries just the selected device on the specified LAN. Each
// command is sent once: reissuing an opaque request can invalidate a prior one.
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
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	group := sadpWireGroup()
	conn, err := openWireSocket(nic, group)
	if err != nil {
		return SADPWireResult{}, fmt.Errorf("所选网卡无法监听 SADP 组播端口 37020：%w", err)
	}
	defer conn.Close()
	return exchangeWire(ctx, conn, nic.Index, source, group, mac)
}

func exchangeWire(ctx context.Context, conn *wireSocket, index int, source net.IP, group *net.UDPAddr, mac string) (SADPWireResult, error) {
	var result SADPWireResult
	deadline, ok := ctx.Deadline()
	if !ok {
		return result, errors.New("SADP 查询缺少截止时间")
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return result, err
	}
	stop := context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })
	defer stop()

	// UUID -> command. Remove a UUID after accepting its first matching reply,
	// so a second copy on the other delivery path cannot overwrite the result.
	pending := make(map[string]string, 2)
	for _, command := range []string{wireChallenge, wireQuestions} {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		id, err := newWireUUID()
		if err != nil {
			return result, err
		}
		packet := wireProbe(id, mac, command, "", "")
		if _, err = conn.WriteTo(packet, &ipv4.ControlMessage{Src: source, IfIndex: index}, group); err != nil {
			if command == wireChallenge {
				return result, fmt.Errorf("所选网卡未能发送设备申请查询：%w", err)
			}
			result.QuestionError = "所选网卡未能发送密保状态查询"
			break
		}
		pending[id] = command
	}
	buf := make([]byte, wirePacketMax+1)
	for len(pending) != 0 {
		n, arrivingIndex, err := conn.readWire(buf)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return SADPWireResult{}, ctx.Err()
			}
			var netErr net.Error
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
		if arrivingIndex != index {
			continue
		}
		reply, valid := decodeWireReply(buf[:n])
		if !valid || wireMAC(reply.MAC) != mac {
			continue
		}
		id := strings.ToUpper(reply.UUID)
		cmd, ok := pending[id]
		if !ok {
			continue
		}
		delete(pending, id)
		if cmd == wireChallenge {
			result.QRText, err = reply.challenge()
			if err != nil {
				return result, err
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

var (
	sadpSerial       = regexp.MustCompile(`^[!-~]{7,55}[A-Za-z0-9]{9}$`)
	sadpSecurityCode = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
)

func BuildSADP400File(challenge, serial string) (*SADP400File, error) {
	if !sadpSerial.MatchString(serial) {
		return nil, errors.New("导出 400 XML 需要完整设备序列号：16–64 位可见非空白 ASCII 字符，末 9 位为字母或数字")
	}
	if _, err := (wireReply{Result: "success", Text: challenge}).challenge(); err != nil {
		return nil, err
	}
	return &SADP400File{
		Name: serial[len(serial)-9:] + ".xml",
		Data: []byte(challenge + serial),
	}, nil
}

// ValidateSADPWrite checks the input before opening the multicast socket.
func ValidateSADPWrite(operation, password, code string) error {
	if len(password) < 8 || len(password) > 16 || strings.ContainsRune(password, 0) {
		return errors.New("密码须为 8–16 字节，且不能包含空字符")
	}
	switch operation {
	case "activate":
		if code != "" {
			return errors.New("激活设备不需要重置安全码")
		}
	case "reset":
		if !sadpSecurityCode.MatchString(code) {
			return errors.New("请输入海康官方提供的 8 位安全码")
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
		packet.WriteString("<Code>" + code + "</Code>")
	}
	packet.WriteString("</Probe>")
	return []byte(packet.String())
}

func sadpEncryptedPassword(session []byte, password string) (string, error) {
	if len(session) != 32 {
		return "", errors.New("设备返回的会话密钥长度无效")
	}
	for _, ch := range session {
		if ch < 0x20 || ch > 0x7e {
			return "", errors.New("设备返回的会话密钥格式无效")
		}
	}
	block, err := aes.NewCipher(session[:16])
	if err != nil {
		return "", err
	}
	var plain [32]byte
	copy(plain[:16], session[:16])
	copy(plain[16:], password)
	var ciphertext [32]byte
	block.Encrypt(ciphertext[:16], plain[:16])
	block.Encrypt(ciphertext[16:], plain[16:])
	return base64.StdEncoding.EncodeToString(ciphertext[:]), nil
}

// WriteSADPWire performs one explicitly requested reset or activation. It never
// retries a write after transmission because a lost reply can hide success.
func WriteSADPWire(parent context.Context, nic *net.Interface, mac string, source net.IP,
	operation, password, code string) error {
	if err := ValidateSADPWrite(operation, password, code); err != nil {
		return err
	}
	mac = wireMAC(mac)
	source = source.To4()
	if mac == "" || nic == nil || nic.Index <= 0 || source == nil ||
		source.IsUnspecified() || source.IsMulticast() || source.Equal(net.IPv4bcast) {
		return errors.New("请选择有有效 MAC 的设备及其本机 IPv4 网卡")
	}
	ctx, cancel := context.WithTimeout(parent, 14*time.Second)
	defer cancel()
	group := sadpWireGroup()
	conn, err := openWireSocket(nic, group)
	if err != nil {
		return fmt.Errorf("所选网卡无法监听 SADP 端口：%w", err)
	}
	defer conn.Close()
	return exchangeSADPWrite(ctx, conn, nic.Index, source, group, mac, operation, password, code)
}

func exchangeSADPWrite(ctx context.Context, conn *wireSocket, index int, source net.IP,
	group *net.UDPAddr, mac, operation, password, code string) error {
	if operation == "activate" {
		reply, err := wireRoundTrip(ctx, conn, index, source, group, mac, "inquiry", "", "")
		if err != nil {
			return fmt.Errorf("未能核对设备激活状态：%w", err)
		}
		if !strings.EqualFold(strings.TrimSpace(reply.Activated), "false") ||
			(reply.Result != "" && !strings.EqualFold(strings.TrimSpace(reply.Result), "success")) {
			return errors.New("设备已激活或未明确报告未激活，未写入")
		}
	}

	private, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		return errors.New("无法生成本轮 SADP 密钥")
	}
	public := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PublicKey(&private.PublicKey))
	keyReply, err := wireRoundTrip(ctx, conn, index, source, group, mac, "exchangecode", "", public)
	if err != nil {
		return fmt.Errorf("SADP 密钥交换未完成：%w", err)
	}
	if keyReply.Result != "" && !strings.EqualFold(strings.TrimSpace(keyReply.Result), "success") {
		return errors.New("设备拒绝了 SADP 密钥交换")
	}
	wrapped, err := base64.StdEncoding.DecodeString(strings.TrimSpace(keyReply.Code))
	if err != nil || len(wrapped) != private.Size() {
		return errors.New("设备返回的 SADP 密钥格式无效")
	}
	session, err := rsa.DecryptPKCS1v15(rand.Reader, private, wrapped)
	if err != nil {
		return errors.New("无法解开设备返回的本轮 SADP 密钥")
	}
	defer clear(session)
	encrypted, err := sadpEncryptedPassword(session, password)
	if err != nil {
		return err
	}
	reply, err := wireRoundTrip(ctx, conn, index, source, group, mac, operation, encrypted, code)
	if err != nil {
		return fmt.Errorf("未确认设备是否已写入，请先核对设备状态再操作：%v", err)
	}
	if !strings.EqualFold(strings.TrimSpace(reply.Result), "success") {
		return errors.New("设备拒绝了操作，请核对设备状态或本轮官方安全码")
	}
	return nil
}

func wireRoundTrip(ctx context.Context, conn *wireSocket, index int, source net.IP,
	group *net.UDPAddr, mac, command, password, code string) (wireReply, error) {
	if err := ctx.Err(); err != nil {
		return wireReply{}, err
	}
	id, err := newWireUUID()
	if err != nil {
		return wireReply{}, err
	}
	deadline := time.Now().Add(4 * time.Second)
	if limit, ok := ctx.Deadline(); ok && limit.Before(deadline) {
		deadline = limit
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return wireReply{}, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	target := mac
	if command == "inquiry" {
		target = ""
	}
	if _, err = conn.WriteTo(wireProbe(id, target, command, password, code),
		&ipv4.ControlMessage{Src: source, IfIndex: index}, group); err != nil {
		return wireReply{}, err
	}
	buf := make([]byte, wirePacketMax+1)
	for {
		n, arrivingIndex, err := conn.readWire(buf)
		if err != nil {
			if ctx.Err() != nil {
				return wireReply{}, ctx.Err()
			}
			return wireReply{}, err
		}
		if arrivingIndex != index {
			continue
		}
		reply, ok := decodeWireReply(buf[:n])
		if ok && strings.EqualFold(reply.UUID, id) && wireMAC(reply.MAC) == mac &&
			(reply.Type == "" || strings.EqualFold(reply.Type, command)) {
			return reply, nil
		}
	}
}
