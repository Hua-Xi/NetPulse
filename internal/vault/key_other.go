//go:build !windows

package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"sync"
)

// The non-Windows test backend is process-isolated. Production credentials use Windows DPAPI.
var getKey = sync.OnceValues(func() ([]byte, error) { k := make([]byte, 32); _, e := rand.Read(k); return k, e })

func aead() (cipher.AEAD, error) {
	k, e := getKey()
	if e != nil {
		return nil, e
	}
	b, e := aes.NewCipher(k)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func Seal(v []byte) ([]byte, error) {
	a, e := aead()
	if e != nil {
		return nil, e
	}
	n := make([]byte, a.NonceSize())
	if _, e = rand.Read(n); e != nil {
		return nil, e
	}
	return a.Seal(n, n, v, nil), nil
}
func Open(v []byte) ([]byte, error) {
	a, e := aead()
	if e != nil {
		return nil, e
	}
	if len(v) < a.NonceSize() {
		return nil, errors.New("凭据无效")
	}
	return a.Open(nil, v[:a.NonceSize()], v[a.NonceSize():], nil)
}
