package directory

import (
	"bytes"
	"context"
	"errors"
	"image"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/idp/backend/internal/db"
)

// DefaultSettingsID keys the default's settings row; a client's row is keyed by the client's id.
// Generated ids are UUIDv7, never nil (login-theming design.md Decision 2).
var DefaultSettingsID = uuid.Nil

// Settings is one scope's row of the settings table: the default's, or one client's. Its groups
// of columns: the login theme, which a client's row inherits field by field from the default's,
// and the sign-in setting, which only the default's row carries (login-theming design.md
// Decision 15, one-sign-in-setting design.md Decision 1).
type Settings struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	Theme     Theme     `gorm:"embedded"`
	Policy    Policy    `gorm:"embedded"`
	UpdatedAt time.Time `gorm:"column:updated_at"` // zero when nothing is stored
}

func (Settings) TableName() string { return "settings" }

// IsZero reports a row with every group empty: such a row is not kept.
func (s Settings) IsZero() bool { return s.Theme.IsZero() && s.Policy.IsZero() }

// settingsCols are every column but the images' bytes, which are megabytes.
var settingsCols = []string{"id", "wordmark", "heading", "message", "accent", "font", "corners", "shadow", "topbar", "logo_plate", "background_preset", "logo_type", "logo_digest",
	"background_type", "background_digest", "theme_locked", "passkey_first_factor", "second_factor_required", "second_factor_methods",
	"second_factor_user_verification", "mail_fallback", "admin_second_factor_methods", "admin_require_user_verification",
	"admin_refuse_passkey_alone", "admin_refuse_mail_fallback", "allow_signup", "require_approval",
	"signup_folder_id", "updated_at"}

// readSettings is the one read path of the settings: the default's row and, when clientID or
// slug names one, a directory client's row (never the admin client's), without image bytes. A
// scope without a row reads as empty settings; found reports the client's row. Every public read
// wraps it, so that a later overlay (configured settings, design.md Decision 15) has one place to
// wrap.
func (s *Service) readSettings(ctx context.Context, clientID uuid.UUID, slug string) (def, own Settings, found bool, err error) {
	q := s.db.WithContext(ctx).Select(settingsCols)
	switch {
	case slug != "":
		q = q.Where("id = ? OR id = (SELECT id FROM directory_objects WHERE kind = ? AND name_unique = ? AND id <> ?)", DefaultSettingsID, KindClientN, slug, AdminClientID)
	case clientID != DefaultSettingsID && clientID != AdminClientID:
		q = q.Where("id IN ?", []uuid.UUID{DefaultSettingsID, clientID})
	default:
		q = q.Where("id = ?", DefaultSettingsID)
	}
	var rows []Settings
	if err := q.Find(&rows).Error; err != nil {
		return def, own, false, err
	}
	for _, r := range rows {
		r.UpdatedAt = db.UTC(r.UpdatedAt)
		if r.ID == DefaultSettingsID {
			def = r
		} else {
			own, found = r, true
		}
	}
	if !found && clientID != DefaultSettingsID {
		own.ID = clientID
	}
	if s.conf == nil {
		return def, own, found, nil
	}
	return s.overlaid(ctx, clientID, slug, def, own, found)
}

// overlaid lays the configured settings over the rows readSettings read (settings-provisioning
// design.md Decisions 7, 8). A configured client counts as having settings while it exists: by
// object id without a stored row, its existence is checked; by client_id, its object id must be
// the one resolved at start (a client recreated under the same client_id gets nothing).
func (s *Service) overlaid(ctx context.Context, clientID uuid.UUID, slug string, def, own Settings, found bool) (Settings, Settings, bool, error) {
	s.conf.def.apply(&def)
	cid := clientID
	if slug != "" {
		id, ok := s.conf.bySlug[slug]
		if !ok {
			return def, own, found, nil
		}
		cid = id
	}
	sc, ok := s.conf.byID[cid]
	if !ok || cid == DefaultSettingsID {
		return def, own, found, nil
	}
	if found && own.ID != cid {
		return def, own, found, nil
	}
	if !found {
		var ids []uuid.UUID
		if err := s.db.WithContext(ctx).Model(&clientRow{}).Where("id = ?", cid).Limit(1).Pluck("id", &ids).Error; err != nil {
			return def, own, found, err
		}
		if len(ids) == 0 {
			return def, own, found, nil
		}
		own, found = Settings{ID: cid}, true
	}
	sc.apply(&own)
	return def, own, found, nil
}

