package cctv

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type credentials struct{ User, Password string }
type auth struct {
	challenge string
	count     int
}

var params = regexp.MustCompile(`(?i)([a-z0-9_-]+)\s*=\s*("(?:[^"\\]|\\.)*"|[^,\s]+)`)

func (a *auth) header(cred credentials, method, uri string) (string, error) {
	if a.challenge == "" {
		return "", nil
	}
	scheme, options, _ := strings.Cut(a.challenge, " ")
	if strings.EqualFold(scheme, "basic") {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(cred.User+":"+cred.Password)), nil
	}
	invalid := errors.New("摄像头鉴权方式不受支持")
	if !strings.EqualFold(scheme, "digest") {
		return "", invalid
	}
	m := map[string]string{}
	for _, p := range params.FindAllStringSubmatch(options, -1) {
		v := p[2]
		if strings.HasPrefix(v, "\"") {
			v, _ = strconv.Unquote(v)
		}
		m[strings.ToLower(p[1])] = v
	}
	algo := strings.ToUpper(m["algorithm"])
	if algo == "" {
		algo = "MD5"
	}
	if algo != "MD5" && algo != "SHA-256" || m["nonce"] == "" {
		return "", invalid
	}
	hash := func(s string) string {
		if algo == "MD5" {
			h := md5.Sum([]byte(s))
			return hex.EncodeToString(h[:])
		}
		h := sha256.Sum256([]byte(s))
		return hex.EncodeToString(h[:])
	}
	h1 := hash(cred.User + ":" + m["realm"] + ":" + cred.Password)
	h2 := hash(method + ":" + uri)
	material := h1 + ":" + m["nonce"] + ":"
	extra := ""
	if m["qop"] != "" {
		supported := false
		for _, q := range strings.Split(m["qop"], ",") {
			if strings.TrimSpace(q) == "auth" {
				supported = true
			}
		}
		if !supported {
			return "", invalid
		}
		var b [12]byte
		if _, e := rand.Read(b[:]); e != nil {
			return "", invalid
		}
		cn := hex.EncodeToString(b[:])
		a.count++
		nc := fmt.Sprintf("%08x", a.count)
		material += nc + ":" + cn + ":auth:"
		extra = fmt.Sprintf(", qop=auth, nc=%s, cnonce=%q", nc, cn)
	}
	if op := m["opaque"]; op != "" {
		extra += ", opaque=" + strconv.Quote(op)
	}
	return fmt.Sprintf("Digest username=%q, realm=%q, nonce=%q, uri=%q, response=%q, algorithm=%s%s", cred.User, m["realm"], m["nonce"], uri, hash(material+h2), algo, extra), nil
}
