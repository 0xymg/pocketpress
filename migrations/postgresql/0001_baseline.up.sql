-- Initial PostgreSQL schema. Future migrations apply after this baseline.
CREATE FUNCTION json_valid(raw text) RETURNS boolean
LANGUAGE sql IMMUTABLE STRICT AS $$ SELECT raw IS JSON $$;

CREATE FUNCTION json_extract(raw text, path text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT jsonb_path_query_first(raw::jsonb, path::jsonpath) #>> '{}'
$$;

CREATE FUNCTION pocketpress_search_text(raw text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT regexp_replace(normalize(raw, NFD), U&'[\0300-\036F]', '', 'g')
$$;

CREATE TABLE users (
    id             TEXT PRIMARY KEY,
    email          TEXT NOT NULL UNIQUE,
    password_hash  TEXT NOT NULL,
    name           TEXT NOT NULL,
    role           TEXT NOT NULL CHECK (role IN ('owner', 'editor')),
    avatar         TEXT,
    active         INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    last_login_at  TEXT,
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);

CREATE TABLE sessions (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL UNIQUE,
    created_at  TEXT NOT NULL,
    expires_at  TEXT NOT NULL
);

CREATE INDEX idx_sessions_user_id    ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

CREATE TABLE settings (
    id                    INTEGER PRIMARY KEY CHECK (id = 1),
    site_name             TEXT NOT NULL,
    site_url              TEXT NOT NULL,
    admin_title           TEXT NOT NULL DEFAULT 'PocketPress',
    locale                TEXT NOT NULL DEFAULT 'en',
    timezone              TEXT NOT NULL,
    default_author        TEXT REFERENCES users (id) ON DELETE SET NULL,
    cors_origins          TEXT NOT NULL DEFAULT '[]',
    public_api_enabled    INTEGER NOT NULL DEFAULT 1 CHECK (public_api_enabled IN (0, 1)),
    preview_url_template  TEXT,
    webhook_user_agent    TEXT NOT NULL DEFAULT 'PocketPress'
);

CREATE TABLE categories (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    slug         TEXT NOT NULL UNIQUE,
    description  TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE tags (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE posts (
    id               TEXT PRIMARY KEY,
    title            TEXT NOT NULL,
    slug             TEXT NOT NULL UNIQUE,
    excerpt          TEXT,
    content_json     TEXT NOT NULL DEFAULT '{}',
    content_html     TEXT NOT NULL DEFAULT '',
    content_text     TEXT NOT NULL DEFAULT '',
    cover_image      TEXT,
    status           TEXT NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft', 'scheduled', 'published', 'archived')),
    author           TEXT NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    featured         INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    seo_title        TEXT,
    seo_description  TEXT,
    canonical_url    TEXT,
    og_image         TEXT,
    scheduled_for    TEXT,
    published_at     TEXT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX idx_posts_status_published_at ON posts (status, published_at);
CREATE INDEX idx_posts_author              ON posts (author);

CREATE TABLE post_categories (
    post_id      TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    category_id  TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    PRIMARY KEY (post_id, category_id)
);

CREATE INDEX idx_post_categories_category_id ON post_categories (category_id);

CREATE TABLE post_tags (
    post_id  TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    tag_id   TEXT NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (post_id, tag_id)
);

CREATE INDEX idx_post_tags_tag_id ON post_tags (tag_id);

CREATE TABLE post_revisions (
    id            TEXT PRIMARY KEY,
    post_id       TEXT NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    title         TEXT NOT NULL,
    excerpt       TEXT,
    content_json  TEXT NOT NULL DEFAULT '{}',
    content_html  TEXT NOT NULL DEFAULT '',
    editor_id     TEXT NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at    TEXT NOT NULL
);

CREATE INDEX idx_post_revisions_post_id ON post_revisions (post_id);

CREATE TABLE api_keys (
    id            TEXT PRIMARY KEY,
    name          TEXT NOT NULL,
    prefix        TEXT NOT NULL,
    token_hash    TEXT NOT NULL UNIQUE,
    scopes        TEXT NOT NULL DEFAULT '[]',
    expires_at    TEXT,
    last_used_at  TEXT,
    revoked_at    TEXT,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);

CREATE TABLE webhooks (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL,
    url               TEXT NOT NULL,
    secret_encrypted  TEXT NOT NULL,
    events            TEXT NOT NULL DEFAULT '[]',
    active            INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
);

CREATE TABLE webhook_deliveries (
    id               TEXT PRIMARY KEY,
    webhook_id       TEXT NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event            TEXT NOT NULL,
    event_id         TEXT NOT NULL UNIQUE,
    payload          TEXT NOT NULL DEFAULT '{}',
    attempt          INTEGER NOT NULL DEFAULT 1,
    status           TEXT NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'success', 'failed')),
    response_code    INTEGER,
    response_body    TEXT,
    next_attempt_at  TEXT,
    delivered_at     TEXT,
    created_at       TEXT NOT NULL
);

CREATE INDEX idx_webhook_deliveries_webhook_status ON webhook_deliveries (webhook_id, status);

CREATE TABLE media (
    id             TEXT PRIMARY KEY,
    file_key       TEXT NOT NULL UNIQUE,
    original_name  TEXT NOT NULL,
    mime           TEXT NOT NULL,
    size           INTEGER NOT NULL,
    width          INTEGER,
    height         INTEGER,
    alt            TEXT NOT NULL DEFAULT '',
    storage        TEXT NOT NULL DEFAULT 'local',
    uploaded_by    TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at     TEXT NOT NULL
);

CREATE INDEX idx_media_created_at ON media (created_at);

ALTER TABLE settings ADD COLUMN post_url_template TEXT;

ALTER TABLE webhooks ADD COLUMN filters TEXT NOT NULL DEFAULT '{"category_ids":[],"tag_ids":[]}';

ALTER TABLE settings ADD COLUMN admin_logo TEXT REFERENCES media(id) ON DELETE SET NULL;

ALTER TABLE posts ADD COLUMN kind TEXT NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'page'));
CREATE INDEX idx_posts_kind_updated ON posts (kind, updated_at, id);

ALTER TABLE settings ADD COLUMN page_url_template TEXT;

CREATE TABLE custom_field_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('post', 'page', 'both')),
    fields TEXT NOT NULL CHECK (json_valid(fields))
);
CREATE INDEX idx_custom_field_groups_kind ON custom_field_groups (kind, name, id);
ALTER TABLE posts ADD COLUMN custom_fields TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(custom_fields));
ALTER TABLE post_revisions ADD COLUMN custom_fields TEXT CHECK (custom_fields IS NULL OR json_valid(custom_fields));

