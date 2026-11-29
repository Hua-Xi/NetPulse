package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
)

// Limit both decoded dimensions and the size of each WebView message on a 16-camera wall.
func wallThumbnail(data []byte) ([]byte, error) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 16_800_000 {
		return nil, errors.New("抓图尺寸过大，请降低摄像头抓图分辨率")
	}
	if cfg.Width <= 960 && cfg.Height <= 660 && len(data) <= 512<<10 {
		return data, nil
	}
	src, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("抓图不完整")
	}
	w, h := cfg.Width, cfg.Height
	if w > 960 {
		h = max(1, h*960/w)
		w = 960
	}
	if h > 660 {
		w = max(1, w*660/h)
		h = 660
	}
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			thumb.Set(x, y, src.At(x*cfg.Width/w, y*cfg.Height/h))
		}
	}
	var out bytes.Buffer
	if err = jpeg.Encode(&out, thumb, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
