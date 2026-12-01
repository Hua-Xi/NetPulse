package api

import (
	"net/netip"
	"testing"
	"time"

	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestPairedPeerBoundToSiteAdapterNetworkAndExpiry(t *testing.T) {
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := New("localhost", "local", st)
	links := network.Links{Interfaces: []network.Interface{{Name: "eth0", IP: "10.1.2.5", Prefix: 24, NetworkID: "first", Transport: "ethernet"}}}
	if e = s.net.SetNative(links); e != nil {
		t.Fatal(e)
	}
	_, gen := st.CaptureIdentity()
	// Test only the lookup; the network request itself has a loopback HTTP fixture.
	c := new(lanlink.Client)
	s.peer.session = pairedSession{client: c, key: peerLink{"eth0", netip.MustParsePrefix("10.1.2.5/24"), "first", gen}, expires: time.Now().Add(time.Minute)}
	if have, e := s.pairedPeer("eth0", "10.1.2.5"); e != nil || have != c {
		t.Fatal(e)
	}
	if _, e = s.pairedPeer("wlan0", "10.1.2.5"); e == nil {
		t.Fatal("wrong network adapter accepted")
	}
	links.Interfaces[0].NetworkID = "second"
	s.net.SetNative(links)
	if _, e = s.pairedPeer("eth0", "10.1.2.5"); e == nil {
		t.Fatal("reused prefix on a different network")
	}
	links.Interfaces[0].NetworkID = "first"
	s.net.SetNative(links)
	s.peer.session.expires = time.Now().Add(-time.Second)
	if _, e = s.pairedPeer("eth0", "10.1.2.5"); e == nil {
		t.Fatal("expired")
	}
	s.peer.session.expires = time.Now().Add(time.Minute)
	project, _ := st.Snapshot()
	if e = st.Import(project); e != nil {
		t.Fatal(e)
	}
	if _, e = s.pairedPeer("eth0", "10.1.2.5"); e == nil {
		t.Fatal("restored project reused a pairing")
	}
	s.peer.session = pairedSession{}
	s.Close()
}
