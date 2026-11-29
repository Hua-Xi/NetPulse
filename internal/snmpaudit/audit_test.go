package snmpaudit

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func unsigned(tag byte, n uint64) atom {
	var b [8]byte
	for i := 7; i >= 0; i-- {
		b[i] = byte(n)
		n >>= 8
	}
	p := bytes.TrimLeft(b[:], "\x00")
	if len(p) == 0 {
		p = []byte{0}
	}
	return atom{tag: tag, b: p}
}
func signed(n int) atom { x := stream(integer(n)); v, _ := x.take(); return v }
func TestLoopbackReadOnlyUDP(t *testing.T) {
	sock, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	end := make(chan struct{})
	defer func() { sock.Close(); <-end }()
	key := []byte("test-private-community")
	var calls atomic.Int32
	go func() {
		defer close(end)
		b := make([]byte, 65535)
		seen := map[string]int{}
		for {
			n, from, e := sock.ReadFromUDP(b)
			if e != nil {
				return
			}
			outer := stream(b[:n])
			m, e := outer.next(48)
			if e != nil {
				return
			}
			_, _ = m.next(2)
			comm, _ := m.next(4)
			p, e := m.next(0xa5)
			if e != nil || !bytes.Equal(comm, key) {
				return
			}
			id, _ := p.next(2)
			_, _ = p.next(2)
			_, _ = p.next(2)
			vs, _ := p.next(48)
			row, _ := vs.next(48)
			oid, _ := row.next(6)
			root, _ := oidString(oid)
			seen[root]++
			calls.Add(1)
			var val atom
			idx := "1"
			switch root {
			case pse + "6":
				idx = "1.2"
				val = signed(3)
			case mainPSE + "2":
				val = signed(50)
			case mainPSE + "4":
				val = signed(25)
			case h3cWatts:
				idx = "1.2"
				val = signed(8450)
			case ifEntry + "8":
				val = signed(1)
			case ifX + "1":
				val = atom{tag: 4, b: key}
			case ifX + "15":
				val = unsigned(0x42, 1000)
			case ifX + "6", ifX + "10":
				val = unsigned(0x46, uint64(seen[root])*50000)
			case ifEntry + "14":
				val = unsigned(0x41, uint64(seen[root]))
			case "1.3.6.1.2.1.25.3.3.1.2":
				val = signed(96)
			case "1.3.6.1.2.1.1.2":
				idx = "0"
				encoded := stream(oidBytes("1.3.6.1.4.1.25506.1"))
				val, _ = encoded.take()
			case "1.3.6.1.4.1.25506.2.70.1.1.1.12":
				val = signed(-2300)
			}
			var bindings [][]byte
			if val.tag != 0 {
				bindings = append(bindings, sequence(48, oidBytes(root+"."+idx), tlv(val.tag, val.b)))
			}
			bindings = append(bindings, sequence(48, oidBytes(root), tlv(0x82, nil)))
			packet := sequence(48, integer(1), tlv(4, comm), sequence(0xa2, tlv(2, id), integer(0), integer(0), sequence(48, bindings...)))
			_, _ = sock.WriteToUDP(packet, from)
		}
	}()
	ctx := context.Background()
	dir := t.TempDir()
	db, e := storage.Open(filepath.Join(dir, "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	r, e := runAt(ctx, db, "127.0.0.1", string(key), sock.LocalAddr().(*net.UDPAddr).Port, 20*time.Millisecond)
	if e != nil || calls.Load() < 20 || len(r.Ports) != 1 || r.Ports[0].InMbps == nil || *r.Ports[0].InMbps <= 0 || len(r.Ports[0].Faults) != 1 || *r.Ports[0].Faults[0].Growth != 1 || len(r.CPU) != 1 || r.CPU[0].Level != "红牌" || len(r.Optics) != 1 || !r.Optics[0].Weak {
		t.Fatal(r, e)
	}
	if len(r.PoE.Ports) != 1 || r.PoE.Ports[0].State != "Delivering" || *r.PoE.Ports[0].Watts != 8.45 || *r.PoE.Budgets[0].Percent != 50 {
		t.Fatal(r.PoE)
	}
	slot := vault.Slot{Namespace: "snmp", Name: "127.0.0.1"}
	saved, e := slot.Get(ctx, db)
	if e != nil || !bytes.Equal(saved, key) {
		t.Fatal("missing protected SNMP credential")
	}
	proj, e := db.Project(ctx, "default")
	if e != nil {
		t.Fatal(e)
	}
	bundle, e := projectio.Export(ctx, db, proj)
	if e != nil || bytes.Contains(bundle, key) || bytes.Contains(bundle, []byte("vault-snmp")) {
		t.Fatal("credential export")
	}
	_, e = runAt(ctx, db, "127.0.0.1", "", sock.LocalAddr().(*net.UDPAddr).Port, 20*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "history.db*"))
	for _, file := range files {
		data, e := os.ReadFile(file)
		if e != nil || bytes.Contains(data, key) {
			t.Fatal("cleartext credential in database")
		}
	}
	out, _ := json.Marshal(r)
	if bytes.Contains(out, key) {
		t.Fatal("credential in report")
	}
}
func TestCounterResetMissingAndLinkSpeed(t *testing.T) {
	t0 := time.Now()
	v := unsigned(0x41, 0xfffffffe)
	w := unsigned(0x41, 5)
	v.at = t0
	w.at = t0.Add(time.Second)
	if d, ok := delta(v, w); !ok || d != 7 {
		t.Fatal("rollover")
	}
	if rate(v, w, 100000) != nil {
		t.Fatal("ambiguous counter wrap")
	}
	if _, ok := delta(unsigned(0x46, 88), unsigned(0x46, 2)); ok {
		t.Fatal("reset reported as growth")
	}
	a := tables{ifEntry + "8": {"1": signed(1), "2": signed(1)}, ifX + "15": {"1": unsigned(0x42, 100), "2": unsigned(0x42, 1000)}}
	p := summarize(a, tables{})
	if len(p[0].Flags) != 1 || p[0].Utilization != nil {
		t.Fatal(p)
	}
	for _, name := range []string{"2011", "4881", "9", "25506"} {
		r := Report{}
		walk := func(ctx context.Context, k string) (column, error) {
			if k == "1.3.6.1.2.1.1.2" {
				raw := stream(oidBytes("1.3.6.1.4.1." + name + ".1"))
				v, _ := raw.take()
				return column{"0": v}, nil
			}
			return column{}, nil
		}
		if e := readSensors(&r, walk, context.Background()); e != nil || len(r.Optics) != 0 || !strings.Contains(r.DDM, "未开放") {
			t.Fatal(r, e)
		}
	}
}
func TestBadWireAndCancellation(t *testing.T) {
	for i := 0; i < 40; i++ {
		b := bytes.Repeat([]byte{255}, i)
		if _, e := response(b, []byte("c"), 1); e == nil {
			t.Fatal(i)
		}
	}
	sock, e := net.ListenPacket("udp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer sock.Close()
	_, s, _ := net.SplitHostPort(sock.LocalAddr().String())
	p, _ := strconv.Atoi(s)
	ctx, stop := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, stop)
	start := time.Now()
	_, e = audit(ctx, "127.0.0.1", p, []byte("test"), time.Second)
	if e == nil || time.Since(start) > time.Second {
		t.Fatal(e)
	}
}

func TestVendorOpticalUnitsAndMissingData(t *testing.T) {
	for _, tc := range []struct {
		enterprise, root, col string
		raw                   int
		want                  float64
	}{
		{"2011", "1.3.6.1.4.1.2011.5.25.31.1.1.3.1.", "8", -2198, -21.98},
		{"25506", "1.3.6.1.4.1.25506.2.70.1.1.1.", "9", -300, -3},
		{"4881", "1.3.6.1.4.1.4881.1.1.10.2.105.1.1.1.", "76", -2010, -20.1},
		{"9", "1.3.6.1.4.1.9.9.91.1.1.1.1.", "4", 100, -10},
	} {
		oid := stream(oidBytes("1.3.6.1.4.1." + tc.enterprise + ".1"))
		v, _ := oid.take()
		walk := func(_ context.Context, k string) (column, error) {
			if k == "1.3.6.1.2.1.1.2" {
				return column{"0": v}, nil
			}
			if k == tc.root+tc.col {
				return column{"8": signed(tc.raw)}, nil
			}
			if tc.enterprise == "9" {
				if k == "1.3.6.1.2.1.47.1.1.1.1.7" {
					return column{"8": {tag: 4, b: []byte("Te1 RX optical power")}}, nil
				}
				for col, n := range map[string]int{"1": 6, "2": 7, "3": 0, "5": 1} {
					if k == tc.root+col {
						return column{"8": signed(n)}, nil
					}
				}
			}
			return column{}, nil
		}
		var r Report
		if e := readSensors(&r, walk, context.Background()); e != nil || len(r.Optics) != 1 || r.Optics[0].DBm != tc.want {
			t.Fatal(tc, r, e)
		}
	}
}
