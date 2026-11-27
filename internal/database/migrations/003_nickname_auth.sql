ALTER TABLE users ADD COLUMN nickname TEXT COLLATE "C";

-- Prefer the existing admin and then the oldest account when the same local part is shared.
-- The UUID fallback is longer than any migrated local part, so the two cannot collide.
WITH normalized AS (
    SELECT id, role, created_at,
           left(regexp_replace(
               regexp_replace(split_part(email, '@', 1) COLLATE "C", '[^a-zа-яё0-9._-]+', '-', 'g'),
               '^[^a-zа-яё0-9]+', ''
           ), 32) AS base
    FROM users
), ranked AS (
    SELECT id, role, base,
           row_number() OVER (PARTITION BY base ORDER BY (role = 'admin') DESC, created_at, id) AS rank
    FROM normalized
)
UPDATE users
SET nickname = CASE
    WHEN rank = 1 AND base <> '' AND (base <> 'admin' OR ranked.role = 'admin') THEN base
    ELSE 'user-' || replace(ranked.id::text, '-', '')
END
FROM ranked
WHERE users.id = ranked.id;

ALTER TABLE users
    ALTER COLUMN nickname SET NOT NULL,
    ADD CONSTRAINT users_nickname_key UNIQUE (nickname),
    ADD CONSTRAINT users_nickname_format CHECK (nickname ~ '^[a-zа-яё0-9][a-zа-яё0-9._-]{0,39}$');

DROP TABLE email_verification_tokens;
ALTER TABLE users DROP COLUMN email, DROP COLUMN email_verified_at;
