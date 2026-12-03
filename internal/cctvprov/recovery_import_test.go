// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportedRecoveryMaterial(t *testing.T) {
	// Synthetic 132-byte ciphertext and a 36-byte model-prefixed serial give
	// a 212-byte document with the field lengths of the reported device.
	code := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1, 7, 254}, 44))
	const serial = "DS-2CD3T46WDV-I320230101CCHD62346169"
	raw := []byte(code + serial)
	p, err := InspectRecoveryXML(raw, "")
	if err != nil || p.Format != "hikvision-400" || p.Root != "" || p.Challenge != code || p.Serial != serial || p.Size != 212 {
		t.Fatalf("212-byte preview format=%q serial=%q size=%d, err=%v", p.Format, p.Serial, p.Size, err)
	}
	for _, test := range []struct{ name, text, root string }{
		{"Dahua", "\xef\xbb\xbf<?xml version=\"1.0\"?><ExportFile><data>申请</data></ExportFile>\r\n", "ExportFile"},
		{"receipt", "<tag>回执</tag>", "tag"},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, err := InspectRecoveryXML([]byte(test.text), "")
			if err != nil || p.Format != "xml" || p.Root != test.root || p.Size != len(test.text) || p.Serial != "" || p.Challenge != "" {
				t.Fatal(p, err)
			}
		})
	}
	for _, n := range []int{16, 33, 36, 38, 64} {
		sn := "DS-" + strings.Repeat("K", n-12) + "D62346169"
		for _, challenge := range []string{strings.Repeat("A", 64), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 100)), strings.Repeat("A", 2048)} {
			p, err := InspectRecoveryXML([]byte(challenge+sn), "")
			if err != nil || p.Serial != sn || p.Challenge != challenge {
				t.Fatalf("serial length %d, challenge length %d: %v", n, len(challenge), err)
			}
		}
	}
	const otherModel = "HK-VENDOR-MODEL-D62346169"
	for _, n := range []int{100, 101} {
		padded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, n))
		p, err := InspectRecoveryXML([]byte(padded+otherModel), "")
		if err != nil || p.Serial != otherModel || p.Challenge != padded {
			t.Fatal(p, err)
		}
		if _, err := InspectRecoveryXML([]byte(padded+"="+otherModel), ""); err == nil {
			t.Fatal("excess Base64 padding accepted")
		}
	}
	if _, err := InspectRecoveryXML([]byte(code+otherModel), ""); err == nil {
		t.Fatal("unknown unpadded boundary accepted")
	}
	// With no delimiter both iDS- and DS- can provide valid splits. Accept
	// only after matching the exact serial obtained separately from the device.
	ambiguousCode := strings.Repeat("A", 67)
	ambiguousSerial := "iDS-CAMERA-D62346169"
	ambiguous := []byte(ambiguousCode + ambiguousSerial)
	if _, err := InspectRecoveryXML(ambiguous, ""); err == nil {
		t.Fatal("guessed an ambiguous boundary")
	}
	p, err = InspectRecoveryXML(ambiguous, ambiguousSerial)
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
		if p, err := InspectRecoveryXML([]byte(bad), ""); err == nil || p.Challenge != "" {
			t.Fatal("accepted malformed material length", len(bad))
		}
	}
	if _, err := InspectRecoveryXML(raw, "DS-OTHER-WITH-SAME-TAIL-D62346169"); err == nil {
		t.Fatal("accepted a different full serial with the same short serial")
	}
}

func TestImportShortNamedFileChecksFullSerialAndEscapesArchivePath(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "D62346169.xml")
	const serial = "DS-TEST/../(CAM)-D62346169"
	const ip = "192.0.2.10"
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	code := strings.Repeat("A", 176)
	for _, body := range []string{code + "DS-DIFFERENT-D62346169", "<Receipt/>"} {
		write(body)
		if _, err := ReadSADPExport(dir, ip, serial); err == nil {
			t.Fatal("short name alone accepted")
		}
	}
	write(code + serial)
	file, err := ReadSADPExport(dir, ip, serial)
	if err != nil || string(file.XML) != code+serial {
		t.Fatal("failed to import exact material", err)
	}
	var archive bytes.Buffer
	if err = PackRecovery(&archive, []RecoveryFile{file}); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) != 1 || z.File[0].Name != ip+"/DS-TEST%2F%2E%2E%2F(CAM)-D62346169.xml" {
		t.Fatal("unsafe or changed archive path", z.File)
	}
	entry, err := z.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	saved, err := io.ReadAll(entry)
	if err != nil || !bytes.Equal(saved, file.XML) {
		t.Fatal("archive changed original bytes", err)
	}
	if err := ValidateRecoveryXML(file.XML); err == nil {
		t.Fatal("Dahua-only standard XML path accepted a Hikvision request")
	}
}

func TestPlainHikvisionReceiptAndShortRequest(t *testing.T) {
	receipt := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 129))
	serial := "DS-EXAMPLE2CD2622FWD-202601BCDDD62346169"
	shortCode := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 18))
	for _, fixture := range []struct{ data, want string }{
		{receipt, "hikvision-receipt"}, {shortCode + serial, "hikvision-400"},
	} {
		got, err := InspectRecoveryXML([]byte(fixture.data), serial)
		if err != nil || got.Format != fixture.want {
			t.Fatalf("want %s, got %+v: %v", fixture.want, got, err)
		}
	}
	for _, invalid := range []string{receipt + "\n", receipt[:len(receipt)-3] + "abc?"} {
		if got, err := InspectRecoveryXML([]byte(invalid), serial); err == nil {
			t.Fatalf("unexpected format: %+v", got)
		}
	}
}
