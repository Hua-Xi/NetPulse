package api

import (
	"bytes"
	"context"
	"encoding/asn1"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/mactrace"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/snmpaudit"
)

type fixtureSNMPMessage struct {
	Version   int
	Community []byte
	PDU       asn1.RawValue
}
type fixtureSNMPBinding struct {
	OID   asn1.ObjectIdentifier
	Value asn1.RawValue
}
type fixtureSNMPPDU struct {
	ID, Code, Index int
	Bindings        []fixtureSNMPBinding
}

func fixtureOID(raw string) asn1.ObjectIdentifier {
	var out asn1.ObjectIdentifier
	for _, s := range strings.Split(raw, ".") {
		n, err := strconv.Atoi(s)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}

// The production HTTP API excludes 127/8. Bind a literal private address owned
// by this host; only accept datagrams sourced from the same local host/address.
func localFabricSocket(t *testing.T) (*net.UDPConn, string) {
	t.Helper()
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Skip("host interfaces unavailable:", err)
	}
	for _, addr := range addrs {
		network, ok := addr.(*net.IPNet)
		if !ok {
			continue
		}
		ip := network.IP.To4()
		if ip == nil || !ip.IsPrivate() {
			continue
		}
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 161})
		if err == nil {
			return conn, ip.String()
		}
	}
	t.Skip("no available local private IPv4/UDP 161 for SNMP API integration")
	return nil, ""
}

const portAdminOID = "1.3.6.1.2.1.105.1.1.1.3.1.9"

type localAgent struct {
	read, write   string
	state         int
	off, verified chan struct{}
}

// The mock has one v1 PSE port. It drops the OFF acknowledgement but applies
// the SET, just as a lost UDP reply would. BER is decoded independently with
// encoding/asn1 so the test doesn't share the production encoder or parser.
func (a *localAgent) reply(data []byte) ([]byte, error) {
	var msg fixtureSNMPMessage
	rest, err := asn1.Unmarshal(data, &msg)
	if err != nil || len(rest) != 0 || msg.Version != 0 || msg.PDU.Class != 2 {
		return nil, nil
	}
	secret := string(msg.Community)
	if secret != a.read && secret != a.write {
		return nil, nil
	}
	body, err := asn1.Marshal(asn1.RawValue{Class: 0, Tag: 16, IsCompound: true, Bytes: msg.PDU.Bytes})
	if err != nil {
		return nil, err
	}
	var p fixtureSNMPPDU
	if _, err = asn1.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	if len(p.Bindings) != 1 {
		return nil, errors.New("fixture expected one binding")
	}
	row := &p.Bindings[0]
	oid := row.OID.String()
	var answer any
	switch msg.PDU.Tag {
	case 1: // GetNext on the read profile
		if secret != a.read {
			return nil, errors.New("unexpected GETNEXT credential")
		}
		p.Code, p.Index = 0, 0
		var suffix string
		switch oid {
		case "1.3.6.1.2.1.1.5":
			suffix, answer = "0", []byte("lab-"+a.read)
		case "1.3.6.1.2.1.2.2.1.8":
			suffix, answer = "1", 1
		case "1.3.6.1.2.1.31.1.1.1.1":
			suffix, answer = "1", []byte("GE1")
		case "1.3.6.1.2.1.17.4.3.1.2":
			suffix, answer = "2.1.2.3.4.5", 1
		case "1.3.6.1.2.1.17.1.4.1.2":
			suffix, answer = "1", 1
		case "1.0.8802.1.1.2.1.4.1.1.12":
			suffix, answer = "30.1.1", []byte{0x28, 0}
		case "1.3.6.1.2.1.105.1.1.1.3":
			suffix, answer = "1.9", a.state
		case "1.3.6.1.2.1.105.1.1.1.6":
			suffix, answer = "1.9", 3
		default:
			p.Code, p.Index = 2, 1 // v1 noSuchName / end-of-column
		}
		if suffix != "" {
			row.OID = fixtureOID(oid + "." + suffix)
		}
	case 0, 3: // GET/SET for exactly one confirmed PSE port
		if oid != portAdminOID || secret != a.write {
			return nil, errors.New("unexpected write-profile binding")
		}
		if msg.PDU.Tag == 3 {
			var state int
			if _, err = asn1.Unmarshal(row.Value.FullBytes, &state); err != nil || (state != 1 && state != 2) {
				return nil, errors.New("invalid PSE state in fixture")
			}
			a.state = state
			if state == 2 {
				select {
				case <-a.off:
				default:
					close(a.off)
				}
				return nil, nil
			}
		} else if a.state == 1 {
			select {
			case <-a.off:
				select {
				case <-a.verified:
				default:
					close(a.verified)
				}
			default:
			}
		}
		answer = a.state
	default:
		return nil, errors.New("unexpected v1 PDU")
	}
	if answer != nil {
		wire, err := asn1.Marshal(answer)
		if err != nil {
			return nil, err
		}
		row.Value = asn1.RawValue{FullBytes: wire}
	}
	wire, err := asn1.Marshal(p)
	if err != nil {
		return nil, err
	}
	var inner asn1.RawValue
	if _, err = asn1.Unmarshal(wire, &inner); err != nil {
		return nil, err
	}
	msg.PDU = asn1.RawValue{Class: 2, Tag: 2, IsCompound: true, Bytes: inner.Bytes}
	return asn1.Marshal(msg)
}

