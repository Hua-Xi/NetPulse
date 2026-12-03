package cctvprov

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"time"
)

// SADP_GET_ENCRYPT_STRING returns a length and a fixed-size byte array.
// Preserve the vendor string exactly when encoding the QR.
func requestString(buf []byte, size uint32) (string, error) {
	if size == 0 || uint64(size) > uint64(len(buf)) {
		return "", errors.New("海康 SDK 未返回完整的设备请求串")
	}
	value := bytes.TrimSuffix(buf[:size], []byte{0})
	if len(value) == 0 || bytes.IndexFunc(value, func(r rune) bool { return r < 0x20 || r > 0x7e }) >= 0 {
		return "", errors.New("该固件返回的请求串不能按单行文本绘制，请导出原厂 XML")
	}
	return string(value), nil
}

func checkRequestSerial(observed, selected string) error {
	if selected == "" || len(selected) > 127 || strings.IndexFunc(selected, func(r rune) bool { return r < 0x20 || r > 0x7e }) >= 0 || observed != selected {
		return errors.New("本轮设备回报的序列号与所选设备不一致，请重新发现后核对铭牌")
	}
	return nil
}

// The V30 callback exposes at most 48 bytes, including the terminator on
// firmware which NUL-terminates this field. A shorter value is a complete SN.
func matchesV30Serial(reported, selected string) bool {
	return reported != "" && (reported == selected || (len(reported) == 47 || len(reported) == 48) && strings.HasPrefix(selected, reported))
}

// A device may return XML or a printable request string. XML is kept
// byte-for-byte and never synthesized from a string or discovery metadata.
type SADPMaterial struct {
	Filename400      string `json:"filename400,omitempty"`
	Note400          string `json:"note400,omitempty"`
	Challenge        string `json:"challenge,omitempty"`
	RequestType      string `json:"requestType,omitempty"`
	QRText           string `json:"qrText,omitempty"`
	XML              string `json:"xml,omitempty"`
	Source           string `json:"source,omitempty"`
	QuestionsKnown   bool   `json:"questionsKnown"`
	EnabledQuestions []int  `json:"enabledQuestions,omitempty"`
	QuestionError    string `json:"questionError,omitempty"`
}

// ReadSADPRequest uses the selected interface and MAC. IP and serial stay in the
// desktop selection for display and the optional SDK, not in the wire request.
func ReadSADPRequest(ctx context.Context, index int, mac, _, serial string) (SADPMaterial, error) {
	material, err := readWireMaterial(ctx, index, mac, ReadSADPWire)
	if err == nil {
		name, _, formatErr := (Request400{Serial: serial, Challenge: material.Challenge}).document()
		if formatErr != nil {
			material.Note400 = formatErr.Error()
		} else {
			material.Filename400 = name
		}
	}
	return material, err
}

func readWireMaterial(ctx context.Context, index int, mac string, read func(context.Context, *net.Interface, string, net.IP) (SADPWireResult, error)) (SADPMaterial, error) {
	if index <= 0 {
		return SADPMaterial{}, errors.New("请先选择设备所在的网卡")
	}
	nic, err := net.InterfaceByIndex(index)
	if err != nil {
		return SADPMaterial{}, errors.New("所选网卡已变化，请重新选择网卡并发现设备")
	}
	wire, err := read(ctx, nic, mac, nil)
	if err != nil {
		return SADPMaterial{}, err
	}
	return SADPMaterial{
		Source: "wire", QRText: wire.QRText, Challenge: wire.Challenge, RequestType: wire.RequestType, QuestionsKnown: wire.QuestionsKnown,
		EnabledQuestions: wire.EnabledQuestions, QuestionError: wire.QuestionError,
	}, nil
}

func sdkMaterial(buf []byte, size uint32, ip, serial string) (SADPMaterial, error) {
	if size == 0 || uint64(size) > uint64(len(buf)) {
		return SADPMaterial{}, errors.New("海康 SDK 返回的申请长度无效")
	}
	b := buf[:size]
	trimmed := bytes.TrimSpace(b)
	if bytes.HasPrefix(trimmed, []byte("<")) || bytes.HasPrefix(trimmed, []byte{0xef, 0xbb, 0xbf}) || bytes.HasPrefix(trimmed, []byte{0xff, 0xfe}) || bytes.HasPrefix(trimmed, []byte{0xfe, 0xff}) {
		// Legacy SDKs may count the trailing C-string NUL. In UTF-16 the
		// final zero byte can belong to an ordinary character; preserve it.
		if bytes.HasSuffix(b, []byte{0}) && !bytes.HasPrefix(trimmed, []byte{0xff, 0xfe}) && !bytes.HasPrefix(trimmed, []byte{0xfe, 0xff}) {
			b = b[:len(b)-1]
		}
		if err := ValidateRecoveryFiles([]RecoveryFile{{IP: ip, Serial: serial, XML: b}}); err != nil {
			return SADPMaterial{}, err
		}
		return SADPMaterial{Source: "sdk", XML: base64.StdEncoding.EncodeToString(b)}, nil
	}
	q, err := requestString(b, size)
	if err != nil {
		return SADPMaterial{}, err
	}
	return SADPMaterial{Source: "sdk", QRText: q}, nil
}

// runSADPQuery keeps stop serialized with the last synchronous SDK call.
func runSADPQuery(ctx context.Context, found <-chan struct{}, start, stop func() error, query func() (SADPMaterial, error)) (value SADPMaterial, err error) {
	if err = ctx.Err(); err != nil {
		return SADPMaterial{}, err
	}
	if err = start(); err != nil {
		return SADPMaterial{}, err
	}
	defer func() {
		if e := stop(); e != nil && err == nil {
			value, err = SADPMaterial{}, e
		}
	}()
	timer := time.NewTimer(6 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return SADPMaterial{}, ctx.Err()
	case <-timer.C:
		return SADPMaterial{}, errors.New("海康 SDK 未在 6 秒内确认所选设备，请核对驱动和网卡")
	case <-found:
	}
	if err = ctx.Err(); err != nil {
		return SADPMaterial{}, err
	}
	return query()
}
