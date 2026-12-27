package services

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"

	// Register decoders for formats served by Spotify and YouTube image CDNs.
	_ "image/png"

	_ "golang.org/x/image/webp"
)

// maxCoverBytes is the strictest provider limit (Spotify: 256KB JPEG).
const maxCoverBytes = 256 * 1024

// toCoverJPEG re-encodes any supported image (JPEG, PNG, WebP) as a 1:1 square JPEG
// small enough for both Spotify and YouTube playlist cover uploads.
func toCoverJPEG(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode cover image: %w", err)
	}
	img = cropSquare(img)
	for quality := 90; quality >= 40; quality -= 10 {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
			return nil, fmt.Errorf("encode cover jpeg: %w", err)
		}
		if buf.Len() <= maxCoverBytes {
			return buf.Bytes(), nil
		}
	}
	return nil, fmt.Errorf("cover image exceeds %d bytes even at lowest quality", maxCoverBytes)
}

// cropSquare center-crops non-square images to 1:1 (YouTube rejects other ratios except 16:9).
func cropSquare(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == h {
		return src
	}
	side := w
	if h < side {
		side = h
	}
	x0 := b.Min.X + (w-side)/2
	y0 := b.Min.Y + (h-side)/2
	if sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return sub.SubImage(image.Rect(x0, y0, x0+side, y0+side))
	}
	dst := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			dst.Set(x, y, src.At(x0+x, y0+y))
		}
	}
	return dst
}
