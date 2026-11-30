package ai

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"netpulse/internal/storage"
)

// The second connection should succeed even if the system route never
// completes. Cleanup must finish before returning control to net/http.
func TestEgressStalledDefaultYieldsToWorkingInterface(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var stopped atomic.Bool
	ready := make(chan struct{})
	winning, other := net.Pipe()
	defer other.Close()
	got, err := raceConnections(ctx, []dialAttempt{
		func(ctx context.Context) (net.Conn, error) {
			close(ready)
			<-ctx.Done()
			stopped.Store(true)
			return nil, ctx.Err()
		},
		func(ctx context.Context) (net.Conn, error) {
			select {
			case <-ready:
				return winning, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	}, time.Millisecond)
	if err != nil || got != winning || !stopped.Load() {
		t.Fatalf("winner=%v reaped=%v err=%v", got == winning, stopped.Load(), err)
	}
	got.Close()
}

func TestEgressCancellationClosesLosingSockets(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server, peer := net.Pipe()
	defer peer.Close()
	got := make(chan error, 1)
	started := make(chan struct{})
	go func() {
		c, err := raceConnections(ctx, []dialAttempt{func(ctx context.Context) (net.Conn, error) {
			close(started)
			<-ctx.Done()
			return server, nil
		}}, 0)
		if c != nil {
			c.Close()
		}
		got <- err
	}()
	<-started
	cancel()
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("canceled connection hung")
	}
	peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("losing socket left open: %v", err)
	}
}

func TestEgressSavedPerPresetAndUnavailableNICStaysPinned(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ps := Presets{Store: db}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("request escaped the selected NIC") }))
	defer server.Close()
	p := preset(server, "openai")
	p.EgressInterface = "NetPulse-missing-adapter-test"
	ctx := context.Background()
	if err := ps.Save(ctx, p, "", false); err != nil {
		t.Fatal(err)
	}
	saved, _, err := ps.load(ctx, p.Name)
	if err != nil || saved.EgressInterface != p.EgressInterface {
		t.Fatal(saved, err)
	}
	if _, err := converse(ctx, saved, "fake-secret", "hello", nil, nil, false, nil); !errors.Is(err, errNoInterface) {
		t.Fatalf("manual pin unexpectedly fell back: %v", err)
	}
	p.EgressInterface = "Ethernet\nX"
	if p.validate() == nil {
		t.Fatal("accepted malformed interface")
	}
}

func TestEgressTLSVerifiedBeforeSendingSingleRequest(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("missing test credential")
		}
		io.WriteString(w, "ok")
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, "POST", server.URL, strings.NewReader("payload"))
	request.Header.Set("Authorization", "Bearer test-key")
	send := func(trusted bool) error {
		tr, err := routedTransport(request, "")
		if err != nil {
			return err
		}
		defer tr.CloseIdleConnections()
		tr.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		tr.TLSClientConfig.RootCAs = x509.NewCertPool()
		if trusted {
			tr.TLSClientConfig.RootCAs.AddCert(server.Certificate())
		}
		res, err := (&http.Client{Transport: tr}).Do(request.Clone(ctx))
		if err != nil {
			return err
		}
		defer res.Body.Close()
		_, err = io.ReadAll(res.Body)
		return err
	}
	if err := send(false); err == nil || calls.Load() != 0 {
		t.Fatalf("untrusted route received API request (%d): %v", calls.Load(), err)
	}
	if err := send(true); err != nil || calls.Load() != 1 {
		t.Fatalf("trusted route requests=%d err=%v", calls.Load(), err)
	}
}

func TestManualEgressBoundToSelectedAdapter(t *testing.T) {
	paths, err := networkPaths("")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if p.v4 == nil {
			continue
		}
		listener, err := net.Listen("tcp4", net.JoinHostPort(p.v4.String(), "0"))
		if err != nil {
			continue
		}
		defer listener.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://"+listener.Addr().String(), nil)
		tr, err := routedTransport(req, p.name)
		if err != nil {
			t.Fatal(err)
		}
		defer tr.CloseIdleConnections()
		c, err := tr.DialContext(ctx, "tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if got := c.LocalAddr().(*net.TCPAddr).IP; !got.Equal(p.v4) {
			t.Fatalf("source=%s want=%s", got, p.v4)
		}
		return
	}
	t.Skip("this machine has no usable non-loopback IPv4 address")
}
