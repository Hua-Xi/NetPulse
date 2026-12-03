package hik400

import (
	"strings"
	"testing"
)

func TestGetCodeQRAndPastedOfficialCode(t *testing.T) {
	const raw = "CAAAAAAAAAAAAAAAAAAAAAAA"
	const url = "Http://support.hikvision.com:8085/online/?code=B:DS-K1T6QT-F71AM**" + raw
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
