-- AirNotes initial schema (PostgreSQL 16)

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Users
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT NOT NULL CHECK (LENGTH(BTRIM(username)) BETWEEN 3 AND 32),
    email         TEXT NOT NULL CHECK (LENGTH(BTRIM(email)) > 0),
    password_hash TEXT NOT NULL CHECK (LENGTH(password_hash) > 0),
    display_name  TEXT NOT NULL CHECK (LENGTH(BTRIM(display_name)) BETWEEN 1 AND 80),
    bio           TEXT NOT NULL DEFAULT '' CHECK (LENGTH(bio) <= 500),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_username_lower ON users (LOWER(username));
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_email_lower ON users (LOWER(email));

-- 2. Friendships
-- Canonical pair uniqueness prevents duplicate or inverted rows (A->B and B->A) from coexisting.
CREATE TABLE IF NOT EXISTS friendships (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    requester_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    addressee_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       TEXT NOT NULL CHECK (status IN ('pending', 'accepted')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (requester_id <> addressee_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_friendships_pair
    ON friendships (LEAST(requester_id, addressee_id), GREATEST(requester_id, addressee_id));

CREATE INDEX IF NOT EXISTS idx_friendships_requester ON friendships (requester_id, status);
CREATE INDEX IF NOT EXISTS idx_friendships_addressee ON friendships (addressee_id, status);

-- 3. Notes
-- Coordinates are set on creation and immutable at the application layer.
CREATE TABLE IF NOT EXISTS notes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title             TEXT NOT NULL CHECK (LENGTH(BTRIM(title)) > 0),
    description       TEXT NOT NULL CHECK (LENGTH(BTRIM(description)) > 0),
    latitude          DOUBLE PRECISION NOT NULL CHECK (latitude >= -90 AND latitude <= 90),
    longitude         DOUBLE PRECISION NOT NULL CHECK (longitude >= -180 AND longitude <= 180),
    visibility        TEXT NOT NULL CHECK (visibility IN ('PUBLIC_GLOBAL', 'PUBLIC_ONSITE', 'FRIENDS_ONLY', 'PRIVATE_TOTAL')),
    is_sneaky         BOOLEAN NOT NULL DEFAULT FALSE,
    audio_storage_key TEXT,
    audio_mime_type   TEXT,
    audio_size_bytes  BIGINT CHECK (audio_size_bytes IS NULL OR audio_size_bytes >= 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notes_author_created ON notes (author_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notes_geo ON notes (latitude, longitude);
CREATE INDEX IF NOT EXISTS idx_notes_visibility_sneaky ON notes (visibility, is_sneaky);

-- 4. Note Images
-- Partial unique index guarantees at most one primary image per note.
CREATE TABLE IF NOT EXISTS note_images (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    note_id     UUID NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    storage_key TEXT NOT NULL CHECK (LENGTH(storage_key) > 0),
    mime_type   TEXT NOT NULL CHECK (LENGTH(mime_type) > 0),
    size_bytes  BIGINT NOT NULL CHECK (size_bytes >= 0),
    origin      TEXT NOT NULL CHECK (origin IN ('in_app', 'gallery')),
    is_primary  BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_note_images_one_primary
    ON note_images (note_id)
    WHERE is_primary = TRUE;

CREATE INDEX IF NOT EXISTS idx_note_images_note_order
    ON note_images (note_id, sort_order ASC, created_at ASC);

-- 5. Note Discoveries & Persistent Content Unlocks
-- discovered_at persists sneaky pin discovery; content_unlocked_at persists location-restricted content unlock.
CREATE TABLE IF NOT EXISTS note_discoveries (
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    note_id             UUID NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    discovered_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    content_unlocked_at TIMESTAMPTZ,
    PRIMARY KEY (user_id, note_id)
);

CREATE INDEX IF NOT EXISTS idx_note_discoveries_note ON note_discoveries (note_id);
