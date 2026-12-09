-- sign-in-requirement: the sign-in setting split into five fields, the admin app's four, and each
-- client's requirement (design.md Decisions 1-3, 5). Fills the new columns from second_factors and
-- passkey_sign_in, which 00004 drops; an unexpected stored text becomes NULL (the strict built-in).
-- MariaDB commits each DDL statement: IF NOT EXISTS and UPDATEs reading only the old columns keep a
-- rerun after a failure half way harmless (../README.md).

-- +goose Up
ALTER TABLE settings ADD COLUMN IF NOT EXISTS passkey_first_factor BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS second_factor_required BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS second_factor_methods VARCHAR(32);
ALTER TABLE settings ADD COLUMN IF NOT EXISTS second_factor_user_verification BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS mail_fallback BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS admin_second_factor_methods VARCHAR(32);
ALTER TABLE settings ADD COLUMN IF NOT EXISTS admin_require_user_verification BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS admin_refuse_passkey_alone BOOLEAN;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS admin_refuse_mail_fallback BOOLEAN;

UPDATE settings SET
  passkey_first_factor = passkey_sign_in,
  second_factor_required = CASE second_factors
    WHEN '' THEN FALSE
    WHEN 'totp' THEN TRUE WHEN 'passkey' THEN TRUE WHEN 'totp,passkey' THEN TRUE
    WHEN 'mail' THEN TRUE WHEN 'totp,mail' THEN TRUE WHEN 'passkey,mail' THEN TRUE WHEN 'totp,passkey,mail' THEN TRUE
    ELSE NULL END,
  second_factor_methods = CASE second_factors
    WHEN '' THEN 'totp,passkey'
    WHEN 'totp' THEN 'totp' WHEN 'passkey' THEN 'passkey' WHEN 'totp,passkey' THEN 'totp,passkey'
    WHEN 'mail' THEN '' WHEN 'totp,mail' THEN 'totp' WHEN 'passkey,mail' THEN 'passkey' WHEN 'totp,passkey,mail' THEN 'totp,passkey'
    ELSE NULL END,
  mail_fallback = CASE second_factors
    WHEN '' THEN FALSE
    WHEN 'totp' THEN FALSE WHEN 'passkey' THEN FALSE WHEN 'totp,passkey' THEN FALSE
    WHEN 'mail' THEN TRUE WHEN 'totp,mail' THEN TRUE WHEN 'passkey,mail' THEN TRUE WHEN 'totp,passkey,mail' THEN TRUE
    ELSE NULL END;

ALTER TABLE clients ADD COLUMN IF NOT EXISTS require_second_factor BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE clients ADD COLUMN IF NOT EXISTS second_factor_methods VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE clients ADD COLUMN IF NOT EXISTS require_user_verification BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE clients ADD COLUMN IF NOT EXISTS refuse_passkey_alone BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE clients ADD COLUMN IF NOT EXISTS refuse_mail_fallback BOOLEAN NOT NULL DEFAULT FALSE;
