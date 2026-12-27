package services

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
)

func TestToCoverJPEGConvertsPNG(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for x := 0; x < 64; x++ {
		for y := 0; y < 64; y++ {
			src.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 4), 128, 255})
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
	if len(out) > maxCoverBytes {
		t.Fatalf("output %d bytes exceeds limit", len(out))
	}
}

func TestToCoverJPEGRejectsGarbage(t *testing.T) {
	if _, err := toCoverJPEG([]byte("not an image")); err == nil {
		t.Fatal("expected decode error")
	}
}
