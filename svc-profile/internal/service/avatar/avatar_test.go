package avatar

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
)

func TestGenerateJPEG(t *testing.T) {
	generator := testGenerator()
	data := encodeJPEG(t, makeOpaqueImage(400, 300))

	result, err := generator.Generate(data)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.ContentType != "image/jpeg" || result.Ext != ".jpg" {
		t.Fatalf("content type = %q, ext = %q", result.ContentType, result.Ext)
	}
	assertSize(t, result.Data, 64, 64)
}

func TestGenerateOpaquePNGUsesJPEG(t *testing.T) {
	generator := testGenerator()
	data := encodePNG(t, makeOpaqueImage(400, 300))

	result, err := generator.Generate(data)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.ContentType != "image/jpeg" || result.Ext != ".jpg" {
		t.Fatalf("content type = %q, ext = %q", result.ContentType, result.Ext)
	}
}

func TestGenerateTransparentPNGPreservesAlpha(t *testing.T) {
	generator := testGenerator()
	data := encodePNG(t, transparentImage(400, 300))

	result, err := generator.Generate(data)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.ContentType != "image/png" || result.Ext != ".png" {
		t.Fatalf("content type = %q, ext = %q", result.ContentType, result.Ext)
	}
	assertSize(t, result.Data, 64, 64)
}

func TestGenerateGIF(t *testing.T) {
	generator := testGenerator()
	data := encodeGIF(t, makeOpaqueImage(400, 300))

	result, err := generator.Generate(data)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.ContentType != "image/jpeg" || result.Ext != ".jpg" {
		t.Fatalf("content type = %q, ext = %q", result.ContentType, result.Ext)
	}
}

func TestGenerateWebP(t *testing.T) {
	// 1x1 WebP fixture.
	data, err := base64.StdEncoding.DecodeString(
		"UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA",
	)
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}

	generator := testGenerator()
	result, err := generator.Generate(data)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if result.ContentType != "image/jpeg" {
		t.Fatalf("content type = %q, want image/jpeg", result.ContentType)
	}
	assertSize(t, result.Data, 64, 64)
}

func TestGenerateRejectsInvalidImage(t *testing.T) {
	generator := testGenerator()

	_, err := generator.Generate([]byte("not an image"))
	if !errors.Is(err, errs.ErrInvalidImage) {
		t.Fatalf("Generate() error = %v, want ErrInvalidImage", err)
	}
}

func TestGenerateRejectsTooManyPixels(t *testing.T) {
	generator := New(Config{
		Size:               64,
		JPEGQuality:        80,
		MaxSourcePixels:    50,
		MaxSourceDimension: 2048,
	})

	_, err := generator.Generate(encodePNG(t, makeOpaqueImage(20, 20)))
	if !errors.Is(err, errs.ErrImageTooLarge) {
		t.Fatalf("Generate() error = %v, want ErrImageTooLarge", err)
	}
}

func TestGenerateRejectsTooLargeDimension(t *testing.T) {
	generator := New(Config{
		Size:               64,
		JPEGQuality:        80,
		MaxSourcePixels:    1_000_000,
		MaxSourceDimension: 10,
	})

	_, err := generator.Generate(encodePNG(t, makeOpaqueImage(20, 20)))
	if !errors.Is(err, errs.ErrImageTooLarge) {
		t.Fatalf("Generate() error = %v, want ErrImageTooLarge", err)
	}
}

func testGenerator() *Generator {
	return New(Config{
		Size:               64,
		JPEGQuality:        80,
		MaxSourcePixels:    1_000_000,
		MaxSourceDimension: 2048,
	})
}

func makeOpaqueImage(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 20, G: 80, B: 160, A: 255})
		}
	}
	return img
}

func transparentImage(width, height int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			alpha := uint8(255)
			if x < width/2 {
				alpha = 0
			}
			img.Set(x, y, color.NRGBA{R: 200, G: 40, B: 40, A: alpha})
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func encodeGIF(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

func assertSize(t *testing.T, data []byte, width, height int) {
	t.Helper()

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode generated avatar: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != width || bounds.Dy() != height {
		t.Fatalf("avatar size = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), width, height)
	}
}
