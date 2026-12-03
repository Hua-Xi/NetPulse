package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"netpulse/internal/hik400"
)

type Guide struct {
	Vendor string   `json:"vendor"`
	Steps  []string `json:"steps"`
	URL    string   `json:"url"`
}

func RecoveryGuides() []Guide {
	return []Guide{
		{"海康", []string{"在同一局域网用 SADP 核对机身序列号。新机可在未激活列表里勾选后点激活。", "忘记密码时选择设备，在忘记密码页导出该设备的 XML 或二维码，交给官方支持。", "保持设备通电，把官方回件或安全码填回同一台设备的 SADP 窗口，再设新密码。"}, "https://www.hikvision.com/cn/password-reset/"},
		{"大华", []string{"在 ConfigTool 选中未初始化的设备，设置新密码和找回邮箱。", "已有设备在找回密码页按型号选择邮箱、二维码或 XML 验证，使用对应设备的官方回件。"}, "https://www.dahuasecurity.com/support"},
		{"宇视", []string{"核对机身型号和序列号，打开设备登录页的忘记密码入口。", "按该型号要求使用绑定方式验证，或联系宇视支持提供机身信息，再设置新密码。"}, "https://www.uniview.com/Support/"},
		{"TP-Link", []string{"新机在 VIGI 客户端或网页登录页设管理员密码并登记找回邮箱。", "忘记密码时在 VIGI 的找回入口按屏幕提示使用已绑定邮箱、安全问题或二维码。"}, "https://www.tp-link.com/uk/support/faq/2870/"},
	}
}

type RecoveryFile struct {
	IP, Serial string
	XML        []byte
}

