package directory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the WebP decoder
)

// Theme image limits (login-theming design.md Decision 9).
const (
	MaxThemeImageBytes = 2 << 20  // an upload
	maxThemeStored     = 4 << 20  // what the encoder produced
	maxThemeSide       = 8192     // source pixels on either side
	maxThemePixels     = 12582912 // source pixels in all: 4096×3072
)

// ThemeImage is a logo or background as stored: re-encoded by NormalizeLogo or
// NormalizeBackground.
type ThemeImage struct {
	ContentType string
	Data        []byte
	Digest      string // hex SHA-256 of Data

	Width, Height int // of Data; set by the normalisers, not stored
}

// normalizing admits one theme-image normalisation per process: even within the source caps a
// decode can take some 180 MiB at its peak, and two at once would double it.
var normalizing = make(chan struct{}, 1)

func sizeText(n int) string {
	if n%(1<<20) == 0 {
		return fmt.Sprintf("%d MiB", n>>20)
	}
	return fmt.Sprintf("%d KiB", n>>10)
}

// decodeImage refuses data over maxBytes, anything but PNG, JPEG and WebP (told by the content,
// not by a declared type), and a source over maxW×maxH or over maxPixels in all, reading only the
// header for the size; then decodes the pixels. Refusals are InvalidErrors naming field.
func decodeImage(data []byte, field string, maxBytes, maxW, maxH, maxPixels int) (image.Image, string, error) {
	if len(data) > maxBytes {
		return nil, "", invalid(field, "too_large", "must be at most "+sizeText(maxBytes))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg" && format != "webp") {
		return nil, "", invalid(field, "image_type", "must be a PNG, JPEG or WebP image")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxW || cfg.Height > maxH {
		return nil, "", invalid(field, "dimensions", fmt.Sprintf("must be at most %d×%d pixels", maxW, maxH))
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, "", invalid(field, "pixels", fmt.Sprintf("must have at most %d pixels in all (as 4096×3072)", maxPixels))
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", invalid(field, "not_an_image", "is not a readable image")
	}
	return img, format, nil
}

// fit is the size of a w×h image scaled down, keeping its aspect ratio, to fit maxW×maxH; an image
// that fits already keeps its size.
func fit(w, h, maxW, maxH int) (int, int) {
	if w <= maxW && h <= maxH {
		return w, h
	}
	r := math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h))
	return max(1, int(math.Round(float64(w)*r))), max(1, int(math.Round(float64(h)*r)))
}

// NormalizeLogo checks an uploaded logo and re-encodes it from its pixels, scaled down to fit
// 512×128: JPEG stays JPEG (quality 90), PNG and WebP become PNG. Only the pixels survive (no
// EXIF, no colour profile); EXIF orientation is not applied, so a photo stored sideways with a
// rotation tag stays sideways. ctx bounds the wait for the one normalisation at a time.
func NormalizeLogo(ctx context.Context, data []byte) (ThemeImage, error) {
	return normalizeTheme(ctx, data, "logo", 512, 128, false)
}

// NormalizeBackground is NormalizeLogo for a background: scaled down to fit 2560×1600, composited
// onto white and always stored as JPEG (quality 85).
func NormalizeBackground(ctx context.Context, data []byte) (ThemeImage, error) {
	return normalizeTheme(ctx, data, "background", 2560, 1600, true)
}

// NormalizeClientLogo is NormalizeLogo for a client's own logo (client-logos design.md Decision 5):
// scaled down to fit 256×256, sharing the one normalisation at a time with the theme images.
func NormalizeClientLogo(ctx context.Context, data []byte) (ThemeImage, error) {
	return normalizeTheme(ctx, data, "logo", 256, 256, false)
}

func normalizeTheme(ctx context.Context, data []byte, field string, maxW, maxH int, opaque bool) (ThemeImage, error) {
	if len(data) > MaxThemeImageBytes {
		return ThemeImage{}, invalid(field, "too_large", "must be at most "+sizeText(MaxThemeImageBytes))
	}
	select {
	case normalizing <- struct{}{}:
	case <-ctx.Done():
		return ThemeImage{}, ctx.Err()
	}
	defer func() { <-normalizing }()

	src, format, err := decodeImage(data, field, MaxThemeImageBytes, maxThemeSide, maxThemeSide, maxThemePixels)
	if err != nil {
		return ThemeImage{}, err
	}
	b := src.Bounds()
	w, h := fit(b.Dx(), b.Dy(), maxW, maxH)
	var dst draw.Image
	if opaque {
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		dst = rgba
	} else {
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	op := draw.Over // onto white for a background; onto transparent for a logo, the same as Src
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, op)
	} else {
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, op, nil)
	}
	var out bytes.Buffer
	img := ThemeImage{Width: w, Height: h}
	switch {
	case opaque:
		img.ContentType = "image/jpeg"
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
	case format == "jpeg":
		img.ContentType = "image/jpeg"
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 90})
	default:
		img.ContentType = "image/png"
		err = png.Encode(&out, dst)
	}
	if err != nil {
		return ThemeImage{}, err
	}
	if out.Len() > maxThemeStored {
		return ThemeImage{}, invalid(field, "too_large", "is too large once re-encoded (at most "+sizeText(maxThemeStored)+"); use a simpler image")
	}
	img.Data = out.Bytes()
	sum := sha256.Sum256(img.Data)
	img.Digest = hex.EncodeToString(sum[:])
	return img, nil
}
