-- Each formerly public slug points to its entry, so multiple renames never
-- create a chain. Posts and pages have separate public route namespaces.
CREATE TABLE slug_redirects (
    kind TEXT NOT NULL CHECK (kind IN ('post', 'page')),
    slug TEXT NOT NULL,
    post_id TEXT NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    PRIMARY KEY (kind, slug)
);
CREATE INDEX idx_slug_redirects_post_id ON slug_redirects(post_id);

-- Remember the last live URL when a record is renamed or taken offline.
-- A draft can change its slug repeatedly before being published again.
CREATE TRIGGER slug_redirects_on_update
AFTER UPDATE OF kind, slug, status, published_at ON posts
BEGIN
    INSERT INTO slug_redirects(kind, slug, post_id)
    SELECT OLD.kind, OLD.slug, OLD.id
    WHERE OLD.status = 'published'
      AND OLD.published_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
      AND (OLD.slug <> NEW.slug OR OLD.kind <> NEW.kind OR NEW.status <> 'published'
           OR NEW.published_at IS NULL OR NEW.published_at > strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT(kind, slug) DO UPDATE SET post_id = excluded.post_id;

    DELETE FROM slug_redirects
    WHERE kind = NEW.kind AND slug = NEW.slug AND NEW.status = 'published'
      AND NEW.published_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now');
END;

CREATE TRIGGER slug_redirects_on_insert
AFTER INSERT ON posts
WHEN NEW.status = 'published' AND NEW.published_at <= strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
BEGIN
    DELETE FROM slug_redirects WHERE kind = NEW.kind AND slug = NEW.slug;
END;
