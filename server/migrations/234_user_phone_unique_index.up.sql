CREATE UNIQUE INDEX CONCURRENTLY user_phone_unique
    ON "user" (phone)
    WHERE phone IS NOT NULL;
