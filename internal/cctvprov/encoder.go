package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const media2NS = "http://www.onvif.org/ver20/media/wsdl"

var errCapability = errors.New("设备未开放此控制能力")

type EncoderSettings struct {
	Codec  string `json:"codec"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	FPS    int    `json:"fps"`
	GOP    int    `json:"gop"`
	Kbps   int    `json:"kbps"`
	Mode   string `json:"mode"`
}

func (v EncoderSettings) valid() bool {
	return (v.Codec == "H.264" || v.Codec == "H.265" || v.Codec == "H264" || v.Codec == "H265") && v.Width > 0 && v.Height > 0 && v.Width <= 16384 && v.Height <= 16384 && v.FPS > 0 && v.FPS <= 240 && v.GOP > 0 && v.GOP <= 4096 && v.Kbps > 0 && v.Kbps <= 1000000 && (v.Mode == "" || v.Mode == "CBR" || v.Mode == "VBR")
}
func (v EncoderSettings) String() string {
	return fmt.Sprintf("%s %d×%d · %d FPS · GOP %d · %d kbps %s", v.Codec, v.Width, v.Height, v.FPS, v.GOP, v.Kbps, v.Mode)
}

type node struct {
	start xml.StartElement
	value string
	kids  []*node
}

func tree(b []byte) (*node, error) {
	root := new(node)
	s := []*node{root}
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := dec.Token()
		if e == io.EOF {
			return root, nil
		}
		if e != nil || len(s) > 64 {
			return nil, errors.New("设备 XML 格式无效")
		}
		p := s[len(s)-1]
		switch v := t.(type) {
		case xml.StartElement:
			n := &node{start: v.Copy()}
			p.kids = append(p.kids, n)
			s = append(s, n)
		case xml.CharData:
			p.value += string(v)
		case xml.EndElement:
			s = s[:len(s)-1]
		}
	}
}
func (n *node) all(name string) []*node {
	var out []*node
	if n != nil {
		for _, k := range n.kids {
			if k.start.Name.Local == name {
				out = append(out, k)
			} else {
				out = append(out, k.all(name)...)
			}
		}
	}
	return out
}
func (n *node) one(name string) *node {
	for _, k := range n.all(name) {
		return k
	}
	return nil
}
func (n *node) txt() string {
	if n == nil {
		return ""
	}
	return strings.TrimSpace(n.value)
}
func (n *node) num() int { v, _ := strconv.ParseFloat(n.txt(), 64); return int(v) }
func (n *node) attr(k string) string {
	if n != nil {
		for _, a := range n.start.Attr {
			if a.Name.Local == k {
				return a.Value
			}
		}
	}
	return ""
}
func (n *node) setAttr(k, v string) {
	for i, a := range n.start.Attr {
		if a.Name.Local == k {
			n.start.Attr[i].Value = v
			return
		}
	}
	n.start.Attr = append(n.start.Attr, xml.Attr{Name: xml.Name{Local: k}, Value: v})
}
func (n *node) emit(enc *xml.Encoder) error {
	s := n.start.Copy()
	s.Attr = nil
	for _, a := range n.start.Attr {
		if a.Name.Space != "xmlns" && a.Name.Local != "xmlns" {
			s.Attr = append(s.Attr, a)
		}
	}
	if e := enc.EncodeToken(s); e != nil {
		return e
	}
	if e := enc.EncodeToken(xml.CharData(n.value)); e != nil {
		return e
	}
	for _, c := range n.kids {
		if e := c.emit(enc); e != nil {
			return e
		}
	}
	return enc.EncodeToken(s.End())
}
func call(ctx context.Context, d Device, c Credentials, path, ns, op, body string) (*node, error) {
	b, e := soap(ctx, d, c, path, ns, op, body)
	if e != nil {
		return nil, e
	}
	return tree(b)
}
func service(ctx context.Context, d Device, c Credentials, ns string) (string, error) {
	r, e := call(ctx, d, c, "/onvif/device_service", devNS, "GetServices", "<IncludeCapability>false</IncludeCapability>")
	if e != nil {
		return "", e
	}
	for _, s := range r.all("Service") {
		if s.one("Namespace").txt() == ns && s.one("XAddr").txt() != "" {
			return s.one("XAddr").txt(), nil
		}
	}
	return "", errCapability
}

type encoderSession struct {
	path, ns string
	c        *node
}

func encoder(ctx context.Context, d Device, cr Credentials) (encoderSession, error) {
	p, e := service(ctx, d, cr, media2NS)
	ns := media2NS
	tag := "Configurations"
	op := "GetVideoEncoderConfigurations"
	body := ""
	if e != nil {
		if Blocked(d.IP) {
			return encoderSession{}, e
		}
		p, e = mediaPath(ctx, d, cr)
		if e != nil {
			return encoderSession{}, e
		}
		ns = mediaNS
		if d.Profile != "" {
			pr, e := call(ctx, d, cr, p, ns, "GetProfile", "<ProfileToken>"+esc(d.Profile)+"</ProfileToken>")
			if e != nil {
				return encoderSession{}, e
			}
			token := pr.one("VideoEncoderConfiguration").attr("token")
			if token == "" {
				return encoderSession{}, errCapability
			}
			op = "GetVideoEncoderConfiguration"
			tag = "Configuration"
			body = "<ConfigurationToken>" + esc(token) + "</ConfigurationToken>"
		}
	} else if d.Profile != "" {
		body = "<ProfileToken>" + esc(d.Profile) + "</ProfileToken>"
	}
	r, e := call(ctx, d, cr, p, ns, op, body)
	if e != nil {
		return encoderSession{}, e
	}
	n := r.one(tag)
	if n.attr("token") == "" {
		return encoderSession{}, errCapability
	}
	return encoderSession{p, ns, n}, nil
}
func (s encoderSession) reading() EncoderSettings {
	n := s.c
	v := EncoderSettings{Codec: n.one("Encoding").txt(), Width: n.one("Width").num(), Height: n.one("Height").num(), FPS: n.one("FrameRateLimit").num(), Kbps: n.one("BitrateLimit").num(), GOP: n.one("GovLength").num()}
	if s.ns == media2NS {
		v.GOP, _ = strconv.Atoi(n.attr("GovLength"))
		switch n.one("RateControl").attr("ConstantBitRate") {
		case "true", "1":
			v.Mode = "CBR"
		case "false", "0":
			v.Mode = "VBR"
		}
	}
	return v
}
func inRange(n *node, k string, v int) bool {
	for _, r := range n.all(k) {
		if r.one("Min") != nil && r.one("Max") != nil && v >= r.one("Min").num() && v <= r.one("Max").num() {
			return true
		}
	}
	return false
}
func resolution(n *node, v EncoderSettings) bool {
	for _, r := range n.all("ResolutionsAvailable") {
		if r.one("Width").num() == v.Width && r.one("Height").num() == v.Height {
			return true
		}
	}
	return false
}
func inList(s string, v int) bool {
	for _, p := range strings.Fields(s) {
		f, e := strconv.ParseFloat(p, 64)
		if e == nil && f == float64(v) {
			return true
		}
	}
	return false
}
func capability(s encoderSession, r *node, v EncoderSettings) *node {
	if s.ns == mediaNS {
		if v.Mode != "" || v.Codec != "H264" || s.reading().Codec != "H264" {
			return nil
		}
		opts := r.one("Options")
		h := opts.one("H264")
		if !resolution(h, v) || !inRange(h, "FrameRateRange", v.FPS) || !inRange(h, "GovLengthRange", v.GOP) {
			return nil
		}
		for _, o := range opts.all("H264") {
			if inRange(o, "BitrateRange", v.Kbps) {
				return o
			}
		}
		return nil
	}
	for _, o := range r.all("Options") {
		bounds := strings.Fields(o.attr("GovLengthRange"))
		if len(bounds) != 2 {
			continue
		}
		min, e1 := strconv.Atoi(bounds[0])
		max, e2 := strconv.Atoi(bounds[1])
		if e1 == nil && e2 == nil && v.Codec == o.one("Encoding").txt() && resolution(o, v) && v.GOP >= min && v.GOP <= max && inList(o.attr("FrameRatesSupported"), v.FPS) && inRange(o, "BitrateRange", v.Kbps) && (v.Mode != "CBR" || o.attr("ConstantBitRateSupported") == "true" || o.attr("ConstantBitRateSupported") == "1") {
			return o
		}
	}
	return nil
}
func setEncoder(ctx context.Context, d Device, c Credentials, v EncoderSettings) error {
	if !v.valid() {
		return errors.New("请核对编码、分辨率、帧率、GOP 和码率")
	}
	v.Codec = strings.ReplaceAll(v.Codec, ".", "")
	s, e := encoder(ctx, d, c)
	if e != nil {
		return e
	}
	n := s.c
	opts, e := call(ctx, d, c, s.path, s.ns, "GetVideoEncoderConfigurationOptions", "<ConfigurationToken>"+esc(n.attr("token"))+"</ConfigurationToken>")
	if e != nil {
		return e
	}
	o := capability(s, opts, v)
	if o == nil {
		return errors.New("设备没有声明支持这组编码挡位，已跳过修改")
	}
	old := s.reading()
	if old.Codec != v.Codec {
		profiles := strings.Fields(o.attr("ProfilesSupported"))
		if len(profiles) == 0 {
			return errCapability
		}
		n.setAttr("Profile", profiles[0])
	}
	for k, x := range map[string]string{"Encoding": v.Codec, "Width": strconv.Itoa(v.Width), "Height": strconv.Itoa(v.Height), "FrameRateLimit": strconv.Itoa(v.FPS), "BitrateLimit": strconv.Itoa(v.Kbps)} {
		child := n.one(k)
		if child == nil {
			return errCapability
		}
		child.value = x
	}
	if s.ns == media2NS {
		n.setAttr("GovLength", strconv.Itoa(v.GOP))
		if v.Mode != "" {
			n.one("RateControl").setAttr("ConstantBitRate", strconv.FormatBool(v.Mode == "CBR"))
		}
	} else {
		g := n.one("GovLength")
		if g == nil {
			return errCapability
		}
		g.value = strconv.Itoa(v.GOP)
	}
	n.start.Name.Local = "Configuration"
	n.start.Name.Space = s.ns
	var b bytes.Buffer
	en := xml.NewEncoder(&b)
	if e = n.emit(en); e != nil {
		return e
	}
	if e = en.Flush(); e != nil {
		return e
	}
	if s.ns == mediaNS {
		b.WriteString("<ForcePersistence>true</ForcePersistence>")
	}
	_, e = soap(ctx, d, c, s.path, s.ns, "SetVideoEncoderConfiguration", b.String())
	return e
}
func ReadTemplate(ctx context.Context, d Device, cr Credentials) (Change, error) {
	if _, e := d.Endpoint(); e != nil {
		return Change{}, e
	}
	out := Change{StartIP: d.IP}
	if path, err := mediaPath(ctx, d, cr); err == nil {
		prof, err := call(ctx, d, cr, path, mediaNS, "GetProfiles", "")
		if err == nil {
			for _, pr := range prof.all("Profiles") {
				if d.Profile != "" && pr.attr("token") != d.Profile {
					continue
				}
				source := pr.one("VideoSourceConfiguration").attr("token")
				if source != "" {
					osds, err := call(ctx, d, cr, path, mediaNS, "GetOSDs", "<ConfigurationToken>"+esc(source)+"</ConfigurationToken>")
					if err == nil {
						for _, item := range osds.all("OSDs") {
							t := item.one("TextString")
							if t.one("Type").txt() == "Plain" {
								out.Name = t.one("PlainText").txt()
								break
							}
						}
					}
				}
				break
			}
		}
	}
	out.Mask = previous(ctx, d, cr, "子网掩码")
	out.Gateway = previous(ctx, d, cr, "网关")
	s, e := encoder(ctx, d, cr)
	if e == nil {
		v := s.reading()
		if v.valid() {
			out.Encoder = &v
		}
	}
	if Blocked(d.IP) {
		return Change{}, errLocked
	}
	if out.Mask == "" && out.Gateway == "" && out.Name == "" && out.Encoder == nil {
		return Change{}, errors.New("没有读到可以留档的设备设置")
	}
	return out, nil
}