var serialName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,96}$`)

func ValidateRecoveryFiles(files []RecoveryFile) error {
	if len(files) == 0 || len(files) > 256 {
		return errors.New("每次可整理 1–256 份设备请求文件")
	}
	seen := map[string]bool{}
	total := 0
	for _, f := range files {
		if len(f.Serial) > 96 {
			return errors.New("设备序列号过长")
		}
		ip, e := netip.ParseAddr(f.IP)
		path := strings.ToLower(f.archiveName())
		total += len(f.XML)
		if e != nil || !ip.Is4() || len(f.XML) > 256<<10 || total > 8<<20 || seen[path] {
			return errors.New("请检查 IP、序列号、文件大小和重复条目")
		}
		seen[path] = true
		preview, err := InspectRecoveryXML(f.XML, f.Serial)
		if err != nil {
			return err
		}
		if !serialName.MatchString(f.Serial) && (preview.Format != "hikvision-400" || f.Serial != preview.Serial) {
			return errors.New("请检查设备的完整序列号")
		}
	}
	return nil
}

// RecoveryPreview describes the original bytes. Challenge is only present for a
// recognized text-format request and excludes the appended device serial.
type RecoveryPreview struct {
	Format    string `json:"format"`
	Root      string `json:"root"`
	Size      int    `json:"size"`
	Serial    string `json:"serial,omitempty"`
	Challenge string `json:"challenge,omitempty"`
}

func InspectRecoveryXML(data []byte, expectedSerial string) (RecoveryPreview, error) {
	if len(data) == 0 || len(data) > 256<<10 {
		return RecoveryPreview{}, errors.New("文件为空或超过 256 KiB")
	}
	if bytes.IndexByte(data, '<') < 0 {
		code, serial, err := hik400.Split(data, expectedSerial)
		if err != nil {
			if expectedSerial != "" {
				if _, actual, e := hik400.Split(data, ""); e == nil && actual != expectedSerial {
					return RecoveryPreview{}, errors.New("400 申请中的完整序列号与所选设备不符")
				}
			}
			if hik400.ValidateReceipt(string(data)) == nil {
				return RecoveryPreview{Format: "hikvision-receipt", Size: len(data)}, nil
			}
			return RecoveryPreview{}, err
		}
		return RecoveryPreview{Format: "hikvision-400", Size: len(data), Serial: serial, Challenge: code}, nil
	}
	root, err := standardRecoveryRoot(data, expectedSerial)
	if err != nil {
		return RecoveryPreview{}, err
	}
	return RecoveryPreview{Format: "xml", Size: len(data), Root: root}, nil
}

// ValidateRecoveryXML validates standard XML for workflows such as Dahua that require it.
func ValidateRecoveryXML(data []byte) error {
	_, err := standardRecoveryRoot(data, "")
	return err
}
func standardRecoveryRoot(data []byte, expected string) (string, error) {
	if len(data) == 0 || len(data) > 256<<10 {
		return "", errors.New("请使用不超过 256 KiB 的原厂 XML")
	}
	dec, err := recoveryDecoder(data)
	if err != nil {
		return "", err
	}
	depth, roots, snDepth := 0, 0, 0
	var declared strings.Builder
	var root string
	for {
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", errors.New("恢复请求不是完整 XML")
		}
		switch v := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				root = v.Name.Local
				switch strings.ToLower(v.Name.Local) {
				case "probe", "probematch", "probematches", "envelope", "responsestatus", "deviceinfo", "securitycap", "html", "error":
					return "", errors.New("所选文件是发现、状态或网页回包，请导入厂商导出的密码找回申请 XML")
				}
			}
			depth++
			if depth > 96 {
				return "", errors.New("XML 层数异常")
			}
			if snDepth != 0 {
				return "", errors.New("设备序列号字段应为单一文本")
			}
			if expected != "" {
				switch strings.ToLower(v.Name.Local) {
				case "deviceserial", "deviceserialno", "deviceserialnumber", "devicesn", "serialnumber":
					snDepth = depth
					declared.Reset()
				}
			}
		case xml.EndElement:
			if snDepth != 0 && depth == snDepth {
				if sn := strings.TrimSpace(declared.String()); sn != "" && sn != expected {
					return "", errors.New("XML 中声明的设备序列号与所选设备不符")
				}
				snDepth = 0
			}
			depth--
		case xml.ProcInst:
			if v.Target != "xml" || roots != 0 {
				return "", errors.New("XML 中含不支持的处理指令")
			}
		case xml.Directive:
			return "", errors.New("恢复请求不能包含 XML 声明块")
		case xml.CharData:
			if snDepth != 0 {
				declared.Write(v)
			}
			if depth == 0 && strings.TrimSpace(string(v)) != "" {
				return "", errors.New("请求根元素外有多余文字")
			}
		}
	}
	if roots != 1 {
		return "", errors.New("恢复请求需要一个 XML 根元素")
	}
	return root, nil
}

func (f RecoveryFile) archiveName() string {
	return f.IP + "/" + folder400(f.Serial, false) + ".xml"
}

func PackRecovery(w io.Writer, files []RecoveryFile) error {
	if err := ValidateRecoveryFiles(files); err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, f := range files {
		entry, e := z.Create(f.archiveName())
		if e != nil {
			return e
		}
		if _, e = entry.Write(f.XML); e != nil {
			return e
		}
	}
	return z.Close()
}

// Decode for validation only. Archives and standalone exports retain the
// exact original bytes, including the BOM, encoding declaration and newlines.
func recoveryDecoder(raw []byte) (*xml.Decoder, error) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	}
	if order != nil {
		if len(raw)%2 != 0 {
			return nil, errors.New("UTF-16 XML 字节数不完整")
		}
		words := make([]uint16, (len(raw)-2)/2)
		for i := range words {
			words[i] = order.Uint16(raw[2+i*2:])
		}
		for i := 0; i < len(words); i++ {
			if words[i] >= 0xd800 && words[i] <= 0xdfff {
				if words[i] >= 0xdc00 || i+1 == len(words) || words[i+1] < 0xdc00 || words[i+1] > 0xdfff {
					return nil, errors.New("UTF-16 XML 字符无效")
				}
				i++
			}
		}
		raw = []byte(string(utf16.Decode(words)))
	} else {
		raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	}
	data := raw
	if !utf8.Valid(data) {
		return nil, errors.New("XML 字符编码无效")
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if order != nil && (strings.EqualFold(label, "utf-16") || order == binary.LittleEndian && strings.EqualFold(label, "utf-16le") || order == binary.BigEndian && strings.EqualFold(label, "utf-16be")) {
			return input, nil
		}
		return nil, errors.New("XML 字符编码与文件字节不符")
	}
	return d, nil
}
