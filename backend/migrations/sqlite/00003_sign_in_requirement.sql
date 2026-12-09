-- sign-in-requirement: the sign-in setting split into five fields, the admin app's four, and each
-- client's requirement (design.md Decisions 1-3, 5). Fills the new columns from second_factors and
-- passkey_sign_in, which 00004 drops; an unexpected stored text becomes NULL (the strict built-in).

-- +goose Up
ALTER TABLE settings ADD COLUMN passkey_first_factor INTEGER;
ALTER TABLE settings ADD COLUMN second_factor_required INTEGER;
ALTER TABLE settings ADD COLUMN second_factor_methods TEXT;
ALTER TABLE settings ADD COLUMN second_factor_user_verification INTEGER;
ALTER TABLE settings ADD COLUMN mail_fallback INTEGER;
ALTER TABLE settings ADD COLUMN admin_second_factor_methods TEXT;
ALTER TABLE settings ADD COLUMN admin_require_user_verification INTEGER;
ALTER TABLE settings ADD COLUMN admin_refuse_passkey_alone INTEGER;
ALTER TABLE settings ADD COLUMN admin_refuse_mail_fallback INTEGER;

UPDATE settings SET
  passkey_first_factor = passkey_sign_in,
  second_factor_required = CASE second_factors
    WHEN '' THEN 0
    WHEN 'totp' THEN 1 WHEN 'passkey' THEN 1 WHEN 'totp,passkey' THEN 1
    WHEN 'mail' THEN 1 WHEN 'totp,mail' THEN 1 WHEN 'passkey,mail' THEN 1 WHEN 'totp,passkey,mail' THEN 1
    ELSE NULL END,
  second_factor_methods = CASE second_factors
    WHEN '' THEN 'totp,passkey'
    WHEN 'totp' THEN 'totp' WHEN 'passkey' THEN 'passkey' WHEN 'totp,passkey' THEN 'totp,passkey'
    WHEN 'mail' THEN '' WHEN 'totp,mail' THEN 'totp' WHEN 'passkey,mail' THEN 'passkey' WHEN 'totp,passkey,mail' THEN 'totp,passkey'
    ELSE NULL END,
  mail_fallback = CASE second_factors
    WHEN '' THEN 0
    WHEN 'totp' THEN 0 WHEN 'passkey' THEN 0 WHEN 'totp,passkey' THEN 0
    WHEN 'mail' THEN 1 WHEN 'totp,mail' THEN 1 WHEN 'passkey,mail' THEN 1 WHEN 'totp,passkey,mail' THEN 1
    ELSE NULL END;

ALTER TABLE clients ADD COLUMN require_second_factor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE clients ADD COLUMN second_factor_methods TEXT NOT NULL DEFAULT '';
ALTER TABLE clients ADD COLUMN require_user_verification INTEGER NOT NULL DEFAULT 0;
ALTER TABLE clients ADD COLUMN refuse_passkey_alone INTEGER NOT NULL DEFAULT 0;
ALTER TABLE clients ADD COLUMN refuse_mail_fallback INTEGER NOT NULL DEFAULT 0;
