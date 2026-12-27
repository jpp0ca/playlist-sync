package services

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"
)

func TestToCoverJPEGConvertsPNG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 203))
	for x := 0; x < 300; x++ {
		for y := 0; y < 203; y++ {
			src.Set(x, y, color.RGBA{uint8(x % 256), uint8(y % 256), 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}

	out, err := toCoverJPEG(buf.Bytes())
	if err != nil {
		t.Fatalf("toCoverJPEG: %v", err)
	}
	if ct := http.DetectContentType(out); ct != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %s", ct)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode output config: %v", err)
	}
	if cfg.Width != 203 || cfg.Height != 203 {
		t.Fatalf("expected 203x203 square crop, got %dx%d", cfg.Width, cfg.Height)
	}
	if len(out) > maxCoverBytes {
		t.Fatalf("output %d bytes exceeds limit", len(out))
	}
}

func TestToCoverJPEGRejectsGarbage(t *testing.T) {
	if _, err := toCoverJPEG([]byte("not an image")); err == nil {
		t.Fatal("expected decode error")
	}
}
