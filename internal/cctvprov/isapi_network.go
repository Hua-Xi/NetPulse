// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const hikNetworkInterfaces = "/ISAPI/System/Network/interfaces"

func hikNetworkPath(b []byte, device Device) (string, error) {
	var list struct {
		Interfaces []struct {
			ID  int    `xml:"id"`
			IP  string `xml:"IPAddress>ipAddress"`
			MAC string `xml:"Link>MACAddress"`
		} `xml:"NetworkInterface"`
	}
	if err := xml.Unmarshal(b, &list); err != nil {
		return "", errors.New("海康 ISAPI 网口列表格式无效")
	}
	wanted, _ := net.ParseMAC(device.MAC)
	id := 0
	for _, item := range list.Interfaces {
		if item.ID <= 0 || item.IP != device.IP {
			continue
		}
		if len(wanted) != 0 {
			got, _ := net.ParseMAC(item.MAC)
			if !bytes.Equal(got, wanted) {
				continue
			}
		}
		if id != 0 {
			return "", errors.New("多个海康网口与当前 IP 匹配，请核对设备")
		}
		id = item.ID
	}
	if id == 0 {
		return "", errors.New("没有海康网口与所选设备的 IP 和 MAC 对上")
	}
	return hikNetworkInterfaces + "/" + strconv.Itoa(id) + "/ipAddress", nil
}

// Update IPv4 fields in the device's own XML. Keep unrelated elements and attributes.
func hikNetworkBody(b []byte, change Change) ([]byte, error) {
	mode := "static"
	if change.UseDHCP {
		mode = "dynamic"
	}
	fields := map[string]string{"IPAddress/addressingType": mode}
	if !change.UseDHCP {
		fields["IPAddress/ipAddress"] = change.StartIP
		fields["IPAddress/subnetMask"] = change.Mask
		if change.Gateway != "" {
			fields["IPAddress/DefaultGateway/ipAddress"] = change.Gateway
		}
		if change.DNS != "" {
			fields["IPAddress/PrimaryDNS/ipAddress"] = change.DNS
		}
	}
	decoder := xml.NewDecoder(bytes.NewReader(b))
	var out bytes.Buffer
	var path []string
	var current, closingTag string
	last := 0
	for {
		from := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("海康 IPAddress XML 格式无效")
		}
		switch node := token.(type) {
		case xml.StartElement:
			if current != "" || (len(path) == 0 && node.Name.Local != "IPAddress") {
				return nil, errors.New("海康地址字段格式无效")
			}
			path = append(path, node.Name.Local)
			key := strings.Join(path, "/")
			if _, ok := fields[key]; ok {
				end := int(decoder.InputOffset())
				closingTag = ""
				if bytes.HasSuffix(b[from:end], []byte("/>")) {
					// Preserve the exact element prefix and attributes when expanding a self-closing field.
					closingTag = strings.Fields(string(b[from+1 : end-2]))[0]
					out.Write(b[last : end-2])
					out.WriteByte('>')
				} else {
					out.Write(b[last:end])
				}
				current = key
			}
		case xml.EndElement:
			path = path[:len(path)-1]
			if current == "" {
				continue
			}
			if err := xml.EscapeText(&out, []byte(fields[current])); err != nil {
				return nil, err
			}
			if closingTag != "" {
				out.WriteString("</" + closingTag + ">")
			}
			delete(fields, current)
			current, last = "", from
		}
	}
	if len(fields) != 0 {
		return nil, errors.New("海康回包缺少要修改的地址字段，请在设备管理页核对配置")
	}
	out.Write(b[last:])
	return out.Bytes(), nil
}

func hikSetNetwork(ctx context.Context, d Device, cr Credentials, change Change) error {
	s, done, err := openVendor(ctx, d, cr, hikNetworkInterfaces)
	if err != nil {
		return err
	}
	defer done()
	list, err := s.get(ctx, hikNetworkInterfaces)
	if err != nil {
		return err
	}
	path, err := hikNetworkPath(list, d)
	if err != nil {
		return err
	}
	current, err := s.get(ctx, path)
	if err != nil {
		return err
	}
	body, err := hikNetworkBody(current, change)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.base.ResolveReference(&url.URL{Path: path}).String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.GetBody = nil
	req.Close = true
	header, err := s.auth.Header(cr, req.Method, req.URL.RequestURI())
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", header)
	req.Header.Set("Content-Type", "application/xml")
	res, err := camHTTP.Do(req)
	if err != nil {
		return errors.New("结果待核对：未收到海康 ISAPI 回执，请重新发现设备")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if res.StatusCode == 401 || LoginHeadersRejected(res.Header.Get) || LoginRejected(res.StatusCode, data) {
		return Trip(d.IP)
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("海康 ISAPI 拒绝改参（HTTP %d）", res.StatusCode)
	}
	var status struct {
		XMLName xml.Name `xml:"ResponseStatus"`
		Code    int      `xml:"statusCode"`
	}
	if err != nil || len(data) > 65536 || xml.Unmarshal(data, &status) != nil || status.Code == 0 {
		return errors.New("结果待核对：设备未返回明确的改参结果，请重新发现设备")
	}
	if status.Code != 1 && status.Code != 7 {
		return fmt.Errorf("海康 ISAPI 拒绝改参（状态 %d）", status.Code)
	}
	if r, ok := ctx.Value(receiptKey{}).(*Result); ok {
		r.Applied = append(r.Applied, "海康 ISAPI 网络改参")
		r.RebootNeeded = status.Code == 7
	}
	return nil
}