// Settings returns the settings stored for id (DefaultSettingsID or a client's id), without image
// bytes and without inheritance: empty settings when none are stored.
func (s *Service) Settings(ctx context.Context, id uuid.UUID) (Settings, error) {
	def, own, _, err := s.readSettings(ctx, id, "")
	if id == DefaultSettingsID {
		return def, err
	}
	return own, err
}

// PageSettings returns the default's settings and those of the directory client whose client_id
// is slug ("" for none): what a page merges. One query. A slug over MaxSlug, or one no stored
// slug can equal (unstorable), names no client and is not sent to the database (request-limits
// design Decision 5): the default's alone.
func (s *Service) PageSettings(ctx context.Context, slug string) (def, client Settings, err error) {
	if len(slug) > MaxSlug || unstorable(slug) {
		slug = ""
	}
	def, client, _, err = s.readSettings(ctx, DefaultSettingsID, slug)
	return def, client, err
}

// SettingsPair returns the default's settings and those stored for id, reporting whether a row is
// stored for id. With DefaultSettingsID both are the default's.
func (s *Service) SettingsPair(ctx context.Context, id uuid.UUID) (def, own Settings, found bool, err error) {
	def, own, found, err = s.readSettings(ctx, id, "")
	if id == DefaultSettingsID {
		return def, def, true, err
	}
	return def, own, found, err
}

// ThemeImageDigest returns the content type and digest of a theme's logo or background
// ("logo" or "background"), without reading the image; ErrNotFound when there is none.
func (s *Service) ThemeImageDigest(ctx context.Context, id uuid.UUID, which string) (contentType, digest string, err error) {
	st, err := s.Settings(ctx, id)
	if err != nil {
		return "", "", err
	}
	if contentType, digest = st.Theme.Image(which); digest == "" {
		return "", "", ErrNotFound
	}
	return contentType, digest, nil
}

// ThemeImage returns a theme's logo or background; ErrNotFound when there is none. It is the
// one read of the images' bytes.
func (s *Service) ThemeImage(ctx context.Context, id uuid.UUID, which string) (ThemeImage, error) {
	if sc, ok := s.configuredScope(id); ok {
		if img := sc.image(which); img != nil {
			if id != DefaultSettingsID {
				if found, err := exists(s.db.WithContext(ctx), &clientRow{}, "id = ?", id); err != nil {
					return ThemeImage{}, err
				} else if !found {
					return ThemeImage{}, ErrNotFound
				}
			}
			return *img, nil
		}
	}
	return readThemeImage(s.db.WithContext(ctx), id, which)
}

func readThemeImage(tx *gorm.DB, id uuid.UUID, which string) (ThemeImage, error) {
	if (which != "logo" && which != "background") || id == AdminClientID {
		return ThemeImage{}, ErrNotFound
	}
	var row struct {
		Data        []byte `gorm:"column:data"`
		ContentType string `gorm:"column:content_type"`
		Digest      string `gorm:"column:digest"`
	}
	err := tx.Model(&Settings{}).Select(which+" AS data", which+"_type AS content_type", which+"_digest AS digest").
		Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && row.Data == nil) {
		return ThemeImage{}, ErrNotFound
	} else if err != nil {
		return ThemeImage{}, err
	}
	img := ThemeImage{ContentType: row.ContentType, Data: row.Data, Digest: row.Digest}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(row.Data)); err == nil {
		img.Width, img.Height = cfg.Width, cfg.Height
	}
	return img, nil
}

// scope is the audit target of a settings write and its lock already taken.
type scope struct {
	target uuid.UUID
	kind   string
	detail map[string]any // the event detail's naming part
}

// lockScope locks the owner of id's settings (Decision 10: the tree for the default, the client's
// row for a client) and names it for the audit trail: the default as {group: "default"}.
func lockScope(tx *gorm.DB, id uuid.UUID, group string) (scope, error) {
	if id == DefaultSettingsID {
		if err := LockTree(tx); err != nil {
			return scope{}, err
		}
		return scope{target: RootID, kind: KindFolder, detail: map[string]any{group: "default"}}, nil
	}
	r, err := lockAs(tx, id, KindClientN)
	if err != nil {
		return scope{}, err
	}
	return scope{target: r.ID, kind: KindClient, detail: map[string]any{"client_id": r.Name}}, nil
}

// takeSettings reads id's stored row inside a write, after lockScope, with a locking read so that
// it sees the latest committed row whatever the isolation level.
func takeSettings(tx *gorm.DB, id uuid.UUID) (Settings, bool, error) {
	st := Settings{ID: id}
	err := tx.Clauses(lockUpdate).Select(settingsCols).Where("id = ?", id).Take(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Settings{ID: id}, false, nil
	}
	st.UpdatedAt = db.UTC(st.UpdatedAt)
	return st, err == nil, err
}

