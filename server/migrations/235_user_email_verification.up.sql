ALTER TABLE "user"
    ADD COLUMN email_verified_at TIMESTAMPTZ;

-- Accounts that predate this migration already authenticated through an email
-- code or an identity provider, so preserve their access.
UPDATE "user"
SET email_verified_at = now()
WHERE email_verified_at IS NULL;
