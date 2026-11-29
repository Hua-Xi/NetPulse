package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"strconv"
	"strings"
)

func Lens(ctx context.Context, d Device, cr Credentials, action string) error {
	if action != "zoomIn" && action != "zoomOut" && action != "focus" && action != "flip" {
		return errCapability
	}
	path, e := mediaPath(ctx, d, cr)
	if e != nil {
		return e
	}
	r, e := call(ctx, d, cr, path, mediaNS, "GetProfiles", "")
	if e != nil {
		return e
	}
	var pr *node
	for _, p := range r.all("Profiles") {
		if d.Profile == "" || d.Profile == p.attr("token") {
			pr = p
			break
		}
	}
	pt := pr.attr("token")
	src := pr.one("VideoSourceConfiguration")
	if pt == "" || src == nil {
		return errCapability
	}
	switch action {
	case "zoomIn", "zoomOut":
		ns := "http://www.onvif.org/ver20/ptz/wsdl"
		p, e := service(ctx, d, cr, ns)
		if e != nil {
			return e
		}
		token := pr.one("PTZConfiguration").attr("token")
		if token == "" {
			return errCapability
		}
		o, e := call(ctx, d, cr, p, ns, "GetConfigurationOptions", "<ConfigurationToken>"+esc(token)+"</ConfigurationToken>")
		if e != nil {
			return e
		}
		space := o.one("RelativeZoomTranslationSpace")
		if space == nil {
			return errCapability
		}
		v := 0.12
		if action == "zoomOut" {
			v = -v
		}
		min, e1 := strconv.ParseFloat(space.one("Min").txt(), 64)
		max, e2 := strconv.ParseFloat(space.one("Max").txt(), 64)
		if e1 != nil || e2 != nil || min > v || max < v {
			return errCapability
		}
		_, e = soap(ctx, d, cr, p, ns, "RelativeMove", "<ProfileToken>"+esc(pt)+"</ProfileToken><Translation><tt:Zoom x=\""+strconv.FormatFloat(v, 'f', 2, 64)+"\" space=\""+esc(space.one("URI").txt())+"\"/></Translation>")
		return e
	case "focus":
		ns := "http://www.onvif.org/ver20/imaging/wsdl"
		p, e := service(ctx, d, cr, ns)
		if e != nil {
			return e
		}
		source := src.one("SourceToken").txt()
		if source == "" {
			return errCapability
		}
		tok := "<VideoSourceToken>" + esc(source) + "</VideoSourceToken>"
		opts, e := call(ctx, d, cr, p, ns, "GetOptions", tok)
		if e != nil {
			return e
		}
		for _, m := range opts.all("AutoFocusModes") {
			if m.txt() == "AUTO" {
				_, e = soap(ctx, d, cr, p, ns, "SetImagingSettings", tok+"<ImagingSettings><tt:Focus><tt:AutoFocusMode>AUTO</tt:AutoFocusMode></tt:Focus></ImagingSettings>")
				return e
			}
		}
		return errCapability
	default:
		token := src.attr("token")
		if token == "" {
			return errCapability
		}
		opts, e := call(ctx, d, cr, path, mediaNS, "GetVideoSourceConfigurationOptions", "<ConfigurationToken>"+esc(token)+"</ConfigurationToken>")
		if e != nil {
			return e
		}
		rot := opts.one("Rotate")
		ok := false
		for _, m := range rot.all("Mode") {
			if strings.Contains(" "+m.txt()+" ", " ON ") {
				ok = true
			}
		}
		if !ok {
			return errCapability
		}
		ok = false
		for _, v := range rot.all("Items") {
			if inList(v.txt(), 180) {
				ok = true
			}
		}
		if !ok {
			return errCapability
		}
		cfg, e := call(ctx, d, cr, path, mediaNS, "GetVideoSourceConfiguration", "<ConfigurationToken>"+esc(token)+"</ConfigurationToken>")
		if e != nil {
			return e
		}
		n := cfg.one("Configuration")
		if n == nil || n.attr("token") != token {
			return errCapability
		}
		extension := n.one("Extension")
		const tt = "http://www.onvif.org/ver10/schema"
		add := func(parent *node, key string) *node {
			x := &node{start: xml.StartElement{Name: xml.Name{Space: tt, Local: key}}}
			parent.kids = append(parent.kids, x)
			return x
		}
		if extension == nil {
			extension = add(n, "Extension")
		}
		rot = extension.one("Rotate")
		if rot == nil {
			rot = add(extension, "Rotate")
		}
		for _, x := range [][2]string{{"Mode", "ON"}, {"Degree", "180"}} {
			v := rot.one(x[0])
			if v == nil {
				v = add(rot, x[0])
			}
			v.value = x[1]
		}
		var b bytes.Buffer
		enc := xml.NewEncoder(&b)
		if e = n.emit(enc); e != nil {
			return e
		}
		if e = enc.Flush(); e != nil {
			return e
		}
		_, e = soap(ctx, d, cr, path, mediaNS, "SetVideoSourceConfiguration", b.String()+"<ForcePersistence>true</ForcePersistence>")
		return e
	}
}
