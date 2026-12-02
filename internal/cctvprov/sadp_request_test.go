package cctvprov

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestRequestStringIsByteExact(t *testing.T) {
	for _, tt := range []struct {
		buf  string
		size uint32
		want string
	}{
		{"Fw+/= 0\x00junk", 8, "Fw+/= 0"}, {"abcde", 3, "abc"}, {"x", 0, ""}, {"", 1, ""}, {"\x00", 1, ""}, {"x\x00y", 3, ""}, {"\u00e9", 2, ""}, {"x\ny", 3, ""},
	} {
		value, err := requestString([]byte(tt.buf), tt.size)
		if value != tt.want || (err != nil) != (tt.want == "") {
			t.Fatal(tt, err)
		}
	}
	if checkRequestSerial("A", "B") == nil || checkRequestSerial("", "") == nil || checkRequestSerial("A", "A") != nil {
		t.Fatal("identity not verified")
	}
}

func TestSADPRequestSession(t *testing.T) {
	bad := errors.New("SDK returned failure")
	for _, tc := range []struct {
		name                        string
		startErr, queryErr, stopErr error
		cancel                      bool
		calls                       string
		want                        string
	}{
		{"ok", nil, nil, nil, false, "SQC", "from-sdk"},
		{"init failed", bad, nil, nil, false, "S", ""},
		{"query failed", nil, bad, nil, false, "SQC", ""},
		{"stop failed", nil, nil, bad, false, "SQC", ""},
		{"cancel", nil, nil, nil, true, "SC", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ch := make(chan struct{}, 1)
			var calls strings.Builder
			start := func() error {
				calls.WriteByte('S')
				if tc.cancel {
					cancel()
				} else {
					ch <- struct{}{}
				}
				return tc.startErr
			}
			stop := func() error { calls.WriteByte('C'); return tc.stopErr }
			query := func() (SADPMaterial, error) {
				calls.WriteByte('Q')
				if tc.queryErr != nil {
					return SADPMaterial{}, tc.queryErr
				}
				return SADPMaterial{QRText: "from-sdk"}, nil
			}
			v, err := runSADPQuery(ctx, ch, start, stop, query)
			if calls.String() != tc.calls || v.QRText != tc.want || (err == nil) != (tc.want != "") {
				t.Fatal(calls.String(), v, err)
			}
		})
	}
}

func TestSADPExportFolderKeepsOriginalBytes(t *testing.T) {
	dir := t.TempDir()
	const sn = "DS-ABC-123"
	xml := "<?xml version=\"1.0\" encoding=\"utf-16\"?><Challenge>合法材料</Challenge>\r\n"
	var raw bytes.Buffer
	raw.Write([]byte{0xff, 0xfe})
	for _, u := range utf16.Encode([]rune(xml)) {
		if err := binary.Write(&raw, binary.LittleEndian, u); err != nil {
			t.Fatal(err)
		}
	}
	put := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(sn+"-OTHER-202603030321.xml", []byte("wrong serial"))
	put(sn+"-2-202603030321.xml", []byte("longer numeric serial"))
	put("Encrypt.xml", []byte("returned receipt"))
	if _, err := ReadSADPExport(dir, "192.0.2.1", sn); err == nil {
		t.Fatal("accepted another device")
	}
	put(sn+"-202603030321.xml", raw.Bytes())
	f, err := ReadSADPExport(dir, "192.0.2.1", sn)
	if err != nil || !bytes.Equal(f.XML, raw.Bytes()) {
		t.Fatal("unexpected export", err)
	}
	var z bytes.Buffer
	if err := PackRecovery(&z, []RecoveryFile{f}); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(z.Bytes()), int64(z.Len()))
	if err != nil {
		t.Fatal(err)
	}
	entry, err := r.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	got, err := io.ReadAll(entry)
	if err != nil || !bytes.Equal(got, raw.Bytes()) {
		t.Fatal("archive changed XML", err)
	}
	put(sn+"-202603030322.xml", raw.Bytes())
	if _, err = ReadSADPExport(dir, "192.0.2.1", sn); err == nil {
		t.Fatal("ambiguous files")
	}
}

