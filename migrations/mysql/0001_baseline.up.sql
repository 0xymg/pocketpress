-- Initial MySQL schema. Future migrations apply after this baseline.

CREATE TABLE IF NOT EXISTS users (
    id VARCHAR(36) PRIMARY KEY,
    email VARCHAR(320) COLLATE utf8mb4_0900_as_ci NOT NULL UNIQUE,
    password_hash LONGTEXT NOT NULL,
    name VARCHAR(255) NOT NULL,
    role VARCHAR(32) NOT NULL CHECK (role IN ('owner', 'editor')),
    avatar LONGTEXT,
    active         INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    last_login_at VARCHAR(40),
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS media_folders (
    id VARCHAR(36) PRIMARY KEY,
    parent_id VARCHAR(36),
    name VARCHAR(255) NOT NULL,
    name_key VARCHAR(255) NOT NULL,
    parent_key VARCHAR(36) AS (COALESCE(parent_id, '')) STORED,
    UNIQUE KEY idx_media_folder_sibling_names (parent_key, name_key),
    KEY idx_media_folders_parent (parent_id),
    FOREIGN KEY (parent_id) REFERENCES media_folders(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS media (
    id VARCHAR(36) PRIMARY KEY,
    file_key VARCHAR(255) NOT NULL UNIQUE,
    original_name LONGTEXT NOT NULL,
    mime LONGTEXT NOT NULL,
    size           INTEGER NOT NULL,
    width          INTEGER,
    height         INTEGER,
    alt LONGTEXT NOT NULL DEFAULT (''),
    storage VARCHAR(32) NOT NULL DEFAULT 'local',
    uploaded_by VARCHAR(36),
    created_at VARCHAR(40) NOT NULL,
    folder_id VARCHAR(36),
    KEY idx_media_created_at (created_at),
    KEY idx_media_folder_items (folder_id, created_at DESC, id DESC),
    FOREIGN KEY (uploaded_by) REFERENCES users (id) ON DELETE SET NULL,
    FOREIGN KEY (folder_id) REFERENCES media_folders(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS settings (
    id                    INTEGER PRIMARY KEY CHECK (id = 1),
    site_name LONGTEXT NOT NULL,
    site_url LONGTEXT NOT NULL,
    admin_title LONGTEXT NOT NULL DEFAULT ('PocketPress'),
    locale LONGTEXT NOT NULL DEFAULT ('en'),
    timezone LONGTEXT NOT NULL,
    default_author VARCHAR(36),
    cors_origins LONGTEXT NOT NULL DEFAULT ('[]'),
    public_api_enabled    INTEGER NOT NULL DEFAULT 1 CHECK (public_api_enabled IN (0, 1)),
    preview_url_template LONGTEXT,
    webhook_user_agent LONGTEXT NOT NULL DEFAULT ('PocketPress'),
    post_url_template LONGTEXT,
    admin_logo VARCHAR(36),
    page_url_template LONGTEXT,
    setup_storage_driver VARCHAR(32)
    CHECK (setup_storage_driver IN ('local', 's3')),
    FOREIGN KEY (default_author) REFERENCES users (id) ON DELETE SET NULL,
    FOREIGN KEY (admin_logo) REFERENCES media(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS sessions (
    id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL,
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    created_at VARCHAR(40) NOT NULL,
    expires_at VARCHAR(40) NOT NULL,
    KEY idx_sessions_user_id (user_id),
    KEY idx_sessions_expires_at (expires_at),
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS categories (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL UNIQUE,
    description LONGTEXT,
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS tags (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    slug VARCHAR(255) NOT NULL UNIQUE,
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS posts (
    id VARCHAR(36) PRIMARY KEY,
    title LONGTEXT COLLATE utf8mb4_0900_ai_ci NOT NULL,
    slug VARCHAR(255) NOT NULL UNIQUE,
    excerpt LONGTEXT COLLATE utf8mb4_0900_ai_ci,
    content_json LONGTEXT NOT NULL DEFAULT ('{}'),
    content_html LONGTEXT NOT NULL DEFAULT (''),
    content_text LONGTEXT COLLATE utf8mb4_0900_ai_ci NOT NULL DEFAULT (''),
    cover_image LONGTEXT,
    status VARCHAR(32) NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft', 'scheduled', 'published', 'archived')),
    author VARCHAR(36) NOT NULL,
    featured         INTEGER NOT NULL DEFAULT 0 CHECK (featured IN (0, 1)),
    seo_title LONGTEXT,
    seo_description LONGTEXT,
    canonical_url LONGTEXT,
    og_image LONGTEXT,
    scheduled_for LONGTEXT,
    published_at VARCHAR(40),
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL,
    kind VARCHAR(32) NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'page')),
    custom_fields LONGTEXT NOT NULL DEFAULT ('{}') CHECK (json_valid(custom_fields)),
    seo_noindex INTEGER NOT NULL DEFAULT 0 CHECK (seo_noindex IN (0, 1)),
    KEY idx_posts_status_published_at (status, published_at),
    KEY idx_posts_author (author),
    KEY idx_posts_kind_updated (kind, updated_at, id),
    FULLTEXT KEY idx_posts_full_text (title, excerpt, content_text),
    FOREIGN KEY (author) REFERENCES users (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS post_categories (
    post_id VARCHAR(36) NOT NULL,
    category_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (post_id, category_id),
    KEY idx_post_categories_category_id (category_id),
    FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS post_tags (
    post_id VARCHAR(36) NOT NULL,
    tag_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (post_id, tag_id),
    KEY idx_post_tags_tag_id (tag_id),
    FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    FOREIGN KEY (tag_id) REFERENCES tags (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS post_revisions (
    id VARCHAR(36) PRIMARY KEY,
    post_id VARCHAR(36) NOT NULL,
    title LONGTEXT NOT NULL,
    excerpt LONGTEXT,
    content_json LONGTEXT NOT NULL DEFAULT ('{}'),
    content_html LONGTEXT NOT NULL DEFAULT (''),
    editor_id VARCHAR(36) NOT NULL,
    created_at VARCHAR(40) NOT NULL,
    custom_fields LONGTEXT CHECK (custom_fields IS NULL OR json_valid(custom_fields)),
    KEY idx_post_revisions_post_id (post_id),
    FOREIGN KEY (post_id) REFERENCES posts (id) ON DELETE CASCADE,
    FOREIGN KEY (editor_id) REFERENCES users (id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS api_keys (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    prefix LONGTEXT NOT NULL,
    token_hash VARCHAR(255) NOT NULL UNIQUE,
    scopes LONGTEXT NOT NULL DEFAULT ('[]'),
    expires_at VARCHAR(40),
    last_used_at VARCHAR(40),
    revoked_at VARCHAR(40),
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL,
    issued_by VARCHAR(36),
    FOREIGN KEY (issued_by) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS webhooks (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    url LONGTEXT NOT NULL,
    secret_encrypted LONGTEXT NOT NULL,
    events LONGTEXT NOT NULL DEFAULT ('[]'),
    active            INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL,
    filters LONGTEXT NOT NULL DEFAULT ('{"category_ids":[],"tag_ids":[]}')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id VARCHAR(36) PRIMARY KEY,
    webhook_id VARCHAR(36) NOT NULL,
    event LONGTEXT NOT NULL,
    event_id VARCHAR(36) NOT NULL UNIQUE,
    payload LONGTEXT NOT NULL DEFAULT ('{}'),
    attempt          INTEGER NOT NULL DEFAULT 1,
    status VARCHAR(32) NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'success', 'failed')),
    response_code    INTEGER,
    response_body LONGTEXT,
    next_attempt_at VARCHAR(40),
    delivered_at VARCHAR(40),
    created_at VARCHAR(40) NOT NULL,
    KEY idx_webhook_deliveries_webhook_status (webhook_id, status),
    FOREIGN KEY (webhook_id) REFERENCES webhooks (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS custom_field_groups (
    id VARCHAR(36) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    kind VARCHAR(32) NOT NULL CHECK (kind IN ('post', 'page', 'both')),
    fields LONGTEXT NOT NULL CHECK (json_valid(fields)),
    KEY idx_custom_field_groups_kind (kind, name, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS agent_content_activity (
    id VARCHAR(36) PRIMARY KEY,
    content_id VARCHAR(36) NOT NULL,
    agent_id VARCHAR(36) NOT NULL,
    agent_name LONGTEXT NOT NULL,
    action LONGTEXT NOT NULL,
    created_at VARCHAR(40) NOT NULL,
    KEY idx_agent_activity_content (content_id, created_at DESC),
    FOREIGN KEY (content_id) REFERENCES posts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS working_drafts (
    post_id VARCHAR(36) PRIMARY KEY,
    id VARCHAR(36) UNIQUE NOT NULL,
    snapshot LONGTEXT NOT NULL CHECK(json_valid(snapshot)),
    base_hash BINARY(32) NOT NULL,
    editor_id VARCHAR(36) NOT NULL,
    updated_at VARCHAR(40) NOT NULL,
    scheduled_for VARCHAR(40),
    KEY idx_working_drafts_schedule (scheduled_for),
    FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
    FOREIGN KEY (editor_id) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS editorial_reviews (
    content_id VARCHAR(36) PRIMARY KEY,
    id VARCHAR(36) NOT NULL UNIQUE,
    working_draft_id VARCHAR(36),
    title LONGTEXT NOT NULL,
    status VARCHAR(32) NOT NULL CHECK (status IN ('pending', 'changes_requested')),
    submitted_by LONGTEXT NOT NULL,
    submitted_by_agent INTEGER NOT NULL CHECK (submitted_by_agent IN (0,1)),
    submitted_at VARCHAR(40) NOT NULL,
    note LONGTEXT NOT NULL DEFAULT (''),
    KEY idx_editorial_review_queue (status, submitted_at),
    FOREIGN KEY (content_id) REFERENCES posts(id) ON DELETE CASCADE,
    FOREIGN KEY (working_draft_id) REFERENCES working_drafts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS slug_redirects (
    kind VARCHAR(32) NOT NULL CHECK (kind IN ('post', 'page')),
    slug VARCHAR(255) NOT NULL,
    post_id VARCHAR(36) NOT NULL,
    PRIMARY KEY (kind, slug),
    KEY idx_slug_redirects_post_id (post_id),
    FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS user_invitations (
    id VARCHAR(36) PRIMARY KEY,
    email VARCHAR(320) COLLATE utf8mb4_0900_as_ci NOT NULL UNIQUE,
    role VARCHAR(32) NOT NULL CHECK (role IN ('owner','editor')),
    invited_by VARCHAR(36) NOT NULL,
    token_hash VARCHAR(255) UNIQUE NOT NULL,
    created_at VARCHAR(40) NOT NULL,
    expires_at VARCHAR(40) NOT NULL,
    FOREIGN KEY (invited_by) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS forms (
    id VARCHAR(36) PRIMARY KEY,
    slug VARCHAR(255) NOT NULL UNIQUE,
    slug_locked INTEGER NOT NULL DEFAULT 0 CHECK (slug_locked IN (0,1)),
    draft_schema LONGTEXT NOT NULL CHECK (json_valid(draft_schema)),
    published_schema LONGTEXT CHECK (published_schema IS NULL OR json_valid(published_schema)),
    created_at VARCHAR(40) NOT NULL,
    updated_at VARCHAR(40) NOT NULL,
    published_at VARCHAR(40),
    CHECK ((published_schema IS NULL) = (published_at IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS form_submissions (
    id VARCHAR(36) PRIMARY KEY,
    form_id VARCHAR(36) NOT NULL,
    schema_snapshot LONGTEXT NOT NULL CHECK (json_valid(schema_snapshot)),
    field_values LONGTEXT NOT NULL CHECK (json_valid(field_values)),
    created_at VARCHAR(40) NOT NULL,
    KEY idx_form_submissions_form_created (form_id, created_at DESC, id DESC),
    FOREIGN KEY (form_id) REFERENCES forms(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

CREATE TABLE IF NOT EXISTS form_captcha_redemptions (
    token_hash VARCHAR(255) PRIMARY KEY,
    expires_at BIGINT NOT NULL,
    KEY idx_form_captcha_expiry (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

DROP TRIGGER IF EXISTS pocketpress_post_update;
CREATE TRIGGER pocketpress_post_update AFTER UPDATE ON posts FOR EACH ROW
BEGIN
    DECLARE utc_now VARCHAR(40);
    SET utc_now = DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m-%dT%H:%i:%sZ');
    IF OLD.status = 'published' AND NEW.status <> 'published' THEN
        UPDATE working_drafts SET scheduled_for = NULL WHERE post_id = NEW.id AND scheduled_for IS NOT NULL;
    END IF;
    IF OLD.status = 'draft' AND NEW.status = 'draft' THEN
        UPDATE editorial_reviews SET status='changes_requested',
            note='The draft changed after submission. Submit it again when it is ready.'
        WHERE content_id = NEW.id AND working_draft_id IS NULL AND status = 'pending';
    ELSEIF OLD.status <> NEW.status THEN
        DELETE FROM editorial_reviews WHERE content_id = NEW.id;
    END IF;
    IF OLD.status = 'published' AND OLD.published_at <= utc_now
       AND (OLD.slug <> NEW.slug OR OLD.kind <> NEW.kind OR NEW.status <> 'published'
            OR NEW.published_at IS NULL OR NEW.published_at > utc_now) THEN
        INSERT INTO slug_redirects(kind, slug, post_id) VALUES (OLD.kind, OLD.slug, OLD.id)
        ON DUPLICATE KEY UPDATE post_id = OLD.id;
    END IF;
    IF NEW.status = 'published' AND NEW.published_at <= utc_now THEN
        DELETE FROM slug_redirects WHERE kind = NEW.kind AND slug = NEW.slug;
    END IF;
END;

DROP TRIGGER IF EXISTS pocketpress_post_insert;
CREATE TRIGGER pocketpress_post_insert AFTER INSERT ON posts FOR EACH ROW
BEGIN
    IF NEW.status = 'published' AND NEW.published_at <= DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m-%dT%H:%i:%sZ') THEN
        DELETE FROM slug_redirects WHERE kind = NEW.kind AND slug = NEW.slug;
    END IF;
END;

DROP TRIGGER IF EXISTS pocketpress_working_review;
CREATE TRIGGER pocketpress_working_review AFTER UPDATE ON working_drafts FOR EACH ROW
BEGIN
    IF NEW.scheduled_for IS NOT NULL THEN
        DELETE FROM editorial_reviews WHERE working_draft_id = NEW.id;
    ELSE
        UPDATE editorial_reviews SET status = 'changes_requested',
            note = 'The draft changed after submission. Submit it again when it is ready.'
        WHERE working_draft_id = NEW.id AND status = 'pending';
    END IF;
END;

DROP TRIGGER IF EXISTS pocketpress_user_insert;
CREATE TRIGGER pocketpress_user_insert AFTER INSERT ON users FOR EACH ROW
    DELETE FROM user_invitations WHERE email = NEW.email;

DROP TRIGGER IF EXISTS pocketpress_user_update;
CREATE TRIGGER pocketpress_user_update AFTER UPDATE ON users FOR EACH ROW
BEGIN
    IF BINARY NEW.email <> BINARY OLD.email THEN
        DELETE FROM user_invitations WHERE email = NEW.email;
    END IF;
    IF NEW.active = 0 OR NEW.role <> 'owner' THEN
        DELETE FROM user_invitations WHERE invited_by = NEW.id;
    END IF;
END;
