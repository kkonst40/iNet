package imaging

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
)

func TestProcessPostJPEGCreatesPreview(t *testing.T) {
	processor := newTestProcessor()

	result, err := processor.Process(encodeJPEG(t, 1000, 500), model.PurposePost)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}

	if result.ContentType != "image/jpeg" || result.Ext != ".jpg" {
		t.Fatalf("format = %s / %s, want image/jpeg / .jpg", result.ContentType, result.Ext)
	}
	if result.Width != 1000 || result.Height != 500 {
		t.Fatalf("full dimensions = %dx%d, want 1000x500", result.Width, result.Height)
	}
	if result.ThumbWidth != 640 || result.ThumbHeight != 320 {
		t.Fatalf("thumb dimensions = %dx%d, want 640x320", result.ThumbWidth, result.ThumbHeight)
	}

	decoded, format, err := image.Decode(bytes.NewReader(result.Thumb))
	if err != nil {
		t.Fatalf("decode thumb: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("thumb format = %s, want jpeg", format)
	}
	if decoded.Bounds().Dx() != 640 || decoded.Bounds().Dy() != 320 {
		t.Fatalf("decoded thumb = %v", decoded.Bounds())
	}
}

func TestProcessPNGWithAlphaPreservesAlpha(t *testing.T) {
	processor := newTestProcessor()

	result, err := processor.Process(encodeTransparentPNG(t, 320, 200), model.PurposePost)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}

	if result.ContentType != "image/png" || result.Ext != ".png" {
		t.Fatalf("format = %s / %s, want image/png / .png", result.ContentType, result.Ext)
	}
	if result.ThumbContentType != "image/png" {
		t.Fatalf("thumb content type = %s, want image/png", result.ThumbContentType)
	}
}

func TestProcessChatUsesSmallerDimensions(t *testing.T) {
	processor := newTestProcessor()

	result, err := processor.Process(encodeJPEG(t, 2000, 1000), model.PurposeChat)
	if err != nil {
		t.Fatalf("Process() error = %v", err)
	}

	if result.Width != 1600 || result.Height != 800 {
		t.Fatalf("full dimensions = %dx%d, want 1600x800", result.Width, result.Height)
	}
	if result.ThumbWidth != 320 || result.ThumbHeight != 160 {
		t.Fatalf("thumb dimensions = %dx%d, want 320x160", result.ThumbWidth, result.ThumbHeight)
	}
}

func TestProcessRejectsUnsupportedFormat(t *testing.T) {
	processor := newTestProcessor()

	_, err := processor.Process(encodeGIF(t), model.PurposePost)
	if !errors.Is(err, errs.ErrUnsupportedType) {
		t.Fatalf("Process() error = %v, want ErrUnsupportedType", err)
	}
}

func TestProcessRejectsInvalidAndTooLargeImages(t *testing.T) {
	processor := newTestProcessor()

	_, err := processor.Process([]byte("not an image"), model.PurposePost)
	if !errors.Is(err, errs.ErrInvalidImage) {
		t.Fatalf("invalid image error = %v, want ErrInvalidImage", err)
	}

	tooWide := image.NewRGBA(image.Rect(0, 0, 9000, 1))
	var buf bytes.Buffer
	if err := png.Encode(&buf, tooWide); err != nil {
		t.Fatalf("encode too wide image: %v", err)
	}

	_, err = processor.Process(buf.Bytes(), model.PurposePost)
	if !errors.Is(err, errs.ErrImageTooLarge) {
		t.Fatalf("too large image error = %v, want ErrImageTooLarge", err)
	}
}

func newTestProcessor() *Processor {
	return New(Config{
		MaxSourcePixels:    25_000_000,
		MaxSourceDimension: 8192,
		PostFullDimension:  2048,
		PostThumbDimension: 640,
		ChatFullDimension:  1600,
		ChatThumbDimension: 320,
		JPEGQuality:        85,
	})
}

func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode JPEG: %v", err)
	}

	return buf.Bytes()
}

func encodeTransparentPNG(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if x < width/2 {
				img.Set(x, y, color.RGBA{R: 255, A: 0})
			} else {
				img.Set(x, y, color.RGBA{G: 180, A: 255})
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}

	return buf.Bytes()
}

func encodeGIF(t *testing.T) []byte {
	t.Helper()

	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{
		color.RGBA{R: 255, A: 255},
		color.RGBA{B: 255, A: 255},
	})

	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode GIF: %v", err)
	}

	return buf.Bytes()
}
