// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCapturePipeConfidentialFrames(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	a, err := captureCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte("on-site-test-payload")
	encrypted := encryptedBlock{Sequence: 0, Bytes: a.Seal(nil, blockNonce(0), raw, nil)}
	b, _ := json.Marshal(reply{Block: &encrypted})
	if bytes.Contains(b, raw) || bytes.Contains(encrypted.Bytes, raw) {
		t.Fatal("plaintext leaked")
	}
	var got []byte
	rx := captureReceiver{aead: a, accept: func(v []byte) error { got = append(got, v...); return nil }}
	if err = rx.read(encrypted); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("round trip", err)
	}
	if err = rx.read(encrypted); err == nil {
		t.Fatal("replayed block")
	}
	encrypted.Sequence = 1
	if err = rx.read(encrypted); err == nil {
		t.Fatal("unauthenticated sequence")
	}
}
