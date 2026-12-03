package cctv

import (
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

func TestDeclaredRejection(t *testing.T) {
	for _, v := range []struct{ result, code, desc, want, reason string }{
		{"riskPassword", "", "", "强度不足", "rejected_weak_password"},
		{"failed", "", "", "确认新密码", "rejected"},
		{"failed", "expired", "", "过期", "rejected_code"},
		{"failed", "", "deviceLocked", "锁定", "locked"},
	} {
		data := []byte("<ProbeMatch><Result>" + v.result + "</Result><ErrorCode>" + v.code + "</ErrorCode><ErrorDescription>" + v.desc + "</ErrorDescription></ProbeMatch>")
		var r wireReply
		if err := xml.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		err := r.rejection()
		var classified *SADPRejection
		if !errors.As(err, &classified) || classified.Reason != v.reason || !errors.Is(err, ErrSADPReceiptRejected) || !strings.Contains(err.Error(), v.want) {
			t.Fatalf("result %q: %v", v.result, err)
		}
	}
}

func TestDahuaExportIsNotAHikvisionReceipt(t *testing.T) {
	const serial = "DS-K1T6QT-F71AM20250318A12345678"
	export := []byte("<ExportFile><SerialNumber>" + serial + "</SerialNumber></ExportFile>")
	_, err := SADPReceiptFormat(export, serial)
	if err == nil {
		t.Fatal("Dahua export accepted for Hikvision reset")
	}
}
