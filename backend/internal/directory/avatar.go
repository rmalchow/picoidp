package directory

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image/jpeg"
	"image/png"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Avatar limits (design.md Decision 6 of the profile change).
const (
	MaxAvatarBytes  = 256 << 10
	MaxAvatarPixels = 512
)

// Avatar is a user's picture, re-encoded by NormalizeAvatar.
type Avatar struct {
	UserID      uuid.UUID `gorm:"column:user_id;primaryKey"`
	ContentType string    `gorm:"column:content_type"`
	Data        []byte    `gorm:"column:data"`
	Digest      string    `gorm:"column:digest"` // hex SHA-256 of Data
	UpdatedAt   time.Time `gorm:"column:updated_at"`

	Width, Height int `gorm:"-"`
}

func (Avatar) TableName() string { return "avatars" }

// NormalizeAvatar checks an uploaded image and re-encodes it from its pixels: JPEG stays JPEG
// (quality 90), PNG and WebP become PNG. No byte of the upload other than its pixels survives.
func NormalizeAvatar(data []byte) (Avatar, error) {
	img, format, err := decodeImage(data, "avatar", MaxAvatarBytes, MaxAvatarPixels, MaxAvatarPixels, MaxAvatarPixels*MaxAvatarPixels)
	if err != nil {
		return Avatar{}, err
	}
	cfg := img.Bounds()
	var out bytes.Buffer
	a := Avatar{Width: cfg.Dx(), Height: cfg.Dy()}
	if format == "jpeg" {
		a.ContentType = "image/jpeg"
		err = jpeg.Encode(&out, img, &jpeg.Options{Quality: 90})
	} else {
		a.ContentType = "image/png"
		err = png.Encode(&out, img)
	}
	if err != nil {
		return Avatar{}, err
	}
	a.Data = out.Bytes()
	sum := sha256.Sum256(a.Data)
	a.Digest = hex.EncodeToString(sum[:])
	return a, nil
}

// SetAvatar replaces the user's avatar with a, which NormalizeAvatar produced.
func (s *Service) SetAvatar(ctx context.Context, actor Actor, userID uuid.UUID, a Avatar) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		r, err := lockAs(tx, userID, KindUserN)
		if err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&Avatar{}).Error; err != nil {
			return err
		}
		a.UserID, a.UpdatedAt = userID, s.ts()
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		if err := updateObject(tx, userID, map[string]any{"updated_at": a.UpdatedAt}); err != nil {
			return err
		}
		return s.record(tx, actor, "user.avatar.set", userID, KindUser, nil, map[string]any{
			"username": r.Name, "content_type": a.ContentType, "bytes": len(a.Data),
			"width": a.Width, "height": a.Height,
		})
	})
}

// RemoveAvatar removes the user's avatar; removing none is a no-op without an event.
func (s *Service) RemoveAvatar(ctx context.Context, actor Actor, userID uuid.UUID) error {
	return s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		r, err := lockAs(tx, userID, KindUserN)
		if err != nil {
			return err
		}
		res := tx.Where("user_id = ?", userID).Delete(&Avatar{})
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		if err := updateObject(tx, userID, map[string]any{"updated_at": s.ts()}); err != nil {
			return err
		}
		return s.record(tx, actor, "user.avatar.remove", userID, KindUser, nil, map[string]any{"username": r.Name})
	})
}

// Avatar returns the avatar of an active user; ErrNotFound when there is none, the user is
// inactive or unknown.
func (s *Service) Avatar(ctx context.Context, userID uuid.UUID) (Avatar, error) {
	return s.avatar(ctx, userID, "avatars.*")
}

// AvatarHead is Avatar without the image's bytes: what a revalidation needs.
func (s *Service) AvatarHead(ctx context.Context, userID uuid.UUID) (Avatar, error) {
	return s.avatar(ctx, userID, "avatars.user_id, avatars.content_type, avatars.digest, avatars.updated_at")
}

func (s *Service) avatar(ctx context.Context, userID uuid.UUID, cols string) (Avatar, error) {
	var row struct {
		Avatar
		Enabled    bool       `gorm:"column:enabled"`
		ExpiresAt  *time.Time `gorm:"column:expires_at"`
		ApprovedAt *time.Time `gorm:"column:approved_at"`
	}
	err := s.db.WithContext(ctx).Table("avatars").
		Select(cols+", o.enabled AS enabled, o.expires_at AS expires_at, o.approved_at AS approved_at").
		Joins("JOIN directory_objects o ON o.id = avatars.user_id").
		Where("avatars.user_id = ?", userID).Take(&row).Error
	if err != nil {
		return Avatar{}, mapErr(err, ErrNotFound)
	}
	if !(User{Enabled: row.Enabled, ExpiresAt: row.ExpiresAt, ApprovedAt: row.ApprovedAt}).Active(s.now()) {
		return Avatar{}, ErrNotFound
	}
	return row.Avatar, nil
}

// AvatarDigest returns the digest of the user's avatar, "" when there is none.
func (s *Service) AvatarDigest(ctx context.Context, userID uuid.UUID) (string, error) {
	var digests []string
	err := s.db.WithContext(ctx).Model(&Avatar{}).Where("user_id = ?", userID).Limit(1).Pluck("digest", &digests).Error
	if err != nil || len(digests) == 0 {
		return "", err
	}
	return digests[0], nil
}
