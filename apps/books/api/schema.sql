-- The app creates its schema at startup; sqlc needs it before the migrations.
-- 00001_init.sql creates these tables inside a DO block that sqlc skips, so the
-- base shapes are repeated here; the later migrations alter them as usual.
CREATE SCHEMA IF NOT EXISTS books;

CREATE TABLE books.books (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    authors TEXT[] NOT NULL DEFAULT '{}',
    isbn13 TEXT,
    cover_url TEXT,
    description TEXT,
    page_count INTEGER,
    openlibrary_found BOOLEAN,
    googlebooks_found BOOLEAN,
    unicat_found BOOLEAN,
    last_resync_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE books.user_books (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id TEXT NOT NULL,
    book_id UUID NOT NULL REFERENCES books.books (id) ON DELETE CASCADE,
    status TEXT NOT NULL,
    rating SMALLINT,
    finished_at TIMESTAMPTZ[],
    tags TEXT[] NOT NULL DEFAULT '{}',
    shelf_positions JSONB NOT NULL DEFAULT '{}',
    progress_mode TEXT NOT NULL DEFAULT 'pages',
    current_page INTEGER NOT NULL DEFAULT 0,
    progress_percent SMALLINT NOT NULL DEFAULT 0,
    kobo_sync_enabled_at TIMESTAMPTZ,
    added_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, book_id),
    CONSTRAINT chk_user_books_rating CHECK (
        rating IS NULL OR rating BETWEEN 1 AND 5
    ),
    CONSTRAINT user_books_progress_mode_chk CHECK (
        progress_mode IN ('pages', 'percent')
    ),
    CONSTRAINT user_books_progress_percent_chk CHECK (
        progress_percent BETWEEN 0 AND 100
    )
);

CREATE TABLE books.book_files (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    book_id UUID NOT NULL REFERENCES books.books (id) ON DELETE CASCADE,
    user_id TEXT NOT NULL,
    format TEXT NOT NULL CHECK (format IN ('pdf', 'epub', 'kepub')),
    storage_key TEXT NOT NULL,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    checksum TEXT,
    original_filename TEXT,
    status TEXT NOT NULL DEFAULT 'ready' CHECK (
        status IN ('ready', 'converting', 'failed')
    ),
    source_file_id UUID REFERENCES books.book_files (id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE books.book_reading_state (
    user_id TEXT NOT NULL,
    book_id UUID NOT NULL REFERENCES books.books (id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (source IN ('web', 'kobo', 'manual')),
    percent SMALLINT NOT NULL DEFAULT 0 CHECK (percent BETWEEN 0 AND 100),
    location TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, book_id)
);

CREATE TABLE books.kobo_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    serial TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ
);
