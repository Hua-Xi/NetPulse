// SPDX-License-Identifier: GPL-3.0-only
// Package sessionbench implements paired, sequential TCP path diagnostics.
package sessionbench

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"strings"
	"unicode"
)

const magic = "NPD1"

var errAuth = errors.New("接收端身份或口令不匹配")

func GenerateToken() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return strings.Repeat("0", 6-len(n.String())) + n.String(), nil
}

func validConfig(port, ports int, token string) error {
	if ports < 1 || ports > 16 || port < 1 || port > 65536-ports {
		return errors.New("请选择 1 至 16 个连续的有效 TCP 端口")
	}
	if len(token) < 6 || len(token) > 128 || strings.IndexFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return errors.New("口令应为 6 至 128 字节且不含空白或控制字符")
	}
	return nil
}

func ipv4(s string, allowAny bool) (netip.Addr, error) {
	a, err := netip.ParseAddr(s)
	if err != nil || !a.Is4() || (a.IsUnspecified() && !allowAny) || a.IsMulticast() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return netip.Addr{}, errors.New("请输入有效的 IPv4 地址")
	}
	return a, nil
}

// A fresh ephemeral secret keeps a passively captured transcript from being a
// password verifier. Each MAC covers both public keys, protocol and sender role.
func proof(secret []byte, token, role string, client, server []byte) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(magic))
	h.Write([]byte(role))
	h.Write(client)
	h.Write(server)
	h.Write([]byte(token))
	return h.Sum(nil)
}
func agree(key *ecdh.PrivateKey, raw []byte) ([]byte, error) {
	peer, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, errAuth
	}
	secret, err := key.ECDH(peer)
	if err != nil {
		return nil, errAuth
	}
	return secret, nil
}
func handshakeClient(c net.Conn, token string) error {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	client := key.PublicKey().Bytes()
	if _, err = c.Write(append([]byte(magic), client...)); err != nil {
		return err
	}
	var reply [68]byte
	if _, err = io.ReadFull(c, reply[:]); err != nil {
		return err
	}
	if !bytes.Equal(reply[:4], []byte(magic)) {
		return errAuth
	}
	server := reply[4:36]
	secret, err := agree(key, server)
	if err != nil {
		return err
	}
	if !hmac.Equal(reply[36:], proof(secret, token, "sink", client, server)) {
		return errAuth
	}
	if _, err = c.Write(proof(secret, token, "probe", client, server)); err != nil {
		return err
	}
	var ack [1]byte
	if _, err = io.ReadFull(c, ack[:]); err != nil {
		return err
	}
	if ack[0] != 1 {
		return errAuth
	}
	return nil
}
func handshakeSink(c net.Conn, token string) error {
	var hello [36]byte
	if _, err := io.ReadFull(c, hello[:4]); err != nil {
		return err
	}
	if !bytes.Equal(hello[:4], []byte(magic)) {
		return errAuth
	}
	client := hello[4:]
	if _, err := io.ReadFull(c, client); err != nil {
		return err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	server := key.PublicKey().Bytes()
	secret, err := agree(key, client)
	if err != nil {
		return err
	}
	frame := append([]byte(magic), server...)
	frame = append(frame, proof(secret, token, "sink", client, server)...)
	if _, err = c.Write(frame); err != nil {
		return err
	}
	var response [32]byte
	if _, err = io.ReadFull(c, response[:]); err != nil {
		return err
	}
	if !hmac.Equal(response[:], proof(secret, token, "probe", client, server)) {
		return errAuth
	}
	_, err = c.Write([]byte{1})
	return err
}
