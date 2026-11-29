ALTER TABLE users ADD COLUMN slug VARCHAR(255);
ALTER TABLE users ADD COLUMN bio LONGTEXT;
ALTER TABLE users ADD COLUMN website LONGTEXT;
ALTER TABLE users ADD COLUMN location LONGTEXT;
ALTER TABLE settings ADD COLUMN available_locales LONGTEXT NOT NULL DEFAULT ('[]');
ALTER TABLE settings ADD COLUMN require_review_before_publish INTEGER NOT NULL DEFAULT 0 CHECK (require_review_before_publish IN (0,1));
ALTER TABLE posts ADD COLUMN locale VARCHAR(255) NOT NULL DEFAULT 'en';
ALTER TABLE posts ADD COLUMN translation_group VARCHAR(36);
ALTER TABLE posts ADD COLUMN metadata LONGTEXT NOT NULL DEFAULT ('{}');
ALTER TABLE posts ADD COLUMN review_status VARCHAR(32) NOT NULL DEFAULT 'none' CHECK (review_status IN ('none','pending','approved','changes_requested'));
ALTER TABLE posts ADD COLUMN review_note LONGTEXT;
ALTER TABLE posts ADD COLUMN reviewed_by VARCHAR(36);
ALTER TABLE posts ADD COLUMN reviewed_at VARCHAR(40);
ALTER TABLE posts ADD COLUMN submitted_for_review_at VARCHAR(40);
UPDATE users SET slug = id WHERE slug IS NULL OR slug = '';
UPDATE settings SET available_locales = JSON_ARRAY(locale) WHERE available_locales = '[]';
CREATE UNIQUE INDEX idx_users_slug ON users(slug);
CREATE INDEX idx_posts_locale ON posts(locale);
CREATE UNIQUE INDEX idx_posts_translation_group_locale ON posts(translation_group, locale);
CREATE INDEX idx_posts_review_status ON posts(review_status);
CREATE TABLE IF NOT EXISTS post_templates (
    id               VARCHAR(36) PRIMARY KEY,
    name             VARCHAR(255) NOT NULL,
    description      TEXT,
    title            LONGTEXT NOT NULL DEFAULT (''),
    excerpt          TEXT,
    content_json     LONGTEXT NOT NULL DEFAULT ('{}'),
    content_html     LONGTEXT NOT NULL DEFAULT (''),
    content_text     LONGTEXT NOT NULL DEFAULT (''),
    cover_image      TEXT,
    featured         INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    seo_title        TEXT,
    seo_description  TEXT,
    canonical_url    TEXT,
    og_image         TEXT,
    locale           LONGTEXT NOT NULL DEFAULT ('en'),
    created_by       VARCHAR(36) NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_post_templates_name ON post_templates (name);
CREATE INDEX idx_post_templates_updated_at ON post_templates (updated_at(40));

CREATE TABLE IF NOT EXISTS post_template_categories (
    template_id  VARCHAR(36) NOT NULL REFERENCES post_templates (id) ON DELETE CASCADE,
    category_id  VARCHAR(36) NOT NULL REFERENCES categories (id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, category_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_post_template_categories_category_id
    ON post_template_categories (category_id);

CREATE TABLE IF NOT EXISTS post_template_tags (
    template_id  VARCHAR(36) NOT NULL REFERENCES post_templates (id) ON DELETE CASCADE,
    tag_id       VARCHAR(36) NOT NULL REFERENCES tags (id) ON DELETE CASCADE,
    PRIMARY KEY (template_id, tag_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE INDEX idx_post_template_tags_tag_id ON post_template_tags (tag_id);
