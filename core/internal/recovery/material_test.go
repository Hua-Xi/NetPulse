package recovery

import (
	"bytes"
	"encoding/binary"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
	"unicode/utf16"
)

func TestXML(t *testing.T) {
	in := `<?xml version="1.0" encoding="UTF-16"?><VendorRequest>测试</VendorRequest>`
	var b bytes.Buffer
	b.Write([]byte{0xff, 0xfe})
	binary.Write(&b, binary.LittleEndian, utf16.Encode([]rune(in)))
	for _, raw := range [][]byte{b.Bytes(), []byte("<VendorRequest>test</VendorRequest>")} {
		if root, err := XML(raw); root != "VendorRequest" || err != nil {
			t.Fatal(root, err)
		}
	}
	for _, bad := range []string{"", "<ProbeMatch/>", "<ResponseStatus/>", "<ok/><ok/>", "<ok>", "<!DOCTYPE ok><ok/>", "<x/>oops", "<?xml-stylesheet x?><test/>", string([]byte{0xff, 0xfe, 0x01})} {
		if _, err := XML([]byte(bad)); err == nil {
			t.Fatal(bad)
		}
	}
}
func TestImage(t *testing.T) {
	matrix, err := qrcode.NewQRCodeWriter().Encode("FIELD-REQUEST-FIXTURE", gozxing.BarcodeFormat_QR_CODE, 128, 128, nil)
	if err != nil {
		t.Fatal(err)
	}
	var pngFile, jpegFile, blank bytes.Buffer
	if err = png.Encode(&pngFile, matrix); err != nil {
		t.Fatal(err)
	}
	if err = jpeg.Encode(&jpegFile, matrix, nil); err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(&blank, image.NewGray(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	if Image(pngFile.Bytes(), "image/png") != nil || Image(jpegFile.Bytes(), "image/jpeg") != nil {
		t.Fatal("valid QR")
	}
	if Image(blank.Bytes(), "image/png") == nil || Image(pngFile.Bytes(), "image/jpeg") == nil || Image(pngFile.Bytes()[:40], "image/png") == nil {
		t.Fatal("invalid QR accepted")
	}
}
