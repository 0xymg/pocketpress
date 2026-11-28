ALTER TABLE users ADD COLUMN IF NOT EXISTS slug VARCHAR(255);
ALTER TABLE users ADD COLUMN IF NOT EXISTS bio TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS website TEXT;
ALTER TABLE users ADD COLUMN IF NOT EXISTS location TEXT;
ALTER TABLE settings ADD COLUMN IF NOT EXISTS available_locales TEXT NOT NULL DEFAULT '[]';
ALTER TABLE settings ADD COLUMN IF NOT EXISTS require_review_before_publish INTEGER NOT NULL DEFAULT 0 CHECK (require_review_before_publish IN (0,1));
ALTER TABLE posts ADD COLUMN IF NOT EXISTS locale VARCHAR(255) NOT NULL DEFAULT 'en';
ALTER TABLE posts ADD COLUMN IF NOT EXISTS translation_group VARCHAR(36);
ALTER TABLE posts ADD COLUMN IF NOT EXISTS metadata TEXT NOT NULL DEFAULT '{}';
ALTER TABLE posts ADD COLUMN IF NOT EXISTS review_status VARCHAR(32) NOT NULL DEFAULT 'none' CHECK (review_status IN ('none','pending','approved','changes_requested'));
ALTER TABLE posts ADD COLUMN IF NOT EXISTS review_note TEXT;
ALTER TABLE posts ADD COLUMN IF NOT EXISTS reviewed_by VARCHAR(36);
ALTER TABLE posts ADD COLUMN IF NOT EXISTS reviewed_at VARCHAR(40);
ALTER TABLE posts ADD COLUMN IF NOT EXISTS submitted_for_review_at VARCHAR(40);
UPDATE users SET slug = id WHERE slug IS NULL OR slug = '';
UPDATE settings SET available_locales = json_build_array(locale)::text WHERE available_locales = '[]';
CREATE UNIQUE INDEX idx_users_slug ON users(slug);
CREATE INDEX idx_posts_locale ON posts(locale);
CREATE UNIQUE INDEX idx_posts_translation_group_locale ON posts(translation_group, locale);
CREATE INDEX idx_posts_review_status ON posts(review_status);
CREATE TABLE IF NOT EXISTS post_templates (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    description      TEXT,
    title            TEXT NOT NULL DEFAULT '',
    excerpt          TEXT,
    content_json     TEXT NOT NULL DEFAULT '{}',
    content_html     TEXT NOT NULL DEFAULT '',
    content_text     TEXT NOT NULL DEFAULT '',
    cover_image      TEXT,
    featured         INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    seo_title        TEXT,
    seo_description  TEXT,
    canonical_url    TEXT,
    og_image         TEXT,
    locale           TEXT NOT NULL DEFAULT 'en',
    created_by       TEXT NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);

CREATE INDEX idx_post_templates_name ON post_templates (name);
CREATE INDEX idx_post_templates_updated_at ON post_templates (updated_at);

CREATE TABLE IF NOT EXISTS post_template_categories (
    template_id  TEXT NOT NULL REFERENCES post_templates (id) ON DELETE CASCADE,
    category_id  TEXT NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, category_id)
);

CREATE INDEX idx_post_template_categories_category_id
    ON post_template_categories (category_id);

CREATE TABLE IF NOT EXISTS post_template_tags (
    template_id  TEXT NOT NULL REFERENCES post_templates (id) ON DELETE CASCADE,
    tag_id       TEXT NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, tag_id)
);

CREATE INDEX idx_post_template_tags_tag_id ON post_template_tags (tag_id);
