package ai

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var credentialText = regexp.MustCompile(`(?i)(?:bearer\s+|(?:api[_ -]?key|access[_ -]?token|authorization|password|secret)\s*[:=]\s*["']?)[^\s,;"']+|(?:sk-|AIza)[A-Za-z0-9_*-]{6,}`)

func providerError(code int, body []byte, key string) error {
	basic := fmt.Errorf("AI 服务返回 HTTP %d", code)
	if code < 400 || code > 599 || len(body) > 16384 {
		return basic
	}
	var response struct{ Error struct{ Message string } }
	if json.Unmarshal(body, &response) != nil {
		return basic
	}
	msg := response.Error.Message
	if key != "" {
		for _, repr := range []string{key, url.QueryEscape(key), url.PathEscape(key), base64.StdEncoding.EncodeToString([]byte(key))} {
			msg = strings.ReplaceAll(msg, repr, "[密钥已隐藏]")
		}
	}
	msg = credentialText.ReplaceAllString(msg, "[凭据已隐藏]")
	msg = NewMasker(nil).Mask(msg)
	msg = strings.Join(strings.FieldsFunc(msg, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }), " ")
	if msg == "" {
		return basic
	}
	chars := []rune(msg)
	if len(chars) > 180 {
		msg = string(chars[:180]) + "…"
	}
	return fmt.Errorf("%w · %s", basic, msg)
}