func TestFabricHTTPv1CancelAfterLostDisableAck(t *testing.T) {
	conn, ip := localFabricSocket(t)
	read, err := fabricID()
	if err != nil {
		t.Fatal(err)
	}
	write, err := fabricID()
	if err != nil {
		t.Fatal(err)
	}
	agent := &localAgent{read: read, write: write, state: 1, off: make(chan struct{}), verified: make(chan struct{})}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		buf := make([]byte, 65535)
		for {
			n, addr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if addr.IP.String() != ip {
				continue
			}
			b, err := agent.reply(buf[:n])
			if err != nil {
				t.Errorf("SNMP fixture: %v", err)
				return
			}
			if len(b) > 0 {
				if _, err := conn.WriteToUDP(b, addr); err != nil {
					return
				}
			}
		}
	}()
	defer func() { _ = conn.Close(); <-finished }()
	store, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	endpointIP := "10.202.11.33"
	if endpointIP == ip {
		endpointIP = "10.202.11.34"
	}
	_, gen := store.Snapshot()
	if err := store.Observe(gen, []site.Device{{IP: endpointIP, MAC: "02:01:02:03:04:05", State: "up"}}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	engine := New(ts.Listener.Addr().String(), "local-fixture", store)
	defer engine.Close()
	ts.Config.Handler = engine
	ts.Start()
	defer ts.Close()
	request := func(ctx context.Context, method, path string, payload any) (int, []byte, error) {
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		r, err := http.NewRequestWithContext(ctx, method, ts.URL+"/api/"+path, bytes.NewReader(b))
		if err != nil {
			return 0, nil, err
		}
		r.Header.Set("Origin", ts.URL)
		r.Header.Set("X-NetPulse-Token", "local-fixture")
		r.Header.Set("Content-Type", "application/json")
		resp, err := ts.Client().Do(r)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return resp.StatusCode, body, err
	}
	call := func(method, path string, payload any, status int) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		code, b, err := request(ctx, method, path, payload)
		if err != nil || code != status {
			t.Fatalf("%s: status %d wanted %d, err %v", path, code, status, err)
		}
		if bytes.Contains(b, []byte(read)) || bytes.Contains(b, []byte(write)) {
			t.Fatalf("community leaked from %s", path)
		}
		return b
	}
	q := fabricRequest{SiteID: "default", Target: ip, Version: "1", Group: "1", Port: "9", Community: read}
	var report snmpaudit.Report
	if err := json.Unmarshal(call("POST", "fabric/audit", q, 200), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Ports) != 1 || !report.Ports[0].Up || report.Ports[0].Name != "GE1" ||
		len(report.PoE.Ports) != 1 || report.PoE.Ports[0].Port != "9" || report.System.Name != "lab-[已隐藏]" {
		t.Fatal("actual v1 transport did not populate the port, PoE or system observations")
	}
	saved, _ := store.Snapshot()
	if node := saved.Graph.Nodes["ip/"+endpointIP]; node.Parent != "port/ip/"+ip+"/GE1" || !strings.HasPrefix(node.Evidence, "FDB 单一") {
		t.Fatal("real FDB not merged into site graph", node)
	}
	cols, err := snmpaudit.WalkColumns(context.Background(), ip, []byte(read), []string{"1.0.8802.1.1.2.1.4.1.1.12"}, "1")
	if err != nil || cols["1.0.8802.1.1.2.1.4.1.1.12"]["30.1.1"] != "2800" {
		t.Fatalf("did not retain the complete LLDP capabilities bitmap: %v", err)
	}
	var trace mactrace.Report
	traceRequest := fabricRequest{SiteID: "default", Target: "02:01:02:03:04:05", Peers: []mactrace.Peer{{Target: ip, Version: "1", Community: read}}}
	if err := json.Unmarshal(call("POST", "fabric/trace", traceRequest, 200), &trace); err != nil || len(trace.Hops) != 1 || trace.Hops[0].Port != "GE1" {
		t.Fatal("could not locate local v1 fixture MAC on advertised bridge/ifIndex", err)
	}
	q.Community = ""
	var grant struct{ Ticket string }
	if err := json.Unmarshal(call("POST", "fabric/poe-preview", q, 200), &grant); err != nil || grant.Ticket == "" {
		t.Fatal("missing single-use grant", err)
	}
	q.Ticket, q.Community, q.Confirmed = grant.Ticket, write, true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exited := make(chan error, 1)
	go func() { _, _, err := request(ctx, "POST", "fabric/poe-cycle", q); exited <- err }()
	select {
	case <-agent.off:
	case <-time.After(5 * time.Second):
		t.Fatal("confirmed OFF never reached the local fixture")
	}
	cancel()
	if err := <-exited; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled HTTP client: %v", err)
	}
	select {
	case <-agent.verified:
	case <-time.After(5 * time.Second):
		t.Fatal("independent ON and GET readback missing after client disconnect")
	}
	call("POST", "fabric/poe-cycle", q, 400)
	var out site.Package
	if err := json.Unmarshal(call("GET", "export", nil, 200), &out); err != nil {
		t.Fatal(err)
	}
	if out.Schema != site.Schema || len(out.Graph.Nodes) < 2 {
		t.Fatal("audit graph missing from site export")
	}
}
