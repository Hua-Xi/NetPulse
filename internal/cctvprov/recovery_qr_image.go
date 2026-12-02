// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// ValidateRecoveryQRImage checks the original image offline. Decodability
// establishes that a symbol is present, not its issuer or device ownership.
// Do not return, store, or log the decoded challenge.
func ValidateRecoveryQRImage(data []byte) error {
	if len(data) == 0 || len(data) > 4<<20 {
		return errors.New("二维码图片为空或超过 4 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 6_000_000 {
		return errors.New("请使用不超过 600 万像素且长边不超过 4096 的 PNG 或 JPEG 二维码")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return errors.New("二维码图片损坏，请重新选择原件")
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return errors.New("无法读取二维码图像像素")
	}
	result, err := qrcode.NewQRCodeReader().Decode(bitmap, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true})
	if err != nil || len(result.GetRawBytes()) == 0 || result.GetText() == "" {
		return errors.New("未识别到有内容的二维码，请保留四周白边并重新选择原件")
	}
	return nil
}
