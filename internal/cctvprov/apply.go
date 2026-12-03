package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"

	"net"
	"net/url"
	"netpulse/internal/discovery"
	"strconv"
	"strings"
)

func applyOne(ctx context.Context, o operation, cr Credentials) error {
	d, c := o.device, o.change
	if c.DahuaNIC > 0 {
		if e := discovery.ConfirmCamera(ctx, c.DahuaNIC, "DHIP", d.IP, d.MAC); e != nil {
			return e
		}
		return dahuaSetNetwork(ctx, d, cr, c)
	}
	hikNetwork := (c.StartIP != "" || c.UseDHCP) && strings.EqualFold(d.Vendor, "hikvision")

	if c.Reboot {
		return rebootDevice(ctx, d, cr)
	}
	if c.RotatePassword && (len(cr.NewPassword) < 8 || len(cr.NewPassword) > 128 || cr.NewPassword == cr.Password) {
		return errors.New("新密码请填 8–128 位，且要和旧密码不同")
	}
	do := func(op, body string) error {
		_, e := soap(ctx, d, cr, "/onvif/device_service", devNS, op, body)
		return e
	}
	var level, token string
	if c.RotatePassword {
		b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, "GetUsers", "")
		if e != nil {
			return e
		}
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			t, e := dec.Token()
			if e != nil {
				break
			}
			if s, ok := t.(xml.StartElement); ok && s.Name.Local == "User" {
				var u struct{ Username, UserLevel string }
				if dec.DecodeElement(&u, &s) == nil && u.Username == cr.User {
					level = u.UserLevel
					break
				}
			}
		}
		if level == "" {
			return errors.New("没查到原账号权限，已跳过改密")
		}
	}
	if !hikNetwork && (c.StartIP != "" || c.UseDHCP) {
		token = d.Interface
		if token == "" {
			b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, "GetNetworkInterfaces", "")
			if e != nil {
				return e
			}
			dec := xml.NewDecoder(bytes.NewReader(b))
			var candidates []string
			for {
				t, e := dec.Token()
				if e != nil {
					break
				}
				if s, ok := t.(xml.StartElement); ok && s.Name.Local == "NetworkInterfaces" {
					var n struct {
						Token  string   `xml:"token,attr"`
						Manual []string `xml:"IPv4>Config>Manual>Address"`
						DHCP   string   `xml:"IPv4>Config>FromDHCP>Address"`
					}
					if dec.DecodeElement(&n, &s) == nil {
						candidates = append(candidates, n.Token)
						for _, ip := range append(n.Manual, n.DHCP) {
							if ip == d.IP {
								token = n.Token
							}
						}
					}
				}
			}
			if token == "" && len(candidates) == 1 {
				token = candidates[0]
			}
		}
		if token == "" {
			return errors.New("有多个网口，请指定要改的接口")
		}
	}
	if c.Encoder != nil {
		if e := setEncoder(ctx, d, cr, *c.Encoder); e != nil {
			return e
		}
	}
	if c.Hostname != "" {
		b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, "GetHostname", "")
		if e != nil {
			return e
		}
		if first(b, "Name", "") != c.Hostname {
			if e := do("SetHostname", "<Name>"+esc(c.Hostname)+"</Name>"); e != nil {
				return e
			}
		}
	}
	if c.Name != "" || c.TimeOSD != nil {
		if e := overlay(ctx, d, cr, c); e != nil {
			return e
		}
	}
	if c.NTP != "" {
		if e := do("SetNTP", "<FromDHCP>false</FromDHCP><NTPManual><tt:Type>IPv4</tt:Type><tt:IPv4Address>"+c.NTP+"</tt:IPv4Address></NTPManual>"); e != nil {
			return e
		}
	}
	if c.NTP != "" {
		if e := ntpMode(ctx, d, cr); e != nil {
			return e
		}
	}
	if c.DNS != "" && !hikNetwork {
		if e := do("SetDNS", "<FromDHCP>false</FromDHCP><DNSManual><tt:Type>IPv4</tt:Type><tt:IPv4Address>"+c.DNS+"</tt:IPv4Address></DNSManual>"); e != nil {
			return e
		}
	}
	if c.Gateway != "" && !hikNetwork {
		if e := do("SetNetworkDefaultGateway", "<IPv4Address>"+c.Gateway+"</IPv4Address>"); e != nil {
			return e
		}
	}
	if c.RotatePassword {
		if e := do("SetUser", "<User><tt:Username>"+esc(cr.User)+"</tt:Username><tt:Password>"+esc(cr.NewPassword)+"</tt:Password><tt:UserLevel>"+esc(level)+"</tt:UserLevel></User>"); e != nil {
			return e
		}
		cr.Password = cr.NewPassword
	}
	if hikNetwork {
		return hikSetNetwork(ctx, d, cr, c)
	}
	if c.UseDHCP {
		return do("SetNetworkInterfaces", "<InterfaceToken>"+esc(token)+"</InterfaceToken><NetworkInterface><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:DHCP>true</tt:DHCP></tt:IPv4></NetworkInterface>")
	}
	if c.StartIP != "" {
		bits, _ := net.IPMask(net.ParseIP(c.Mask).To4()).Size()
		return do("SetNetworkInterfaces", "<InterfaceToken>"+esc(token)+"</InterfaceToken><NetworkInterface><tt:IPv4><tt:Enabled>true</tt:Enabled><tt:Manual><tt:Address>"+c.StartIP+"</tt:Address><tt:PrefixLength>"+strconv.Itoa(bits)+"</tt:PrefixLength></tt:Manual><tt:DHCP>false</tt:DHCP></tt:IPv4></NetworkInterface>")
	}
	return nil
}
func overlay(ctx context.Context, d Device, cr Credentials, c Change) error {
	switch strings.ToLower(d.Vendor) {
	case "dahua":
		values := url.Values{}
		if c.Name != "" {
			values.Set("General.MachineName", c.Name)
			values.Set("ChannelTitle[0].Name", c.Name)
			values.Set("VideoWidget[0].ChannelTitle.EncodeBlend", "true")
		}
		if c.TimeOSD != nil {
			values.Set("VideoWidget[0].TimeTitle.EncodeBlend", strconv.FormatBool(*c.TimeOSD))
		}
		return cgi(ctx, d, cr, values)
	case "hikvision":
		return hikOverlay(ctx, d, cr, c)
	}
	if c.Name != "" {
		if e := setScopeName(ctx, d, cr, c.Name); e != nil {
			return e
		}
	}
	path, e := mediaPath(ctx, d, cr)
	if e != nil {
		return e
	}
	profiles, e := soap(ctx, d, cr, path, mediaNS, "GetProfiles", "")
	if e != nil {
		return e
	}
	src := first(profiles, "VideoSourceConfiguration", "token")
	if src == "" {
		return errors.New("找不到可叠字的视频通道")
	}
	b, e := soap(ctx, d, cr, path, mediaNS, "GetOSDs", "<ConfigurationToken>"+esc(src)+"</ConfigurationToken>")
	if e != nil {
		return e
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	tokens := map[string]string{}
	for {
		t, e := dec.Token()
		if e != nil {
			break
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "OSDs" {
			var v struct {
				Token string `xml:"token,attr"`
				Type  string `xml:"TextString>Type"`
			}
			if dec.DecodeElement(&v, &s) == nil {
				tokens[v.Type] = v.Token
			}
		}
	}
	set := func(k, v string) error {
		token := tokens[k]
		op := "CreateOSD"
		attr := ""
		if token != "" {
			op = "SetOSD"
			attr = " token=\"" + esc(token) + "\""
		}
		body := "<OSD" + attr + "><tt:VideoSourceConfigurationToken>" + esc(src) + "</tt:VideoSourceConfigurationToken><tt:Type>Text</tt:Type><tt:Position><tt:Type>UpperLeft</tt:Type></tt:Position><tt:TextString><tt:Type>" + k + "</tt:Type>" + v + "</tt:TextString></OSD>"
		_, e := soap(ctx, d, cr, path, mediaNS, op, body)
		return e
	}
	if c.Name != "" {
		if e := set("Plain", "<tt:PlainText>"+esc(c.Name)+"</tt:PlainText>"); e != nil {
			return e
		}
	}
	if c.TimeOSD != nil {
		if *c.TimeOSD {
			if tokens["DateAndTime"] == "" {
				return set("DateAndTime", "")
			}
		} else if token := tokens["DateAndTime"]; token != "" {
			_, e := soap(ctx, d, cr, path, mediaNS, "DeleteOSD", "<OSDToken>"+esc(token)+"</OSDToken>")
			return e
		}
	}
	return nil
}
