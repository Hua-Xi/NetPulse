package cameradesk

import (
	"context"
	"encoding/json"
	"netpulse/internal/cctvprov"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplacementUsesSavedProjectData(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	old := cctvprov.Device{IP: "192.0.2.20", MAC: "02:11:22:33:44:55", Vendor: "onvif"}
	c := cctvprov.Change{Name: "门口", Mask: "255.255.255.0", Gateway: "192.0.2.1", Encoder: &cctvprov.EncoderSettings{Codec: "H264", Width: 1920, Height: 1080, FPS: 25, GOP: 50, Kbps: 4096}, CSV: "private-input", RotatePassword: true}
	v, e := SaveTemplate(ctx, db, old, c)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "private-input") || strings.Contains(string(b), "assword") {
		t.Fatal("extra fields saved")
	}
	fresh := cctvprov.Device{IP: "192.0.2.21", Vendor: "onvif"}
	var desk Desk
	p, e := desk.PrepareReplacement(ctx, db, old.IP, fresh, Login{}, false)
	if e != nil || len(p.Rows) != 1 || !desk.SoloTicket(p.Ticket, fresh.IP) {
		t.Fatal(p, e)
	}
	if desk.SoloTicket(p.Ticket, old.IP) {
		t.Fatal("ticket allowed wrong host")
	}
	if _, e = desk.PrepareReplacement(ctx, db, old.IP, old, Login{}, false); e == nil {
		t.Fatal("same host accepted")
	}
}
