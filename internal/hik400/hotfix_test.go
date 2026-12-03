package hik400

import (
	"strings"
	"testing"
)

func TestEncryptStringQRForCameraAndRecorder(t *testing.T) {
	challenge := strings.Repeat("+/AA", 43) + "+w=="
	for _, tc := range []struct{ model, serial string }{
		{"DS-2CD3T46WD-I3", "DS-2CD3T46WD-I320261203CCD62346169"},
		{"DS-7816NB-K2", "DS-7816NB-K220261203CCD72346169"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			want := "https://support.hikvision.com/online?code=" + tc.model + "**" + challenge + tc.serial
			if got := EncryptStringQR(tc.model, challenge, tc.serial); got != want {
				t.Fatalf("QR text = %q, want %q", got, want)
			}
			if got := EncryptStringQR("", challenge, tc.serial); got != challenge {
				t.Fatal("missing model should preserve the raw QR")
			}
			if got := EncryptStringQR(tc.model, challenge, "D62346169"); got != challenge {
				t.Fatal("short serial should preserve the raw QR")
			}
		})
	}
}

func TestGetCodeQRAndPastedOfficialCode(t *testing.T) {
	const raw = "CAAAAAAAAAAAAAAAAAAAAAAA"
	const url = "https://support.hikvision.com/online?code=B:DS-K1T6QT-F71AM**" + raw
	if result := GetCodeQR("DS-K1T6QT-F71AM", raw); result != url {
		t.Fatal(result)
	}
	if result := GetCodeQR("DS&bad", raw); result != raw {
		t.Fatal(result)
	}
	for _, code := range []string{"AbcD1234", strings.Repeat("QUJD", 43), strings.Repeat("QUJD", 512)} {
		if err := ValidateResetCode(code); err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"AbcD123", raw, url, "QUJD" + strings.Repeat("QUJD", 512), strings.Repeat("QUJD", 43) + "\n"} {
		if ValidateResetCode(code) == nil {
			t.Fatal("accepted malformed reset code")
		}
	}
}