ALTER TABLE api_keys ADD COLUMN issued_by TEXT REFERENCES users(id) ON DELETE CASCADE;
CREATE TABLE agent_content_activity (
    id TEXT PRIMARY KEY,
    content_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    agent_id TEXT NOT NULL,
    agent_name TEXT NOT NULL,
    action TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_agent_activity_content ON agent_content_activity (content_id, created_at DESC);

CREATE TABLE working_drafts (
    post_id TEXT PRIMARY KEY REFERENCES posts(id) ON DELETE CASCADE,
    id TEXT UNIQUE NOT NULL,
    snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
    base_hash BYTEA NOT NULL,
    editor_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    updated_at TEXT NOT NULL,
    scheduled_for TEXT
);
CREATE INDEX idx_working_drafts_schedule ON working_drafts(scheduled_for) WHERE scheduled_for IS NOT NULL;

CREATE TABLE editorial_reviews (
    content_id TEXT PRIMARY KEY REFERENCES posts(id) ON DELETE CASCADE,
    id TEXT NOT NULL UNIQUE,
    working_draft_id TEXT REFERENCES working_drafts(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'changes_requested')),
    submitted_by TEXT NOT NULL,
    submitted_by_agent INTEGER NOT NULL CHECK (submitted_by_agent IN (0,1)),
    submitted_at TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT ''
);

CREATE INDEX idx_editorial_review_queue ON editorial_reviews(status, submitted_at);

CREATE TABLE slug_redirects (
    kind TEXT NOT NULL CHECK (kind IN ('post', 'page')),
    slug TEXT NOT NULL,
    post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    PRIMARY KEY (kind, slug)
);
CREATE INDEX idx_slug_redirects_post_id ON slug_redirects(post_id);

CREATE TABLE user_invitations (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('owner','editor')),
    invited_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

