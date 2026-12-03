// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"sync"
)

// The command pipe is private stdin. Only authenticated ciphertext is carried
// on the helper's stdout; clear Ethernet bytes are confined to app memory/file.
type helperCommand struct {
	Request
	CaptureKey []byte `json:"captureKey,omitempty"`
}
type encryptedBlock struct {
	Sequence uint64 `json:"sequence"`
	Bytes    []byte `json:"bytes"`
}

func captureCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("抓包通道未授权")
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func blockNonce(seq uint64) []byte {
	var b [12]byte
	binary.BigEndian.PutUint64(b[4:], seq)
	return b[:]
}

type captureReceiver struct {
	key    []byte
	next   uint64
	aead   cipher.AEAD
	mu     sync.Mutex
	accept func([]byte) error
}

func (s *Supervisor) Capture(ctx context.Context, q Request, accept func([]byte) error) (json.RawMessage, error) {
	if !q.Capture || accept == nil {
		return nil, errors.New("缺少抓包记录器")
	}
	key := make([]byte, 32)
	if _, e := rand.Read(key); e != nil {
		return nil, e
	}
	a, e := captureCipher(key)
	if e != nil {
		return nil, e
	}
	rx := &captureReceiver{key: key, aead: a, accept: accept}
	defer func() { rx.mu.Lock(); rx.accept = nil; rx.mu.Unlock() }()
	return s.call(ctx, q, rx)
}
func (rx *captureReceiver) read(b encryptedBlock) error {
	rx.mu.Lock()
	defer rx.mu.Unlock()
	if rx.accept == nil {
		return context.Canceled
	}
	if b.Sequence != rx.next || len(b.Bytes) > 65535+128 {
		return errors.New("抓包分块无效")
	}
	raw, err := rx.aead.Open(nil, blockNonce(rx.next), b.Bytes, nil)
	if err != nil {
		return errors.New("抓包分块认证失败")
	}
	rx.next++
	return rx.accept(raw)
}
