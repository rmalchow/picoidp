package directory

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"testing"

	"gorm.io/gorm"
)

func isInvalid(err error, field string) bool {
	var inv *InvalidError
	return errors.As(err, &inv) && inv.Field == field
}

// The oidc "Client logo" requirement (logo-catalogue-frontend): a logo is an upload or nothing; a
// name is refused, and one an earlier release stored counts as no logo.
func TestClientLogoUploadOnly(t *testing.T) {
	each(t, func(t *testing.T, s *Service, gdb *gorm.DB) {
		ctx := context.Background()
		if _, _, err := s.CreateClient(ctx, System, RootID, ClientInput{Slug: "jf", Name: "Jellyfin", Logo: "jellyfin", GrantTypes: []string{"client_credentials"}, Confidential: true}); !isInvalid(err, "logo") {
			t.Errorf("create with a name: %v", err)
		}
		c, _, err := s.CreateClient(ctx, System, RootID, ClientInput{Slug: "jf", Name: "Jellyfin", GrantTypes: []string{"client_credentials"}, Confidential: true})
		if err != nil {
			t.Fatal(err)
		}
		name := "jellyfin"
		if _, err := s.UpdateClient(ctx, System, c.ID, ClientPatch{Logo: &name}); !isInvalid(err, "logo") {
			t.Errorf("update with a name: %v", err)
		}

		// A name stored by an earlier release: no logo, and "" clears it.
		if err := gdb.Table("directory_objects").Where("id = ?", c.ID).Update("logo", "jellyfin").Error; err != nil {
			t.Fatal(err)
		}
		c = must[Client](t)(s.Client(ctx, c.ID))
		if c.LogoName() != "" || c.LogoDigest() != "" {
			t.Errorf("stored name: %q %q", c.LogoName(), c.LogoDigest())
		}
		if _, err := s.ClientLogo(ctx, c.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("stored name served: %v", err)
		}
		none := ""
		if c = must[Client](t)(s.UpdateClient(ctx, System, c.ID, ClientPatch{Logo: &none})); c.Logo != "" {
			t.Errorf("cleared: %q", c.Logo)
		}

		// An upload, then the marker keeps it.
		var b bytes.Buffer
		_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 64)))
		img := must[ThemeImage](t)(NormalizeClientLogo(ctx, b.Bytes()))
		c = must[Client](t)(s.SetClientLogoImage(ctx, System, c.ID, img))
		marker := LogoUploadMarker
		if c = must[Client](t)(s.UpdateClient(ctx, System, c.ID, ClientPatch{Logo: &marker})); c.LogoName() != LogoUploadMarker {
			t.Errorf("upload marker: %q", c.LogoName())
		}
		head := must[ClientLogo](t)(s.ClientLogoHead(ctx, c.ID))
		if head.Digest != c.LogoDigest() || head.ContentType != "image/png" || head.Data != nil {
			t.Errorf("head: %+v", head)
		}
	})
}
