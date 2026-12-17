// Package avatar generates small square avatars from uploaded profile photos.
package avatar

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"time"

	"github.com/disintegration/imaging"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	_ "golang.org/x/image/webp"
)

type Config struct {
	Size               int
	JPEGQuality        int
	MaxSourcePixels    int64
	MaxSourceDimension int
}

type Result struct {
	Data        []byte
	ContentType string
	Ext         string
}

type Generator struct {
	cfg Config
}

func New(cfg Config) *Generator {
	return &Generator{cfg: cfg}
}

// Generate decodes the first frame of the source image, applies EXIF
// orientation, center-crops it to a square and resizes it to the configured
// size. JPEG output is used unless the image has transparency, in which case
// PNG preserves the alpha channel.
func (g *Generator) Generate(data []byte) (result Result, err error) {
	start := time.Now()
	defer func() {
		metrics.ObserveProfileAvatarGeneration(time.Since(start), err)
	}()

	if len(data) == 0 {
		return Result{}, fmt.Errorf("%w: empty source", errs.ErrInvalidImage)
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errs.ErrInvalidImage, err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Result{}, fmt.Errorf("%w: invalid dimensions", errs.ErrInvalidImage)
	}
	if int64(cfg.Width) > int64(g.cfg.MaxSourceDimension) ||
		int64(cfg.Height) > int64(g.cfg.MaxSourceDimension) ||
		int64(cfg.Width)*int64(cfg.Height) > g.cfg.MaxSourcePixels {
		return Result{}, fmt.Errorf(
			"%w: %dx%d exceeds limits",
			errs.ErrImageTooLarge,
			cfg.Width,
			cfg.Height,
		)
	}

	source, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return Result{}, fmt.Errorf("%w: %w", errs.ErrInvalidImage, err)
	}

	thumb := imaging.Fill(source, g.cfg.Size, g.cfg.Size, imaging.Center, imaging.Lanczos)

	var buf bytes.Buffer
	if hasAlpha(thumb) {
		if err := imaging.Encode(&buf, thumb, imaging.PNG); err != nil {
			return Result{}, fmt.Errorf("encode PNG avatar: %w", err)
		}
		return Result{
			Data:        buf.Bytes(),
			ContentType: "image/png",
			Ext:         ".png",
		}, nil
	}

	if err := imaging.Encode(
		&buf,
		thumb,
		imaging.JPEG,
		imaging.JPEGQuality(g.cfg.JPEGQuality),
	); err != nil {
		return Result{}, fmt.Errorf("encode JPEG avatar: %w", err)
	}

	return Result{
		Data:        buf.Bytes(),
		ContentType: "image/jpeg",
		Ext:         ".jpg",
	}, nil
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
