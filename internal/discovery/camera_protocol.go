package discovery

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// decodeSADP reads discovery replies. No device changes are sent.
func decodeSADP(raw []byte, d *Device) bool {
	var m struct {
		XMLName                                                                  xml.Name `xml:"ProbeMatch"`
		IP                                                                       string   `xml:"IPv4Address"`
		Mask                                                                     string   `xml:"IPv4SubnetMask"`
		DeviceDescription, MAC, Activated                                        string
		DeviceSN, SoftwareVersion                                                string
		HttpPort, CommandPort, IPv4Gateway, DHCP, BootTime, PasswordResetAbility string
	}
	if xml.Unmarshal(raw, &m) != nil || address(m.IP) == "" {
		return false
	}
	d.IP = address(m.IP)
	d.Mask = validMask(m.Mask)
	d.MAC = mac(m.MAC)
	d.Model = textField(m.DeviceDescription)
	d.Kind = advertisedKind(d.Model)
	d.Vendor = "海康威视"
	d.Activation = textField(m.Activated)
	d.Serial = textField(m.DeviceSN)
	d.Firmware = textField(m.SoftwareVersion)
	d.HTTPPort = portText(m.HttpPort)
	d.SDKPort = portText(m.CommandPort)
	d.DefaultGateway = address(m.IPv4Gateway)
	d.DHCP = textField(m.DHCP)
	d.BootTime = textField(m.BootTime)
	d.ResetAbility = textField(m.PasswordResetAbility)
	return true
}

// decodeDHIP reads discovery replies. No device changes are sent.
func decodeDHIP(raw []byte, d *Device) bool {
	if len(raw) >= 32 && string(raw[4:8]) == "DHIP" {
		n := int(binary.LittleEndian.Uint32(raw[24:28]))
		if n < 1 || n > len(raw)-32 {
			return false
		}
		raw = raw[32 : 32+n]
	}
	type info struct {
		DeviceType, Mac, IPAddress, SubnetMask                      string
		IPv4Address                                                 json.RawMessage
		SerialNo, Version, BootTime                                 string
		HttpPort, Port, Activated, Init, PasswordResetAbility, Find json.RawMessage
	}
	var outer struct {
		Params json.RawMessage
		Mac    string
	}
	if json.Unmarshal(bytes.TrimRight(raw, "\x00\r\n"), &outer) != nil {
		return false
	}
	var params struct{ DeviceInfo json.RawMessage }
	if json.Unmarshal(outer.Params, &params) != nil {
		return false
	}
	obj := params.DeviceInfo
	if len(obj) == 0 {
		obj = outer.Params
	}
	var v info
	if json.Unmarshal(obj, &v) != nil {
		return false
	}
	var ipv4 struct {
		IPAddress, SubnetMask, DefaultGateway string
		DhcpEnable                            json.RawMessage
	}
	if len(v.IPv4Address) > 0 {
		if json.Unmarshal(v.IPv4Address, &ipv4) != nil {
			_ = json.Unmarshal(v.IPv4Address, &ipv4.IPAddress)
		}
	}
	if v.DeviceType == "" && mac(v.Mac) == "" && address(ipv4.IPAddress) == "" && address(v.IPAddress) == "" {
		return false
	}
	ip, mask := ipv4.IPAddress, ipv4.SubnetMask
	if ip == "" {
		ip = v.IPAddress
	}
	if mask == "" {
		mask = v.SubnetMask
	}
	if address(ip) != "" {
		d.IP = address(ip)
	}
	d.Mask = validMask(mask)
	d.MAC = mac(v.Mac)
	if d.MAC == "" {
		d.MAC = mac(outer.Mac)
	}
	d.Serial = textField(v.SerialNo)
	d.Firmware = textField(v.Version)
	d.BootTime = textField(v.BootTime)
	d.Activation = scalar(v.Activated)
	if d.Activation == "" && scalar(v.Init) != "" {
		d.Activation = "设备代码 " + scalar(v.Init)
	}
	d.ResetAbility = scalar(v.PasswordResetAbility)
	if d.ResetAbility == "" && scalar(v.Find) != "" {
		d.ResetAbility = "设备代码 " + scalar(v.Find)
	}
	d.HTTPPort = portText(scalar(v.HttpPort))
	d.SDKPort = portText(scalar(v.Port))
	d.DHCP = scalar(ipv4.DhcpEnable)
	d.DefaultGateway = address(ipv4.DefaultGateway)
	d.Model = textField(v.DeviceType)
	d.Vendor = "大华"
	return true
}

func portText(value string) string {
	n, e := strconv.Atoi(strings.TrimSpace(value))
	if e != nil || n < 1 || n > 65535 {
		return ""
	}
	return strconv.Itoa(n)
}
func scalar(raw json.RawMessage) string {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return textField(t)
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func retainCameraFields(d *Device, old Device) {
	if len(d.ConflictingSerials) > 0 || len(old.ConflictingSerials) > 0 || d.Serial != "" && old.Serial != "" && d.Serial != old.Serial {
		values := append([]string{}, d.ConflictingSerials...)
		for _, v := range append(append([]string{}, old.ConflictingSerials...), old.Serial, d.Serial) {
			if v != "" && !slices.Contains(values, v) && len(values) < 16 {
				values = append(values, v)
			}
		}
		slices.Sort(values)
		d.ConflictingSerials = values
		d.Serial, old.Serial = "", ""
	}
	for _, pair := range [][2]*string{{&d.Serial, &old.Serial}, {&d.Firmware, &old.Firmware}, {&d.HTTPPort, &old.HTTPPort}, {&d.SDKPort, &old.SDKPort}, {&d.DefaultGateway, &old.DefaultGateway}, {&d.DHCP, &old.DHCP}, {&d.BootTime, &old.BootTime}, {&d.ResetAbility, &old.ResetAbility}} {
		if *pair[0] == "" {
			*pair[0] = *pair[1]
		}
	}
}

// CameraReplyAdapter validates one reply without opening a socket. New firmware
// handlers must explicitly match both the operation and the firmware family.
type CameraReplyAdapter interface {
	CheckSupport(operation, firmware string) error
	DecodeReply(operation, firmware, source string, raw []byte) (Device, error)
}
type discoveryReply func([]byte, *Device) bool

var ErrCameraHandshake = errors.New("当前设备固件握手或 XML/JSON 格式暂未收录，请使用官方工具或补充脱敏抓包向量")

func (decode discoveryReply) CheckSupport(operation, firmware string) error {
	if operation != "discovery" {
		return ErrCameraHandshake
	}
	return nil
}
func (decode discoveryReply) DecodeReply(operation, firmware, source string, raw []byte) (Device, error) {
	if decode.CheckSupport(operation, firmware) != nil || len(raw) == 0 || len(raw) > 32768 {
		return Device{}, ErrCameraHandshake
	}
	d := Device{IP: address(source)}
	if !decode(raw, &d) || d.IP == "" {
		return Device{}, ErrCameraHandshake
	}
	return d, nil
}
func CameraProtocol(protocol string) (CameraReplyAdapter, error) {
	switch protocol {
	case "TDP":
		return discoveryReply(decodeTDP), nil
	case "Xiongmai":
		return discoveryReply(decodeXiongmai), nil
	case "SADP":
		return discoveryReply(decodeSADP), nil
	case "DHIP":
		return discoveryReply(decodeDHIP), nil
	}
	return nil, ErrCameraHandshake
}
