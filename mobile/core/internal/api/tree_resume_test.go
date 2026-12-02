package api

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResumeFingerprintUsesValidatedTemplateContent(t *testing.T) {
	s := &Server{}
	raw := `{"schema":"netpulse.playbook/2","name":"现场续查","start":"a","nodes":[{"id":"a","type":"probe","title":"检查","action":"health","routes":[{"next":"end"}]},{"id":"end","type":"ending","title":"收尾","steps":["完成"]}]}`
	digest := func(body string) (any, error) {
		return s.handleTrees(httptest.NewRequest("POST", "/api/trees/digest", strings.NewReader(body)), "trees/digest")
	}
	a, err := digest(raw)
	if err != nil {
		t.Fatal(err)
	}
	b, err := digest(strings.ReplaceAll(raw, ",", ",\n"))
	if err != nil || a != b {
		t.Fatal("unstable fingerprint", a, b, err)
	}
	c, err := digest(strings.Replace(raw, "收尾", "人工复查", 1))
	if err != nil || c == a {
		t.Fatal("undetected edit", c, err)
	}
	_, err = digest(strings.Replace(raw, `"next":"end"`, `"next":"a"`, 1))
	if err == nil {
		t.Fatal("invalid tree accepted")
	}
}