func TestRejectDiscoveryAsRecovery(t *testing.T) {
	for _, s := range []string{"<ProbeMatch/>", "<ResponseStatus/>", "<html/>", "<!DOCTYPE x><x/>", "<x/><y/>"} {
		if err := ValidateRecoveryFiles([]RecoveryFile{{"192.0.2.5", "SERIAL", []byte(s)}}); err == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}

func TestSDKMaterialIsNotFabricated(t *testing.T) {
	xml := "<?xml version=\"1.0\"?>\n<Request>untouched</Request>\r\n"
	for _, data := range []string{xml, xml + "\x00", "abc+/= ", "<ProbeMatch/>", "<Challenge>", "<html/>"} {
		got, err := sdkMaterial([]byte(data), uint32(len(data)), "192.0.2.2", "DS-TEST")
		switch data {
		case xml, xml + "\x00":
			if err != nil || got.Source != "sdk" || got.XML != base64.StdEncoding.EncodeToString([]byte(xml)) || got.QRText != "" {
				t.Fatal(got, err)
			}
		case "abc+/= ":
			if err != nil || got.Source != "sdk" || len(got.XML) != 0 || got.QRText != data {
				t.Fatal(got, err)
			}
		default:
			if err == nil || len(got.XML) != 0 || got.QRText != "" {
				t.Fatal("accepted unsupported SDK material")
			}
		}
	}
}

func TestSDKCallbackSerialAndExplicitXMLIdentity(t *testing.T) {
	long := strings.Repeat("A", 47) + "01"
	for _, tt := range []struct {
		reported, selected string
		ok                 bool
	}{
		{"DS123", "DS123", true}, {"DS1", "DS123", false}, {"", "DS123", false}, {long[:47], long, true}, {long[:48], long, true}, {long[:46], long, false},
	} {
		if matchesV30Serial(tt.reported, tt.selected) != tt.ok {
			t.Fatal(tt)
		}
	}
	for _, tt := range []struct {
		xml string
		ok  bool
	}{
		{"<Key><DeviceSN> good </DeviceSN></Key>", true},
		{"<Key><SerialNumber>another</SerialNumber></Key>", false},
		{"<Key><challenge>opaque</challenge></Key>", true},
		{"<Key><DeviceSerial><tag/></DeviceSerial></Key>", false},
		{"<Key><?xml-stylesheet href='a'?></Key>", false},
		{strings.Repeat("<t>", 97) + strings.Repeat("</t>", 97), false},
	} {
		err := ValidateRecoveryFiles([]RecoveryFile{{IP: "192.0.2.1", Serial: "good", XML: []byte(tt.xml)}})
		if (err == nil) != tt.ok {
			t.Fatal(tt.xml, err)
		}
	}
	if _, err := recoveryDecoder([]byte{0xff, 0xfe, 0x00, 0xd8}); err == nil {
		t.Fatal("invalid UTF-16 surrogate accepted")
	}
}

func TestWireMaterialPreservesChallengeAndIndependentQuestionStatus(t *testing.T) {
	nics, err := net.Interfaces()
	if err != nil || len(nics) == 0 {
		t.Fatalf("test requires a local interface: %v", err)
	}
	const challenge = "Q2hhbGxlbmdlKysvPQ=="
	const mac = "02-00-00-00-00-01"
	for _, tc := range []SADPWireResult{
		{QRText: challenge, QuestionsKnown: true, EnabledQuestions: []int{1, 15}},
		{QRText: challenge, QuestionsKnown: true, EnabledQuestions: []int{}},
		{QRText: challenge, QuestionError: "查询超时"},
	} {
		calls := 0
		m, err := readWireMaterial(context.Background(), nics[0].Index, mac,
			func(_ context.Context, nic *net.Interface, requestedMAC string, source net.IP) (SADPWireResult, error) {
				calls++
				if nic.Index != nics[0].Index || requestedMAC != mac || source != nil {
					t.Fatal("wrong selection")
				}
				return tc, nil
			})
		if err != nil || calls != 1 || m.QRText != challenge || m.XML != "" || m.Source != "wire" ||
			m.QuestionsKnown != tc.QuestionsKnown || m.QuestionError != tc.QuestionError ||
			!slices.Equal(m.EnabledQuestions, tc.EnabledQuestions) {
			t.Fatalf("lost or misclassified recovery material for known=%t: %v", tc.QuestionsKnown, err)
		}
	}
}