// saveSettings writes a changed row: deleted when it is empty (its UpdatedAt then zero, as for
// nothing stored), created when new, and in any case only cols plus updated_at updated, never the
// whole struct (it was read without the images' bytes).
func (s *Service) saveSettings(tx *gorm.DB, st *Settings, found bool, cols map[string]any) error {
	st.UpdatedAt = s.ts()
	if st.IsZero() {
		st.UpdatedAt = time.Time{}
		if !found {
			return nil
		}
		return tx.Delete(&Settings{}, "id = ?", st.ID).Error
	}
	if !found {
		// The whole row, the images' bytes NULL; then the given columns (an image's bytes).
		if err := tx.Create(st).Error; err != nil {
			return err
		}
	}
	cols["updated_at"] = st.UpdatedAt
	return tx.Model(&Settings{}).Where("id = ?", st.ID).Updates(cols).Error
}

// UpdateTheme applies p to the theme of id (DefaultSettingsID or a client's id). The event
// theme.update lists each changed field with its old and new value, the fields clients may
// override as old and new lists of names; a patch that changes nothing writes nothing. On a
// client, setting a field the default does not let clients override to another value than its
// current one is a *LockedError; emptying it is not (theming-follow-default design.md Decision 3).
func (s *Service) UpdateTheme(ctx context.Context, actor Actor, id uuid.UUID, p ThemePatch) (Settings, error) {
	p, err := p.normalize()
	if err != nil {
		return Settings{}, err
	}
	var locked *string
	if p.Overridable != nil {
		if id != DefaultSettingsID {
			return Settings{}, invalid("overridable", "default_only", "only the default has overridable fields")
		}
		l, err := ThemeLocked(*p.Overridable)
		if err != nil {
			return Settings{}, err
		}
		locked = &l
	}
	if sc, ok := s.configuredScope(id); ok {
		if err := sc.themeConfigured(&p, &locked); err != nil {
			return Settings{}, err
		}
	}
	var st Settings
	err = s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		sc, err := lockScope(tx, id, "theme")
		if err != nil {
			return err
		}
		var found bool
		if st, found, err = takeSettings(tx, id); err != nil {
			return err
		}
		var def Theme
		if id != DefaultSettingsID {
			if def, err = s.defaultLocks(tx); err != nil {
				return err
			}
		}
		changes, cols := map[string][2]any{}, map[string]any{}
		for _, f := range []struct {
			name string
			dst  *string
			v    *string
		}{
			{"wordmark", &st.Theme.Wordmark, p.Wordmark},
			{"heading", &st.Theme.Heading, p.Heading},
			{"message", &st.Theme.Message, p.Message},
			{"accent", &st.Theme.Accent, p.Accent},
			{"font", &st.Theme.Font, p.Font},
			{"corners", &st.Theme.Corners, p.Corners},
			{"shadow", &st.Theme.Shadow, p.Shadow},
			{"topbar", &st.Theme.Topbar, p.Topbar},
			{"logo_plate", &st.Theme.LogoPlate, p.LogoPlate},
			{"background_preset", &st.Theme.BackgroundPreset, p.BackgroundPreset},
		} {
			if f.v != nil && *f.v != *f.dst {
				if *f.v != "" && def.IsLocked(LockName(f.name)) {
					return &LockedError{Field: f.name}
				}
				changes[f.name] = [2]any{*f.dst, *f.v}
				cols[f.name] = *f.v
				*f.dst = *f.v
			}
		}
		// A preset replaces the background image (theme-looks design.md Decision 2).
		if st.Theme.BackgroundPreset != "" && st.Theme.BackgroundDigest != "" {
			prev, err := readThemeImage(tx, id, "background")
			if err != nil {
				return err
			}
			changes["background"] = [2]any{imageRef(prev), nil}
			cols["background"], cols["background_type"], cols["background_digest"] = nil, "", ""
			st.Theme.BackgroundType, st.Theme.BackgroundDigest = "", ""
		}
		if locked != nil && *locked != st.Theme.Locked {
			changes["overridable"] = [2]any{st.Theme.OverridableTheme(), Theme{Locked: *locked}.OverridableTheme()}
			cols["theme_locked"] = *locked
			st.Theme.Locked = *locked
		}
		if len(changes) == 0 {
			return nil
		}
		if err := s.saveSettings(tx, &st, found, cols); err != nil {
			return err
		}
		sc.detail["changes"] = changes
		return s.record(tx, actor, "theme.update", sc.target, sc.kind, nil, sc.detail)
	})
	if err != nil {
		return Settings{}, err
	}
	return st, nil
}

