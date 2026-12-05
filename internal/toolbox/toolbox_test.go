package toolbox

import (
	"bytes"
	"context"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestFormatsMagicAndSubnet(t *testing.T) {
	for _, s := range []string{"00:11:22:aa:bb:cc", "0011-22aa-bbcc", "0011.22aa.bbcc", "001122AABBCC"} {
		f, e := MAC(s)
		if e != nil || f.Plain != "001122AABBCC" {
			t.Fatal(f, e)
		}
		b, e := Magic(s)
		if e != nil || len(b) != 102 || !bytes.Equal(b[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(b[6:], bytes.Repeat([]byte{0, 17, 34, 170, 187, 204}, 16)) {
			t.Fatal(b, e)
		}
	}
	for _, s := range []string{"ff:ff:ff:ff:ff:ff", "000000000000", "malformed"} {
		if _, e := Magic(s); e == nil {
			t.Fatal(s)
		}
	}
	for _, c := range []struct {
		ip   string
		b    int
		n    int
		last string
	}{{"10.1.1.98/24", 26, 4, "10.1.1.255"}, {"::/0", 0, 1, "ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"}, {"192.0.2.1/32", 32, 1, "192.0.2.1"}} {
		v, e := CIDR(c.ip, c.b)
		if e != nil || len(v.Parts) != c.n || v.Last != c.last {
			t.Fatal(v, e)
		}
	}
	for _, b := range []int{-1, 7, 24, 65} {
		if _, e := CIDR("10.0.0.0/8", b); e == nil {
			t.Fatal(b)
		}
	}
}
func TestHostsParsing(t *testing.T) {
	v, e := Hosts(strings.NewReader("# local\n127.0.0.1 localhost\n192.0.2.1 localhost x # note\n192.0.2.2 x\nBAD\n"))
	if e != nil || len(v) != 5 || !strings.Contains(v[1].Note, "异常") || !strings.Contains(v[3].Note, "同名") {
		t.Fatal(v, e)
	}
}
func TestLocalListenerPID(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows extended tables")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	u, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer u.Close()
	ps, e := LocalPorts(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	tcp, udp := false, false
	for _, p := range ps {
		if p.PID == os.Getpid() && p.Process != "" {
			tcp = tcp || p.Port == l.Addr().(*net.TCPAddr).Port && p.Protocol == "TCP"
			udp = udp || p.Port == u.LocalAddr().(*net.UDPAddr).Port && p.Protocol == "UDP"
		}
	}
	if !tcp || !udp {
		t.Fatal(tcp, udp)
	}
}

func TestCIDRNormalizesFullwidthAndSlashSpacing(t *testing.T) {
	for _, input := range []string{"192.168.10.5 / 26", "192.168.10.5／26", "　１９２。１６８．１０．５　／　２６　"} {
		n, err := CIDR(input, 0)
		if err != nil || n.Prefix != "192.168.10.0/26" || n.Last != "192.168.10.63" || n.Addresses != "64" {
			t.Fatalf("%q: %v (%v)", input, n, err)
		}
	}
	if _, err := CIDR("192.168.10.5 / 2 6", 0); err == nil || !strings.HasPrefix(err.Error(), "请输入有效的 IP/前缀长度") {
		t.Fatalf("expected localized format error, got %v", err)
	}
}
