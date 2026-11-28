ALTER TABLE posts ADD COLUMN kind TEXT NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'page'));
CREATE INDEX idx_posts_kind_updated ON posts (kind, updated_at, id);
