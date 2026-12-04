package directory

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
	"time"
)

// webpSolid is a lossless WebP of w×h pixels of one opaque colour. Each of the five prefix codes
// is a "simple code" of a single symbol, which takes no bits, so the pixel data is empty.
func webpSolid(w, h int, r, g, b uint8) []byte {
	var bits []bool
	put := func(v uint32, n int) {
		for i := range n {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	put(uint32(w-1), 14)
	put(uint32(h-1), 14)
	put(0, 1) // alpha unused
	put(0, 3) // version
	put(0, 1) // no transform
	put(0, 1) // no colour cache
	put(0, 1) // no meta prefix codes
	// The codes of green, red, blue, alpha and distance.
	for _, sym := range []uint8{g, r, b, 255, 0} {
		put(1, 1) // simple code
		put(0, 1) // one symbol
		put(1, 1) // of 8 bits
		put(uint32(sym), 8)
	}
	data := []byte{0x2f}
	for i := 0; i < len(bits); i += 8 {
		var c byte
		for j := 0; j < 8 && i+j < len(bits); j++ {
			if bits[i+j] {
				c |= 1 << j
			}
		}
		data = append(data, c)
	}
	if len(data)%2 == 1 {
		data = append(data, 0)
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	_ = binary.Write(&out, binary.LittleEndian, uint32(4+8+len(data)))
	out.WriteString("WEBPVP8L")
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(data)))
	out.Write(data)
	return out.Bytes()
}

// pngDeclaring is a valid small PNG whose header claims w×h pixels (checksum fixed up).
func pngDeclaring(t *testing.T, w, h int) []byte {
	data := pngBytes(t, testImage(4, 4))
	// signature (8), length (4), "IHDR" (4), width (4), height (4), …, CRC at 29.
	binary.BigEndian.PutUint32(data[16:], uint32(w))
	binary.BigEndian.PutUint32(data[20:], uint32(h))
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func decoded(t *testing.T, img ThemeImage) (image.Config, string) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(img.Data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != img.Width || cfg.Height != img.Height {
		t.Errorf("reported %d×%d, stored %d×%d", img.Width, img.Height, cfg.Width, cfg.Height)
	}
	return cfg, format
}

func TestNormalizeThemeImages(t *testing.T) {
	// A large PNG logo is fitted, keeping its aspect ratio.
	logo, err := NormalizeLogo(ctx, pngBytes(t, testImage(2000, 400)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg, f := decoded(t, logo); f != "png" || logo.ContentType != "image/png" || cfg.Width != 512 || cfg.Height != 102 {
		t.Errorf("logo %s %d×%d", f, cfg.Width, cfg.Height)
	}

	// A small JPEG logo keeps its size and format.
	var j bytes.Buffer
	if err := jpeg.Encode(&j, testImage(300, 80), nil); err != nil {
		t.Fatal(err)
	}
	small, err := NormalizeLogo(ctx, j.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if cfg, f := decoded(t, small); f != "jpeg" || small.ContentType != "image/jpeg" || cfg.Width != 300 || cfg.Height != 80 {
		t.Errorf("small logo %s %d×%d", f, cfg.Width, cfg.Height)
	}

	// A WebP background is fitted and stored as JPEG.
	bg, err := NormalizeBackground(ctx, webpSolid(4000, 2500, 30, 90, 160))
	if err != nil {
		t.Fatal(err)
	}
	if cfg, f := decoded(t, bg); f != "jpeg" || bg.ContentType != "image/jpeg" || cfg.Width != 2560 || cfg.Height != 1600 {
		t.Errorf("background %s %d×%d", f, cfg.Width, cfg.Height)
	}

	// A transparent PNG background is composited onto white.
	clear := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	tb, err := NormalizeBackground(ctx, pngBytes(t, clear))
	if err != nil {
		t.Fatal(err)
	}
	img, f, err := image.Decode(bytes.NewReader(tb.Data))
	if err != nil || f != "jpeg" {
		t.Fatalf("transparent background: %s %v", f, err)
	}
	if r, g, b, _ := img.At(32, 32).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Errorf("transparent background not white: %d %d %d", r>>8, g>>8, b>>8)
	}

	// EXIF is gone.
	ex, err := NormalizeLogo(ctx, jpegWithExif(t))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ex.Data, []byte("Exif")) || bytes.Contains(ex.Data, []byte("GPS-SECRET")) {
		t.Error("EXIF kept")
	}

	// Refusals name the field.
	_, err = NormalizeBackground(ctx, pngDeclaring(t, 30000, 30000))
	wantInvalid(t, err, "background")
	_, err = NormalizeLogo(ctx, make([]byte, MaxThemeImageBytes+1))
	wantInvalid(t, err, "logo")
	_, err = NormalizeLogo(ctx, []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))
	wantInvalid(t, err, "logo")

	// The pixel cap: 4096×3072 in, one row more out.
	if _, err := NormalizeBackground(ctx, pngBytes(t, image.NewGray(image.Rect(0, 0, 4096, 3072)))); err != nil {
		t.Errorf("4096×3072: %v", err)
	}
	_, err = NormalizeBackground(ctx, pngBytes(t, image.NewGray(image.Rect(0, 0, 4096, 3073))))
	wantInvalid(t, err, "background")
}

// The crafted header is read as declared, so the refusal above is the pixel cap's.
func TestPNGDeclaringIsReadable(t *testing.T) {
	cfg, err := png.DecodeConfig(bytes.NewReader(pngDeclaring(t, 30000, 30000)))
	if err != nil || cfg.Width != 30000 || cfg.Height != 30000 {
		t.Fatalf("crafted header: %v %+v", err, cfg)
	}
}

func TestNormalizeOneAtATime(t *testing.T) {
	data := pngBytes(t, testImage(64, 16))
	normalizing <- struct{}{} // another normalisation holds the semaphore

	// A caller whose context ends gives up.
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := NormalizeLogo(c, data); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: got %v", err)
	}

	// Another waits until the first is done.
	done := make(chan error, 1)
	go func() { _, err := NormalizeLogo(ctx, data); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("did not wait: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	<-normalizing
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
