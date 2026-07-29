ALTER TABLE "user"
    ADD COLUMN phone TEXT,
    ADD COLUMN password_hash TEXT,
    ADD COLUMN password_updated_at TIMESTAMPTZ,
    ADD COLUMN auth_source TEXT NOT NULL DEFAULT 'legacy_email';
