package cctvrtsp

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Read the camera's challenge; never discover credentials or cycle through passwords.
type auth struct {
	user, pass, scheme, realm, nonce, opaque, algo, qop, cnonce string
	count                                                       uint32
}

var errAuth = errors.New("设备认证失败，已暂停对这台设备的请求")

func headerSafe(v string) bool { return len(v) <= 2048 && !strings.ContainsFunc(v, unicode.IsControl) }

func fields(raw string) (map[string]string, bool) {
	m := map[string]string{}
	for raw != "" {
		raw = strings.TrimSpace(raw)
		i := strings.IndexByte(raw, '=')
		if i <= 0 {
			return nil, false
		}
		k := strings.ToLower(strings.TrimSpace(raw[:i]))
		raw = strings.TrimSpace(raw[i+1:])
		if !headerSafe(k) || strings.ContainsAny(k, " ,") {
			return nil, false
		}
		var value string
		if strings.HasPrefix(raw, "\"") {
			j := 1
			escaped := false
			for ; j < len(raw); j++ {
				if escaped {
					escaped = false
					continue
				}
				if raw[j] == '\\' {
					escaped = true
					continue
				}
				if raw[j] == '"' {
					break
				}
			}
			if j == len(raw) {
				return nil, false
			}
			var err error
			value, err = strconv.Unquote(raw[:j+1])
			if err != nil {
				return nil, false
			}
			raw = strings.TrimSpace(raw[j+1:])
		} else {
			j := strings.IndexByte(raw, ',')
			if j < 0 {
				j = len(raw)
			}
			value = strings.TrimSpace(raw[:j])
			raw = raw[j:]
		}
		if _, exists := m[k]; exists || !headerSafe(value) {
			return nil, false
		}
		m[k] = value
		if raw != "" {
			if raw[0] != ',' {
				return nil, false
			}
			raw = raw[1:]
		}
	}
	return m, true
}

func (a *auth) challenge(hdr string) error {
	scheme, params, _ := strings.Cut(hdr, " ")
	*a = auth{user: a.user, pass: a.pass, scheme: strings.ToLower(scheme)}
	if a.scheme == "basic" {
		return nil
	}
	unsupported := errors.New("设备要求的 RTSP 认证方式不受支持")
	if a.scheme != "digest" {
		return unsupported
	}
	p, ok := fields(params)
	if !ok || p["realm"] == "" || p["nonce"] == "" {
		return unsupported
	}
	a.realm, a.nonce, a.opaque, a.algo = p["realm"], p["nonce"], p["opaque"], strings.ToUpper(p["algorithm"])
	if a.algo == "" {
		a.algo = "MD5"
	}
	if a.algo != "MD5" && a.algo != "SHA-256" {
		return unsupported
	}
	if q := p["qop"]; q != "" {
		for _, t := range strings.Split(q, ",") {
			if strings.EqualFold(strings.TrimSpace(t), "auth") {
				a.qop = "auth"
			}
		}
		if a.qop == "" {
			return unsupported
		}
	}
	var salt [12]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return err
	}
	a.cnonce = hex.EncodeToString(salt[:])
	return nil
}

func (a *auth) authorization(method, uri string) string {
	switch a.scheme {
	case "":
		return ""
	case "basic":
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(a.user+":"+a.pass))
	}
	hash := func(s string) string {
		if a.algo == "SHA-256" {
			v := sha256.Sum256([]byte(s))
			return hex.EncodeToString(v[:])
		}
		v := md5.Sum([]byte(s))
		return hex.EncodeToString(v[:])
	}
	a.count++
	nc := fmt.Sprintf("%08x", a.count)
	h1 := hash(a.user + ":" + a.realm + ":" + a.pass)
	h2 := hash(method + ":" + uri)
	middle := a.nonce
	extra := ""
	if a.qop != "" {
		middle += ":" + nc + ":" + a.cnonce + ":auth"
		extra = ", qop=auth, nc=" + nc + ", cnonce=" + strconv.Quote(a.cnonce)
	}
	resp := hash(h1 + ":" + middle + ":" + h2)
	if a.opaque != "" {
		extra += ", opaque=" + strconv.Quote(a.opaque)
	}
	return "Digest username=" + strconv.Quote(a.user) + ", realm=" + strconv.Quote(a.realm) + ", nonce=" + strconv.Quote(a.nonce) + ", uri=" + strconv.Quote(uri) + ", response=" + strconv.Quote(resp) + ", algorithm=" + a.algo + extra
}