CREATE TABLE media_folders (
    id TEXT PRIMARY KEY,
    parent_id TEXT REFERENCES media_folders(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE UNIQUE INDEX idx_media_folder_sibling_names ON media_folders(COALESCE(parent_id, ''), name_key);
CREATE INDEX idx_media_folders_parent ON media_folders(parent_id);

ALTER TABLE media ADD COLUMN folder_id TEXT REFERENCES media_folders(id) ON DELETE RESTRICT;
CREATE INDEX idx_media_folder_items ON media(folder_id, created_at DESC, id DESC);

CREATE TABLE forms (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    slug_locked INTEGER NOT NULL DEFAULT 0 CHECK (slug_locked IN (0,1)),
    draft_schema TEXT NOT NULL CHECK (json_valid(draft_schema)),
    published_schema TEXT CHECK (published_schema IS NULL OR json_valid(published_schema)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    published_at TEXT,
    CHECK ((published_schema IS NULL) = (published_at IS NULL))
);
CREATE TABLE form_submissions (
    id TEXT PRIMARY KEY,
    form_id TEXT NOT NULL REFERENCES forms(id) ON DELETE RESTRICT,
    schema_snapshot TEXT NOT NULL CHECK (json_valid(schema_snapshot)),
    field_values TEXT NOT NULL CHECK (json_valid(field_values)),
    created_at TEXT NOT NULL
);
CREATE INDEX idx_form_submissions_form_created ON form_submissions(form_id, created_at DESC, id DESC);

CREATE TABLE form_captcha_redemptions (
    token_hash TEXT PRIMARY KEY,
    expires_at BIGINT NOT NULL
);
CREATE INDEX idx_form_captcha_expiry ON form_captcha_redemptions(expires_at);

ALTER TABLE posts ADD COLUMN seo_noindex INTEGER NOT NULL DEFAULT 0 CHECK (seo_noindex IN (0, 1));

ALTER TABLE settings ADD COLUMN setup_storage_driver TEXT
    CHECK (setup_storage_driver IN ('local', 's3'));
CREATE UNIQUE INDEX idx_users_email_lower ON users(lower(email));
CREATE UNIQUE INDEX idx_invitations_email_lower ON user_invitations(lower(email));
CREATE INDEX idx_posts_full_text ON posts USING GIN (
    to_tsvector('simple', pocketpress_search_text(title || ' ' || COALESCE(excerpt, '') || ' ' || content_text))
);

CREATE FUNCTION pocketpress_post_events() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    utc_now text := to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"');
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF OLD.status = 'published' AND NEW.status <> 'published' THEN
            UPDATE working_drafts SET scheduled_for = NULL WHERE post_id = NEW.id AND scheduled_for IS NOT NULL;
        END IF;
        IF OLD.status = 'draft' AND NEW.status = 'draft' THEN
            UPDATE editorial_reviews SET status='changes_requested',
                note='The draft changed after submission. Submit it again when it is ready.'
            WHERE content_id = NEW.id AND working_draft_id IS NULL AND status = 'pending';
        ELSIF OLD.status <> NEW.status THEN
            DELETE FROM editorial_reviews WHERE content_id = NEW.id;
        END IF;
        IF OLD.status = 'published' AND OLD.published_at <= utc_now
           AND (OLD.slug <> NEW.slug OR OLD.kind <> NEW.kind OR NEW.status <> 'published'
                OR NEW.published_at IS NULL OR NEW.published_at > utc_now) THEN
            INSERT INTO slug_redirects(kind, slug, post_id) VALUES (OLD.kind, OLD.slug, OLD.id)
            ON CONFLICT(kind, slug) DO UPDATE SET post_id = excluded.post_id;
        END IF;
    END IF;
    IF NEW.status = 'published' AND NEW.published_at <= utc_now THEN
        DELETE FROM slug_redirects WHERE kind = NEW.kind AND slug = NEW.slug;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER pocketpress_post_events AFTER INSERT OR UPDATE ON posts
FOR EACH ROW EXECUTE FUNCTION pocketpress_post_events();

CREATE FUNCTION pocketpress_working_review() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.scheduled_for IS NOT NULL THEN
        DELETE FROM editorial_reviews WHERE working_draft_id = NEW.id;
    ELSE
        UPDATE editorial_reviews SET status = 'changes_requested',
            note = 'The draft changed after submission. Submit it again when it is ready.'
        WHERE working_draft_id = NEW.id AND status = 'pending';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER pocketpress_working_review AFTER UPDATE ON working_drafts
FOR EACH ROW EXECUTE FUNCTION pocketpress_working_review();

CREATE FUNCTION pocketpress_user_events() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        DELETE FROM user_invitations WHERE lower(email) = lower(NEW.email);
    ELSE
        IF NEW.email <> OLD.email THEN
            DELETE FROM user_invitations WHERE lower(email) = lower(NEW.email);
        END IF;
        IF NEW.active = 0 OR NEW.role <> 'owner' THEN
            DELETE FROM user_invitations WHERE invited_by = NEW.id;
        END IF;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER pocketpress_user_events AFTER INSERT OR UPDATE ON users
FOR EACH ROW EXECUTE FUNCTION pocketpress_user_events();
