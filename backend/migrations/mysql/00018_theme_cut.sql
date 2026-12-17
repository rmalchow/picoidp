-- theme-cut: the theme keeps wordmark, accent, topbar, logo and background (topbar is restored by
-- topbar-style-restore). heading, message, font, corners, shadow and logo_plate go (login-theme-cut
-- design.md Decision 3). Order: lock names first, then the columns, then rows left with nothing in them.

-- +goose Up
UPDATE settings SET theme_locked = TRIM(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(REPLACE(
  CONCAT(' ', theme_locked, ' '), ' heading ', ' '), ' message ', ' '), ' font ', ' '), ' corners ', ' '),
  ' shadow ', ' '), ' logo_plate ', ' '));
ALTER TABLE settings DROP COLUMN IF EXISTS heading;
ALTER TABLE settings DROP COLUMN IF EXISTS message;
ALTER TABLE settings DROP COLUMN IF EXISTS font;
ALTER TABLE settings DROP COLUMN IF EXISTS corners;
ALTER TABLE settings DROP COLUMN IF EXISTS shadow;
ALTER TABLE settings DROP COLUMN IF EXISTS logo_plate;
DELETE FROM settings WHERE wordmark = '' AND accent = '' AND background_preset = '' AND logo_type = ''
  AND logo_digest = '' AND background_type = '' AND background_digest = '' AND topbar = '' AND theme_locked = ''
  AND passkey_first_factor IS NULL AND second_factor_required IS NULL AND second_factor_methods IS NULL
  AND second_factor_user_verification IS NULL AND mail_fallback IS NULL AND admin_second_factor_methods IS NULL
  AND admin_require_user_verification IS NULL AND admin_refuse_passkey_alone IS NULL
  AND admin_refuse_mail_fallback IS NULL AND allow_signup IS NULL AND require_approval IS NULL
  AND signup_folder_id IS NULL;
