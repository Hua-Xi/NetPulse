package cctvprov

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestRecoveryQRImageChecksSymbolAndContainer(t *testing.T) {
	qr, e := qrcode.NewQRCodeWriter().EncodeWithoutHint("offline fixture", gozxing.BarcodeFormat_QR_CODE, 144, 144)
	if e != nil {
		t.Fatal(e)
	}
	var p, j, blank bytes.Buffer
	if e = png.Encode(&p, qr); e != nil {
		t.Fatal(e)
	}
	if e = jpeg.Encode(&j, qr, nil); e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(&blank, image.NewGray(image.Rect(0, 0, 144, 144))); e != nil {
		t.Fatal(e)
	}
	for _, data := range [][]byte{p.Bytes(), j.Bytes()} {
		if e = ValidateRecoveryQRImage(data); e != nil {
			t.Fatal(e)
		}
	}
	for _, data := range [][]byte{blank.Bytes(), p.Bytes()[:p.Len()/2], nil, make([]byte, (4<<20)+1)} {
		if e = ValidateRecoveryQRImage(data); e == nil {
			t.Fatal("accepted non-QR or damaged file")
		}
	}
}
