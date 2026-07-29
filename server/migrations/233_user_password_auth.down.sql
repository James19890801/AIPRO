ALTER TABLE "user"
    DROP COLUMN IF EXISTS auth_source,
    DROP COLUMN IF EXISTS password_updated_at,
    DROP COLUMN IF EXISTS password_hash,
    DROP COLUMN IF EXISTS phone;
