// Package recovery checks the format of operator-selected recovery material.
// It never changes the original bytes or certifies the issuer of a document.
package recovery

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"

	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"netpulse.mobile/internal/hik400"
)

const XMLLimit = 128 << 10
const ImageLimit = 2 << 20

// RecoveryPreview describes the original bytes. Challenge is only present for a
// recognized text-format request and excludes the appended device serial.
type RecoveryPreview struct {
	Format    string `json:"format"`
	Root      string `json:"root"`
	Size      int    `json:"size"`
	Serial    string `json:"serial,omitempty"`
	Challenge string `json:"challenge,omitempty"`
}

func InspectXML(data []byte, expectedSerial string) (RecoveryPreview, error) {
	if len(data) == 0 || len(data) > XMLLimit {
		return RecoveryPreview{}, errors.New("文件为空或超过 128 KiB")
	}
	if bytes.IndexByte(data, '<') < 0 {
		code, serial, err := hik400.Split(data, expectedSerial)
		if err != nil {
			if expectedSerial != "" {
				if _, actual, e := hik400.Split(data, ""); e == nil && actual != expectedSerial {
					return RecoveryPreview{}, errors.New("400 申请中的完整序列号与所选设备不符")
				}
			}
			if hik400.ValidateReceipt(string(data)) == nil {
				return RecoveryPreview{Format: "hikvision-receipt", Size: len(data)}, nil
			}
			return RecoveryPreview{}, err
		}
		return RecoveryPreview{Format: "hikvision-400", Size: len(data), Serial: serial, Challenge: code}, nil
	}
	root, err := standardRoot(data)
	if err != nil {
		return RecoveryPreview{}, err
	}
	return RecoveryPreview{Format: "xml", Size: len(data), Root: root}, nil
}

func XML(raw []byte) (string, error) {
	if len(raw) == 0 || len(raw) > XMLLimit {
		return "", errors.New("文件为空或超过 128 KiB")
	}
	return standardRoot(raw)
}
func standardRoot(raw []byte) (string, error) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(raw, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(raw, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	}
	if order != nil {
		if len(raw)%2 != 0 {
			return "", errors.New("UTF-16 XML 字节数不完整")
		}
		words := make([]uint16, (len(raw)-2)/2)
		for i := range words {
			words[i] = order.Uint16(raw[2+i*2:])
		}
		for i := 0; i < len(words); i++ {
			if words[i] >= 0xd800 && words[i] <= 0xdfff {
				if words[i] >= 0xdc00 || i+1 == len(words) || words[i+1] < 0xdc00 || words[i+1] > 0xdfff {
					return "", errors.New("UTF-16 XML 字符无效")
				}
				i++
			}
		}
		raw = []byte(string(utf16.Decode(words)))
	} else {
		raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	}
	if !utf8.Valid(raw) {
		return "", errors.New("XML 字符编码无效")
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.CharsetReader = func(name string, r io.Reader) (io.Reader, error) {
		encoding := strings.ToLower(name)
		if order != nil && (encoding == "utf-16" || order == binary.BigEndian && encoding == "utf-16be" || order == binary.LittleEndian && encoding == "utf-16le") {
			return r, nil
		}
		return nil, errors.New("XML 声明的编码与原文件不符")
	}
	depth := 0
	root := ""
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("文件不是完整的 XML")
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root != "" {
					return "", errors.New("XML 包含多个根元素")
				}
				root = t.Name.Local
				switch strings.ToLower(root) {
				case "probe", "probematch", "probematches", "envelope", "responsestatus", "deviceinfo", "securitycap", "html", "error":
					return "", errors.New("这是发现、状态或错误回包，请选择原厂导出的找回 XML")
				}
			}
			depth++
			if depth > 96 {
				return "", errors.New("XML 层数异常")
			}
		case xml.Directive:
			return "", errors.New("XML 中含文档类型或实体声明")
		case xml.ProcInst:
			if t.Target != "xml" || root != "" {
				return "", errors.New("XML 中含不支持的处理指令")
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(t)) != "" {
				return "", errors.New("根元素外有多余内容")
			}
		}
	}
	if root == "" {
		return "", errors.New("XML 缺少根元素")
	}
	return root, nil
}

func Image(data []byte, mediaType string) error {
	if len(data) == 0 || len(data) > ImageLimit {
		return errors.New("二维码图片为空或超过 2 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || mediaType != "image/"+format || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 4<<20 {
		return errors.New("请选取有效的 PNG 或 JPEG 二维码图片（最多 400 万像素）")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return errors.New("二维码图片解码失败")
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return errors.New("无法读取二维码像素")
	}
	qr, err := qrcode.NewQRCodeReader().Decode(bmp, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true})
	if err != nil || qr == nil || qr.GetText() == "" {
		return errors.New("图片中未识别到有效二维码，请核对原图")
	}
	return nil
}
