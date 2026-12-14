// Package imaging validates and prepares uploaded post and chat images.
package imaging

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/disintegration/imaging"
	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
	_ "golang.org/x/image/webp"
)

type Config struct {
	MaxSourcePixels    int64
	MaxSourceDimension int
	PostFullDimension  int
	PostThumbDimension int
	ChatFullDimension  int
	ChatThumbDimension int
	JPEGQuality        int
}

type Result struct {
	Full             []byte
	Thumb            []byte
	ContentType      string
	Ext              string
	Width            int
	Height           int
	ThumbWidth       int
	ThumbHeight      int
	ThumbContentType string
}

type Processor struct {
	cfg Config
}

func New(cfg Config) *Processor {
	return &Processor{cfg: cfg}
}

// Supports reports whether data is an image format this processor can handle.
// It only reads the image header and does not decode the pixels.
func (p *Processor) Supports(data []byte) bool {
	if len(data) == 0 {
		return false
	}

	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}

	_, _, ok := supportedFormat(format)
	return ok
}

func (p *Processor) Process(data []byte, purpose model.Purpose) (Result, error) {
	if len(data) == 0 {
		return Result{}, fmt.Errorf("%w: empty source", errs.ErrInvalidRequest)
	}

	imageConfig, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errs.ErrInvalidImage, err)
	}

	_, _, ok := supportedFormat(format)
	if !ok {
		return Result{}, fmt.Errorf("%w: %s", errs.ErrUnsupportedType, format)
	}

	if imageConfig.Width <= 0 || imageConfig.Height <= 0 {
		return Result{}, fmt.Errorf("%w: invalid dimensions", errs.ErrInvalidImage)
	}
	if int64(imageConfig.Width) > int64(p.cfg.MaxSourceDimension) ||
		int64(imageConfig.Height) > int64(p.cfg.MaxSourceDimension) ||
		int64(imageConfig.Width)*int64(imageConfig.Height) > p.cfg.MaxSourcePixels {
		return Result{}, fmt.Errorf(
			"%w: %dx%d exceeds limits",
			errs.ErrImageTooLarge,
			imageConfig.Width,
			imageConfig.Height,
		)
	}

	source, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errs.ErrInvalidImage, err)
	}

	fullMax, thumbMax := p.dimensions(purpose)
	full := fit(source, fullMax)
	thumb := fit(source, thumbMax)

	outputType := "image/jpeg"
	outputExt := ".jpg"
	if hasAlpha(full) {
		outputType = "image/png"
		outputExt = ".png"
	}

	fullData, err := encode(full, outputType, p.cfg.JPEGQuality)
	if err != nil {
		return Result{}, fmt.Errorf("encode full image: %w", err)
	}
	thumbData, err := encode(thumb, outputType, p.cfg.JPEGQuality)
	if err != nil {
		return Result{}, fmt.Errorf("encode thumbnail: %w", err)
	}

	fullBounds := full.Bounds()
	thumbBounds := thumb.Bounds()

	return Result{
		Full:             fullData,
		Thumb:            thumbData,
		ContentType:      outputType,
		Ext:              outputExt,
		Width:            fullBounds.Dx(),
		Height:           fullBounds.Dy(),
		ThumbWidth:       thumbBounds.Dx(),
		ThumbHeight:      thumbBounds.Dy(),
		ThumbContentType: outputType,
	}, nil
}

func (p *Processor) dimensions(purpose model.Purpose) (int, int) {
	if purpose == model.PurposeChat {
		return p.cfg.ChatFullDimension, p.cfg.ChatThumbDimension
	}

	return p.cfg.PostFullDimension, p.cfg.PostThumbDimension
}

func supportedFormat(format string) (string, string, bool) {
	switch format {
	case "jpeg":
		return "image/jpeg", ".jpg", true
	case "png":
		return "image/png", ".png", true
	case "webp":
		return "image/webp", ".webp", true
	default:
		return "", "", false
	}
}

func fit(source image.Image, maxDimension int) image.Image {
	bounds := source.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= maxDimension && height <= maxDimension {
		return source
	}

	if width >= height {
		return imaging.Resize(source, maxDimension, 0, imaging.Lanczos)
	}

	return imaging.Resize(source, 0, maxDimension, imaging.Lanczos)
}

func encode(img image.Image, contentType string, quality int) ([]byte, error) {
	var buf bytes.Buffer

	if contentType == "image/png" {
		if err := imaging.Encode(&buf, img, imaging.PNG); err != nil {
			return nil, err
		}
		return buf.Bytes(), nil
	}

	if err := imaging.Encode(
		&buf,
		img,
		imaging.JPEG,
		imaging.JPEGQuality(quality),
	); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

type opaqueImage interface {
	Opaque() bool
}

func hasAlpha(img image.Image) bool {
	if opaque, ok := img.(opaqueImage); ok {
		return !opaque.Opaque()
	}

	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := img.At(x, y).RGBA(); alpha != 0xffff {
				return true
			}
		}
	}

	return false
}
