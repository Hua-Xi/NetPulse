package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"strings"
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
		ip, e := netip.ParseAddr(f.IP)
		path := f.IP + "/" + f.Serial + ".xml"
		total += len(f.XML)
		if e != nil || !ip.Is4() || !serialName.MatchString(f.Serial) || len(f.XML) > 256<<10 || total > 8<<20 || seen[path] {
			return errors.New("请检查 IP、序列号、文件大小和重复条目")
		}
		seen[path] = true
		dec := xml.NewDecoder(bytes.NewReader(f.XML))
		depth, roots := 0, 0
		for {
			t, e := dec.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return errors.New("恢复请求不是完整 XML")
			}
			switch v := t.(type) {
			case xml.StartElement:
				if depth == 0 {
					roots++
				}
				depth++
			case xml.EndElement:
				depth--
			case xml.Directive:
				return errors.New("恢复请求不能包含 XML 声明块")
			case xml.CharData:
				if depth == 0 && strings.TrimSpace(string(v)) != "" {
					return errors.New("请求根元素外有多余文字")
				}
			}
		}
		if roots != 1 {
			return errors.New("恢复请求需要一个 XML 根元素")
		}
	}
	return nil
}

func PackRecovery(w io.Writer, files []RecoveryFile) error {
	if err := ValidateRecoveryFiles(files); err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, f := range files {
		entry, e := z.Create(f.IP + "/" + f.Serial + ".xml")
		if e != nil {
			return e
		}
		if _, e = entry.Write(f.XML); e != nil {
			return e
		}
	}
	return z.Close()
}
