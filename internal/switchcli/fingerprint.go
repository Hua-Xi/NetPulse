package switchcli

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

type Identity struct {
	Vendor string `json:"vendor"`
	Family string `json:"family"`
	Model  string `json:"model"`
}

type signature struct {
	vendor, family string
	banner, model  *regexp.Regexp
}

func expression(s string) *regexp.Regexp { return regexp.MustCompile("(?i)" + s) }

var signatures = []signature{
	{"h3c", "Comware", expression(`\b(?:H3C|Comware)\b`), expression(`\b(?:S|LS-)[0-9]{4}[\w.-]*`)},
	{"huawei", "VRP", expression(`\b(?:Huawei|VRP)\b`), expression(`\b(?:S|CE|CloudEngine\s*)[0-9]{4}[\w.-]*`)},
	{"ruijie", "RGOS", expression(`\b(?:Ruijie|RGOS|RG-S\d+)`), expression(`\bRG-[A-Z]*\d[\w.-]*`)},
	{"cisco", "IOS", expression(`\bCisco\b`), expression(`\b(?:WS-C|C|IE-)[0-9]{3,}[\w.-]*`)},
	{"tplink", "TP-Link 商用", expression(`\b(?:TP[- ]?LINK|JetStream|Omada)\b`), expression(`\b(?:TL-)?(?:SG|SX|SL)[0-9]{3,}[\w.-]*`)},
	{"zte", "ZXR10", expression(`\b(?:ZXR10|ZTE)\b`), expression(`\bZXR10[ -]+(?:[A-Z]?\d[\w.-]*)`)},
}
var ansi = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")
var version = expression(`(?:comware[^\r\n]*?(?:version| v)|comware\s*)([57])\b|comware[^\r\n]*?version\s+([57])\.`)
var bootPrompt = expression(`^boot[>#]|bootrom|bootware|bootload|loader|rommon|^switch:|^grub|^u-boot|^(?:user(?:name)?|login|password)[>:]`)
var cliPrompt = regexp.MustCompile(`(?m)^\s*(?:<[\w.:-]+>|[\w.:-]+(?:\([\w-]+\))?[>#])\s*$`)

func Identify(text string) Identity {
	text = ansi.ReplaceAllString(text, "")
	for _, s := range signatures {
		if !s.banner.MatchString(text) {
			continue
		}
		id := Identity{s.vendor, s.family, strings.TrimRight(s.model.FindString(text), ".,")}
		if s.vendor == "h3c" {
			if m := version.FindStringSubmatch(text); m != nil {
				id.Family += " V" + m[1] + m[2]
			}
		}
		return id
	}
	return Identity{}
}

// Identify reads version only when an operational prompt is visible. Never type into login or boot prompts.
func (s *Session) Identify(ctx context.Context) (Identity, error) {
	s.command.Lock()
	defer s.command.Unlock()
	if s.identity.Vendor != "" {
		return s.identity, nil
	}
	v := s.View(0)
	cleaned := strings.TrimSpace(ansi.ReplaceAllString(v.Text, ""))
	lines := strings.Split(cleaned, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if v.Closed || bootPrompt.MatchString(last) || !cliPrompt.MatchString(last) {
		return Identity{}, errors.New("登录设备并看到命令提示符后再识别型号")
	}
	base := Identify(cleaned)
	if base.Model != "" && (base.Vendor != "h3c" || base.Family != "Comware") {
		s.identity = base
		return base, nil
	}
	cmds := []string{"show version", "display version"}
	if strings.HasPrefix(last, "<") || base.Vendor == "huawei" || base.Vendor == "h3c" {
		cmds[0], cmds[1] = cmds[1], cmds[0]
	}
	if base.Vendor == "tplink" {
		cmds = append(cmds, "show system-info")
	}
	for _, cmd := range cmds {
		v := s.View(0)
		lines := strings.Split(strings.TrimSpace(ansi.ReplaceAllString(v.Text, "")), "\n")
		tail := strings.TrimSpace(lines[len(lines)-1])
		if bootPrompt.MatchString(tail) || !cliPrompt.MatchString(tail) {
			break
		}
		out, err := s.executeLocked(ctx, []string{cmd}, false)
		if err != nil {
			if ctx.Err() != nil {
				return base, ctx.Err()
			}
			if s.View(0).Closed {
				return base, err
			}
			continue
		}
		id := Identify(out)
		if id.Vendor != "" {
			s.identity = id
			return id, nil
		}
	}
	if base.Vendor == "" {
		return base, errors.New("没有读到型号，请手动选择厂商")
	}
	s.identity = base
	return base, nil
}
