package directory

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

// webp1x1 is a 1×1 lossless WebP.
const webp1x1 = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

func testImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, x%h, color.RGBA{200, 10, 10, 255})
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// jpegWithExif is a JPEG with an APP1 Exif segment right after the start-of-image marker.
func jpegWithExif(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, testImage(64, 64), nil); err != nil {
		t.Fatal(err)
	}
	payload := []byte("Exif\x00\x00GPS-SECRET-LOCATION")
	seg := append([]byte{0xFF, 0xE1, 0, byte(len(payload) + 2)}, payload...)
	data := b.Bytes()
	return append(append(append([]byte{}, data[:2]...), seg...), data[2:]...)
}

func TestAvatar(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		alice := must[User](t)(s.CreateUser(ctx, carol, RootID, user("alice")))
		bob := must[User](t)(s.CreateUser(ctx, carol, RootID, user("bob")))
		later := time.Date(2026, 12, 2, 13, 0, 0, 0, time.UTC)
		s.now = func() time.Time { return later }

		a := must[Avatar](t)(NormalizeAvatar(pngBytes(t, testImage(256, 256))))
		if err := s.SetAvatar(ctx, carol, alice.ID, a); err != nil {
			t.Fatal(err)
		}
		got := must[Avatar](t)(s.Avatar(ctx, alice.ID))
		if got.ContentType != "image/png" || got.Digest != a.Digest || !bytes.Equal(got.Data, a.Data) {
			t.Errorf("read back: %s %s", got.ContentType, got.Digest)
		}
		if d := must[string](t)(s.AvatarDigest(ctx, alice.ID)); d != a.Digest {
			t.Errorf("digest %q", d)
		}
		if u := must[User](t)(s.User(ctx, alice.ID)); !u.UpdatedAt.Equal(later) {
			t.Errorf("updated_at %v", u.UpdatedAt)
		}

		// JPEG stays JPEG without EXIF; WebP becomes PNG.
		j := must[Avatar](t)(NormalizeAvatar(jpegWithExif(t)))
		if j.ContentType != "image/jpeg" || bytes.Contains(j.Data, []byte("Exif")) || bytes.Contains(j.Data, []byte("GPS-SECRET")) {
			t.Errorf("jpeg: %s, exif kept", j.ContentType)
		}
		w, _ := base64.StdEncoding.DecodeString(webp1x1)
		if wa := must[Avatar](t)(NormalizeAvatar(w)); wa.ContentType != "image/png" {
			t.Errorf("webp stored as %s", wa.ContentType)
		}

		// Too large in pixels, and not an image: refused, previous avatar stays.
		big := pngBytes(t, image.NewGray(image.Rect(0, 0, 4000, 3000)))
		for _, bad := range [][]byte{big, []byte("<html><script>alert(1)</script></html>")} {
			_, err := NormalizeAvatar(bad)
			if ie, ok := err.(*InvalidError); !ok || ie.Field != "avatar" {
				t.Errorf("got %v, want avatar invalid", err)
			}
		}
		if got := must[Avatar](t)(s.Avatar(ctx, alice.ID)); got.Digest != a.Digest {
			t.Error("previous avatar replaced")
		}

		// Audited without image data.
		evs := events(t, gdb, "user.avatar.set")
		if len(evs) != 1 || evs[0].Target() != alice.ID || !strings.Contains(evs[0].Detail, `"content_type":"image/png"`) || len(evs[0].Detail) > 300 {
			t.Errorf("set events: %+v", evs)
		}
		if err := s.RemoveAvatar(ctx, carol, alice.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveAvatar(ctx, carol, alice.ID); err != nil {
			t.Fatal(err)
		}
		if n := len(events(t, gdb, "user.avatar.remove")); n != 1 {
			t.Errorf("%d remove events", n)
		}
		wantErr(t, func() error { _, err := s.Avatar(ctx, alice.ID); return err }(), ErrNotFound)

		// Deleting the user deletes the avatar.
		if err := s.SetAvatar(ctx, carol, bob.ID, j); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteUser(ctx, carol, bob.ID); err != nil {
			t.Fatal(err)
		}
		var n int64
		if err := gdb.Model(&Avatar{}).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%d avatars left, %v", n, err)
		}
	})
}
