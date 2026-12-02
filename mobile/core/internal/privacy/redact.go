package privacy

import (
	"net"
	"regexp"
	"strings"
)

var (
	marker     = regexp.MustCompile(`(?i)-----BEGIN [^-]*PRIVATE KEY-----`)
	labeled    = regexp.MustCompile(`(?i)(?:authorization|bearer|密[码钥]|口令|令牌|账号|账户|用户名|无线名称|主机名|点位名|现场名|ssid|host(?:name)?|user(?:[ _-]?name)?|login|api[ _-]?key|passwd|password|access[ _-]?token|community|secret|cookie|token|bssid)\s*(?:[:：=]|是|为|\s)\s*[^\r\n，。；;]*`)
	basicAuth  = regexp.MustCompile(`(?i)\bbasic\s+[a-z0-9+/=_-]{6,}`)
	keyPattern = regexp.MustCompile(`(?i)\b(?:sk-|sk_|AIza|ghp_|github_pat_|eyJ)[a-zA-Z0-9._-]{6,}`)
	urlPattern = regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s，。；、<>]+`)
	macPattern = regexp.MustCompile(`(?i)\b(?:[0-9a-f]{2}[:-]){5}[0-9a-f]{2}\b|\b[0-9a-f]{4}(?:\.[0-9a-f]{4}){2}\b`)
	ipPattern  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	hexAddress = regexp.MustCompile(`[a-fA-F0-9:]*:[a-fA-F0-9:.]+(?:%[a-zA-Z0-9_-]+)?`)
	domain     = regexp.MustCompile(`(?i)\b(?:[a-z0-9_+-]+@)?(?:[a-z0-9_-]+\.)+[a-z][a-z0-9-]+\b`)
)

func Redact(text string) string {
	if marker.MatchString(text) {
		return "已移除含私钥的内容"
	}
	text = CredentialSafe(text)
	text = macPattern.ReplaceAllString(text, "[设备]")
	text = hexAddress.ReplaceAllStringFunc(text, func(v string) string {
		if ip := net.ParseIP(strings.Split(v, "%")[0]); ip != nil {
			return "[地址]"
		}
		return v
	})
	text = ipPattern.ReplaceAllString(text, "[地址]")
	return domain.ReplaceAllString(text, "[主机]")
}

func CredentialSafe(s string) string {
	if marker.MatchString(s) {
		return "[已隐藏]"
	}
	s = basicAuth.ReplaceAllString(s, "[认证]")
	s = keyPattern.ReplaceAllString(s, "[密钥]")
	s = labeled.ReplaceAllString(s, "[已隐藏]")
	return urlPattern.ReplaceAllString(s, "[地址]")
}