// defaultLocks reads the default's theme inside a client's write, without a lock (the check is a
// courtesy, merge is the enforcement),
// with a configured theme_overridable laid over: the locks merge applies. Only Locked matters.
func (s *Service) defaultLocks(tx *gorm.DB) (Theme, error) {
	var rows []Settings
	if err := tx.Select(settingsCols).Where("id = ?", DefaultSettingsID).Find(&rows).Error; err != nil {
		return Theme{}, err
	}
	var t Theme
	if len(rows) == 1 {
		t = rows[0].Theme
	}
	if conf, ok := s.configuredScope(DefaultSettingsID); ok && conf.has("theme_overridable") {
		t.Locked = conf.Settings.Theme.Locked
	}
	return t, nil
}

// ThemeFieldLocked reports whether the theme field which may not be set on id's theme: never on
// the default's; on a client's, when the default (configured values laid over) does not let
// clients override it. The admin API asks it before reading an image body; SetThemeImage checks
// again in its transaction.
func (s *Service) ThemeFieldLocked(ctx context.Context, id uuid.UUID, which string) (bool, error) {
	if id == DefaultSettingsID {
		return false, nil
	}
	def, _, _, err := s.readSettings(ctx, DefaultSettingsID, "")
	if err != nil {
		return false, err
	}
	return def.Theme.IsLocked(which), nil
}

// imageRef is how the audit trail describes a stored image: never its bytes or digest.
func imageRef(img ThemeImage) map[string]any {
	return map[string]any{"content_type": img.ContentType, "bytes": len(img.Data), "width": img.Width, "height": img.Height}
}

// SetThemeImage sets the logo or background ("logo", "background") of id's theme to img, which
// NormalizeLogo or NormalizeBackground produced; nil removes it. Setting the same image or
// removing none writes nothing. On a client, setting an image the default does not let clients
// override is a *LockedError; removing it is not.
func (s *Service) SetThemeImage(ctx context.Context, actor Actor, id uuid.UUID, which string, img *ThemeImage) (Settings, error) {
	if which != "logo" && which != "background" {
		return Settings{}, invalid("image", "image_kind", "must be logo or background")
	}
	if sc, ok := s.configuredScope(id); ok && (sc.image(which) != nil || (which == "background" && sc.has("background_preset"))) {
		return Settings{}, &ConfiguredError{Field: which}
	}
	var st Settings
	err := s.write(ctx, actor, ErrNotFound, func(tx *gorm.DB) error {
		sc, err := lockScope(tx, id, "theme")
		if err != nil {
			return err
		}
		if img != nil && id != DefaultSettingsID {
			if def, err := s.defaultLocks(tx); err != nil {
				return err
			} else if def.IsLocked(which) {
				return &LockedError{Field: which}
			}
		}
		var found bool
		if st, found, err = takeSettings(tx, id); err != nil {
			return err
		}
		typ, digest := &st.Theme.LogoType, &st.Theme.LogoDigest
		if which == "background" {
			typ, digest = &st.Theme.BackgroundType, &st.Theme.BackgroundDigest
		}
		if (img == nil && *digest == "") || (img != nil && img.Digest == *digest) {
			return nil
		}
		var old any // nil: none
		if *digest != "" {
			prev, err := readThemeImage(tx, id, which)
			if err != nil {
				return err
			}
			old = imageRef(prev)
		}
		var nw any
		cols := map[string]any{which: nil, which + "_type": "", which + "_digest": ""}
		*typ, *digest = "", ""
		if img != nil {
			nw = imageRef(*img)
			cols[which], cols[which+"_type"], cols[which+"_digest"] = img.Data, img.ContentType, img.Digest
			*typ, *digest = img.ContentType, img.Digest
		}
		changes := map[string]any{which: [2]any{old, nw}}
		// An image replaces the preset (theme-looks design.md Decision 2).
		if img != nil && which == "background" && st.Theme.BackgroundPreset != "" {
			changes["background_preset"] = [2]any{st.Theme.BackgroundPreset, ""}
			cols["background_preset"] = ""
			st.Theme.BackgroundPreset = ""
		}
		if err := s.saveSettings(tx, &st, found, cols); err != nil {
			return err
		}
		sc.detail["changes"] = changes
		return s.record(tx, actor, "theme.update", sc.target, sc.kind, nil, sc.detail)
	})
	if err != nil {
		return Settings{}, err
	}
	return st, nil
}

// LockedError refuses setting a theme field the default does not let clients override.
type LockedError struct{ Field string }

func (e *LockedError) Error() string { return e.Field + ": locked by the default" }
