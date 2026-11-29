package vault

import (
	"bytes"
	"context"
	"netpulse/internal/storage"
	"path/filepath"
	"testing"
)

func TestProtectedNamespaces(t *testing.T) {
	s, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	key := []byte("a-long-test-credential")
	for _, ns := range []string{"ai", "ssh", "snmp"} {
		slot := Slot{ns, "same"}
		value := append(append([]byte{}, key...), ns...)
		if e = slot.Put(ctx, s, value); e != nil {
			t.Fatal(e)
		}
		cipher, e := slot.Cipher(ctx, s)
		if e != nil || bytes.Contains(cipher, key) {
			t.Fatal("unencrypted")
		}
		p, e := slot.Get(ctx, s)
		if e != nil || !bytes.Equal(p, value) {
			t.Fatal(e)
		}
	}
	if e = (Slot{"other", "same"}).Put(ctx, s, key); e == nil {
		t.Fatal("unknown namespace")
	}
}
