package snmpaudit

import (
	"bytes"
	"context"
	"errors"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type mockPDU struct {
	version, id int
	tag         byte
	key         []byte
	oid         string
	value       atom
}

func parsePDU(raw []byte) (mockPDU, error) {
	var q mockPDU
	top := stream(raw)
	msg, err := top.next(48)
	if err != nil {
		return q, err
	}
	version, err := msg.take()
	if err != nil {
		return q, err
	}
	v, ok := version.signed()
	if !ok {
		return q, invalid
	}
	q.version = int(v)
	q.key, err = msg.next(4)
	if err != nil {
		return q, err
	}
	pdu, err := msg.take()
	if err != nil {
		return q, err
	}
	q.tag = pdu.tag
	body := stream(pdu.b)
	id, err := body.take()
	if err != nil {
		return q, err
	}
	i, ok := id.signed()
	if !ok {
		return q, invalid
	}
	q.id = int(i)
	if _, err = body.next(2); err != nil {
		return q, err
	}
	if _, err = body.next(2); err != nil {
		return q, err
	}
	list, err := body.next(48)
	if err != nil {
		return q, err
	}
	entry, err := list.next(48)
	if err != nil || len(list) != 0 {
		return q, invalid
	}
	obj, err := entry.next(6)
	if err != nil {
		return q, err
	}
	q.oid, err = oidString(obj)
	if err != nil {
		return q, err
	}
	q.value, err = entry.take()
	return q, err
}

func (q mockPDU) reply(errCode int, oid string, a atom) []byte {
	return sequence(48, integer(q.version), tlv(4, q.key), sequence(0xa2, integer(q.id), integer(errCode), integer(0), sequence(48, sequence(48, oidBytes(oid), tlv(a.tag, a.b)))))
}

func serveUDP(t *testing.T, handle func(mockPDU) []byte) (*net.UDPAddr, func()) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 65535)
		for {
			n, from, e := conn.ReadFromUDP(buf)
			if e != nil {
				return
			}
			q, e := parsePDU(buf[:n])
			if e != nil {
				t.Errorf("invalid mock request: %v", e)
				return
			}
			if b := handle(q); b != nil {
				conn.WriteToUDP(b, from)
			}
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr), func() { conn.Close(); <-done }
}

const adminTestOID = pse + "3.1.9"

type mockPSE struct {
	mu            sync.Mutex
	state         int
	trace         []string
	dropOffReply  bool
	refuseRestore int
	offSeen       chan struct{}
	version       int
}

func (d *mockPSE) handle(t *testing.T, q mockPDU) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	if q.oid != adminTestOID || !bytes.Equal(q.key, []byte("authorized")) || q.version != d.version {
		t.Error("cycle requested unexpected port, community or version")
		return nil
	}
	switch q.tag {
	case 0xa0:
		d.trace = append(d.trace, "get")
	case 0xa3:
		n, ok := q.value.signed()
		if !ok || (n != 1 && n != 2) {
			t.Error("invalid PSE admin value")
			return nil
		}
		d.trace = append(d.trace, "set"+strconv.FormatInt(n, 10))
		if n == 1 && d.refuseRestore > 0 {
			d.refuseRestore--
			return q.reply(17, q.oid, q.value)
		}
		d.state = int(n)
		if n == 2 {
			if d.offSeen != nil {
				close(d.offSeen)
				d.offSeen = nil
			}
			if d.dropOffReply {
				return nil
			}
		}
	default:
		t.Error("unexpected cycle PDU")
	}
	return q.reply(0, q.oid, signed(d.state))
}

func TestCycleUDP(t *testing.T) {
	for _, tc := range []struct {
		name        string
		initial     int
		lost        bool
		refused     int
		errContains string
		trace       []string
		version     int
	}{
		{"normal-v2c", 1, false, 0, "", []string{"get", "set2", "get", "set1", "get"}, 1},
		{"normal-v1", 1, false, 0, "", []string{"get", "set2", "get", "set1", "get"}, 0},
		{"initially-disabled", 2, false, 0, "原本未启用", []string{"get"}, 1},
		{"lost-disable-reply", 1, true, 0, "恢复启用", []string{"get", "set2", "set1", "get"}, 1},
		{"first-restore-denied", 1, false, 1, "", []string{"get", "set2", "get", "set1", "get", "set1", "get"}, 1},
		{"restore-exhausted", 1, false, 3, "请立即", []string{"get", "set2", "get", "set1", "get", "set1", "get", "set1", "get"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &mockPSE{state: tc.initial, dropOffReply: tc.lost, refuseRestore: tc.refused, version: tc.version}
			addr, stop := serveUDP(t, func(q mockPDU) []byte { return d.handle(t, q) })
			p := powerControl{addr.String(), []byte("authorized"), tc.version, adminTestOID, 200 * time.Millisecond}
			err := cycleAt(context.Background(), p, 2*time.Millisecond)
			stop()
			if tc.errContains == "" && err != nil || tc.errContains != "" && (err == nil || !strings.Contains(err.Error(), tc.errContains)) {
				t.Fatalf("unexpected result %v", err)
			}
			if !reflect.DeepEqual(d.trace, tc.trace) {
				t.Errorf("got %v, expected %v", d.trace, tc.trace)
			}
		})
	}
}

