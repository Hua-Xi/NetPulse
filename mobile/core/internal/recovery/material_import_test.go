// SPDX-License-Identifier: GPL-3.0-only
package recovery

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestImportedRecoveryMaterial(t *testing.T) {
	// Synthetic 132-byte ciphertext and a 36-byte model-prefixed serial give
	// a 212-byte document with the field lengths of the reported device.
	code := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1, 7, 254}, 44))
	const serial = "DS-2CD3T46WDV-I320230101CCHD62346169"
	raw := []byte(code + serial)
	p, err := InspectXML(raw, "")
	if err != nil || p.Format != "hikvision-400" || p.Root != "" || p.Challenge != code || p.Serial != serial || p.Size != 212 {
		t.Fatalf("212-byte preview format=%q serial=%q size=%d, err=%v", p.Format, p.Serial, p.Size, err)
	}
	for _, test := range []struct{ name, text, root string }{
		{"Dahua", "\xef\xbb\xbf<?xml version=\"1.0\"?><ExportFile><data>申请</data></ExportFile>\r\n", "ExportFile"},
		{"receipt", "<tag>回执</tag>", "tag"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, err := InspectXML([]byte(test.text), "")
			if err != nil || p.Format != "xml" || p.Root != test.root || p.Size != len(test.text) || p.Serial != "" || p.Challenge != "" {
				t.Fatal(p, err)
			}
		})
	}
	for _, n := range []int{16, 33, 36, 38, 64} {
		sn := "DS-" + strings.Repeat("K", n-12) + "D62346169"
		for _, challenge := range []string{strings.Repeat("A", 64), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 100)), strings.Repeat("A", 2048)} {
			p, err := InspectXML([]byte(challenge+sn), "")
			if err != nil || p.Serial != sn || p.Challenge != challenge {
				t.Fatalf("serial length %d, challenge length %d: %v", n, len(challenge), err)
			}
		}
	}
	const otherModel = "HK-VENDOR-MODEL-D62346169"
	for _, n := range []int{100, 101} {
		padded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, n))
		p, err := InspectXML([]byte(padded+otherModel), "")
		if err != nil || p.Serial != otherModel || p.Challenge != padded {
			t.Fatal(p, err)
		}
		if _, err := InspectXML([]byte(padded+"="+otherModel), ""); err == nil {
			t.Fatal("excess Base64 padding accepted")
		}
	}
	if _, err := InspectXML([]byte(code+otherModel), ""); err == nil {
		t.Fatal("unknown unpadded boundary accepted")
	}
	// With no delimiter both iDS- and DS- can provide valid splits. Accept
	// only after matching the exact serial obtained separately from the device.
	ambiguousCode := strings.Repeat("A", 67)
	ambiguousSerial := "iDS-CAMERA-D62346169"
	ambiguous := []byte(ambiguousCode + ambiguousSerial)
	if _, err := InspectXML(ambiguous, ""); err == nil {
		t.Fatal("guessed an ambiguous boundary")
	}
	p, err = InspectXML(ambiguous, ambiguousSerial)
	if err != nil || p.Serial != ambiguousSerial || p.Challenge != ambiguousCode {
		t.Fatal(p, err)
	}
	for _, bad := range []string{
		"garbage", strings.Repeat("A", 31), strings.Repeat("A", 15) + serial,
		strings.Repeat("A", 2049) + serial, strings.Repeat("A", 62) + "A!" + serial,
		strings.Repeat("A", 64) + "B/==" + serial, code + "DS-D62346169",
		code + serial + "\n", code + "DS-X YD62346169", code + "DS-中ABCDEF123456789",
		code + "DS-<tag>D62346169", code + "DS-VALID-D6234616!",
		"\xef\xbb\xbf" + code + serial, "<tag/>outside", "<!DOCTYPE tag><tag/>",
	} {
		if p, err := InspectXML([]byte(bad), ""); err == nil || p.Challenge != "" {
			t.Fatal("accepted malformed material length", len(bad))
		}
	}
	if _, err := InspectXML(raw, "DS-OTHER-WITH-SAME-TAIL-D62346169"); err == nil {
		t.Fatal("accepted a different full serial with the same short serial")
	}
}

func TestInspectPlainOfficialReceipt(t *testing.T) {
	const serial = "DS-K1T6QT-F71AM20250318A12345678"
	raw := []byte(strings.Repeat("m25r", 43))
	for _, target := range []string{"", serial} {
		p, err := InspectXML(raw, target)
		if err != nil || p.Format != "hikvision-receipt" || p.Size != 172 || p.Challenge != "" {
			t.Fatalf("receipt preview: %+v, %v", p, err)
		}
	}
	code := strings.Repeat("QUJD", 6)
	p, err := InspectXML([]byte(code+serial), serial)
	if err != nil || p.Format != "hikvision-400" || p.Challenge != code || p.Serial != serial {
		t.Fatalf("request preview: %+v, %v", p, err)
	}
}
