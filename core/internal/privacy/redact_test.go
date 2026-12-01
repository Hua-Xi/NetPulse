package privacy

import (
	"strings"
	"testing"
)

func TestExternalData(t *testing.T) {
	raw := "硬件 00:11:22:33:44:55 及 aabb.ccdd.eeff；地址 192.168.1.20、fe80::114%wlan0、router.lan、https://u:p@10.1.2.3；SSID=Guest Home；token: hidden-token；密码：秘密；sk-123456789。 TLS 失败，username=admin0，密码为abcxyz。Basic ZG90OmRvdA==；Authorization: Bearer AQ-Test。"
	safe := Redact(raw)
	for _, id := range []string{"00:11", "aabb.", "192.168", "fe80", "router.lan", "u:p", "Guest", "hidden-token", "秘密", "sk-12345", "admin0", "abcxyz", "ZG90", "AQ-Test"} {
		if strings.Contains(safe, id) {
			t.Fatal(id, safe)
		}
	}
	if Redact(safe) != safe {
		t.Fatal("preview would change after confirmation")
	}
}