func TestInterruptedCycleRestoresAndRejectsOverlap(t *testing.T) {
	seen := make(chan struct{})
	d := &mockPSE{state: 1, offSeen: seen, version: 1}
	addr, stop := serveUDP(t, func(q mockPDU) []byte { return d.handle(t, q) })
	defer stop()
	p := powerControl{addr.String(), []byte("authorized"), 1, adminTestOID, 300 * time.Millisecond}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- cycleAt(ctx, p, time.Minute) }()
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Fatal("disable was not sent")
	}
	if err := cycleAt(context.Background(), p, 0); err == nil || !strings.Contains(err.Error(), "正在进行") {
		t.Fatal("accepted double tap")
	}
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "恢复启用") {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("restore blocked behind canceled request")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state != 1 || d.trace[len(d.trace)-1] != "get" {
		t.Fatal("restore was not verified", d.trace)
	}
}

func TestInvalidPoEInputsRejectedBeforeNetwork(t *testing.T) {
	for _, tc := range [][]string{
		{"localhost", "key", "1", "2", "2c"}, {"192.168.1.3", "", "1", "2", "2c"},
		{"192.168.1.3", "key", "ifIndex", "3", "2c"}, {"192.168.1.3", "key", "1", "3.1.1", "2c"},
		{"192.168.1.3", "key", "1", "-2", "1"}, {"192.168.1.3", "key", "1", "2", "3"},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := Cycle(ctx, tc[0], tc[1], tc[2], tc[3], tc[4])
		if err == nil || errors.Is(err, context.Canceled) {
			t.Fatalf("invalid cycle input reached dial")
		}
	}
}

func TestSNMPv1ReadNextDuplexSystemLLDPAndTemperature(t *testing.T) {
	key := "selected-v1"
	const root = "1.3.6.1.2.1.1."
	cols := tables{
		root + "1": {"0": {tag: 4, b: []byte("test " + key)}}, root + "3": {"0": unsigned(0x43, 5890)}, root + "5": {"0": {tag: 4, b: []byte("closet")}},
		ifEntry + "8": {"1": signed(1)}, duplexOID: {"1": signed(3)}, ifX + "15": {"1": unsigned(0x42, 1000)},
		sensorEntry + "1": {"12": signed(8)}, sensorEntry + "2": {"12": signed(9)}, sensorEntry + "3": {"12": signed(1)},
		sensorEntry + "4": {"12": signed(345)}, sensorEntry + "5": {"12": signed(1)}, entityName: {"12": {tag: 4, b: []byte("SFP 1")}},
		remoteEntry + "5": {"0.1.1": {tag: 4, b: []byte{2, 0, 0, 0, 0, 8}}}, remoteEntry + "4": {"0.1.1": signed(4)},
		remoteEntry + "7": {"0.1.1": {tag: 4, b: []byte("GE2")}}, remoteEntry + "9": {"0.1.1": {tag: 4, b: []byte("switchB")}},
		localPortEntry + "3": {"1": {tag: 4, b: []byte("GE1")}}, remoteManagement: {"0.1.1.1.4.192.168.8.1": signed(2)},
	}
	addr, stop := serveUDP(t, func(q mockPDU) []byte {
		if q.version != 0 || q.tag != 0xa1 || string(q.key) != key {
			t.Error("expected v1 GETNEXT")
			return nil
		}
		for k, v := range cols[q.oid] {
			return q.reply(0, q.oid+"."+k, v)
		}
		return q.reply(2, q.oid, atom{tag: 5}) // v1 noSuchName, including an unsupported MIB.
	})
	defer stop()
	r, err := audit(context.Background(), "127.0.0.1", addr.Port, []byte(key), 3*time.Millisecond, 0)
	if err != nil || len(r.Ports) != 1 || r.Ports[0].Duplex != "全双工" {
		t.Fatal(r, err)
	}
	if r.System.Name != "closet" || strings.Contains(r.System.Description, key) || r.System.UptimeSeconds == nil || *r.System.UptimeSeconds != 58.9 {
		t.Fatal(r.System)
	}
	if len(r.Temperature) != 1 || r.Temperature[0].Celsius != 34.5 {
		t.Fatal(r.Temperature)
	}
	if len(r.Neighbors) != 1 || r.Neighbors[0] != (Neighbor{"GE1", "GE2", "switchB", "02:00:00:00:00:08", "192.168.8.1"}) {
		t.Fatal(r.Neighbors)
	}
}

func TestGetBulkWalkAcross48Ports(t *testing.T) {
	const root = ifEntry + "8"
	addr, stop := serveUDP(t, func(q mockPDU) []byte {
		if q.version != 1 || q.tag != 0xa5 || !strings.HasPrefix(q.oid, root) {
			t.Error("unexpected request for port status table")
			return nil
		}
		offset := 0
		if q.oid != root {
			offset, _ = strconv.Atoi(strings.TrimPrefix(q.oid, root+"."))
		}
		var rows [][]byte
		for i := offset + 1; i <= 48 && len(rows) < 16; i++ {
			state := 1
			if i%2 == 0 {
				state = 2
			}
			rows = append(rows, sequence(48, oidBytes(root+"."+strconv.Itoa(i)), integer(state)))
		}
		if len(rows) == 0 {
			rows = append(rows, sequence(48, oidBytes(q.oid), tlv(0x82, nil)))
		}
		return sequence(48, integer(1), tlv(4, q.key), sequence(0xa2, integer(q.id), integer(0), integer(0), sequence(48, rows...)))
	})
	defer stop()
	conn, e := net.DialUDP("udp4", nil, addr)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	c := client{conn: conn, key: []byte("known"), id: 1, version: 1}
	col, e := c.walk(context.Background(), root)
	if e != nil || len(col) != 48 {
		t.Fatal("incomplete 48 port walk", len(col), e)
	}
	ports := summarize(tables{root: col}, tables{})
	for i, p := range ports {
		if p.Index != strconv.Itoa(i+1) || p.Up != (i%2 == 0) {
			t.Fatalf("incorrectly ordered port %d: %+v", i+1, p)
		}
	}
}
