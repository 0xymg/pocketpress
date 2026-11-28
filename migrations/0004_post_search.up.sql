DROP TRIGGER IF EXISTS posts_fts_ai;
DROP TRIGGER IF EXISTS posts_fts_ad;
DROP TRIGGER IF EXISTS posts_fts_au;
DROP TABLE IF EXISTS posts_fts;

-- Keep index IDs stable across VACUUM and backups. posts has a text primary
-- key, so its implicit rowids can change when SQLite rewrites the database.
CREATE TABLE post_search_ids (
    id INTEGER PRIMARY KEY,
    post_id TEXT NOT NULL UNIQUE
);

CREATE VIRTUAL TABLE posts_fts USING fts5(
    title, excerpt, content_text,
    content='', contentless_delete=1, tokenize='unicode61 remove_diacritics 2'
);

INSERT INTO post_search_ids (post_id) SELECT id FROM posts;
INSERT INTO posts_fts (rowid, title, excerpt, content_text)
SELECT s.id, p.title, p.excerpt, p.content_text
FROM posts p JOIN post_search_ids s ON s.post_id = p.id;

CREATE TRIGGER posts_search_insert AFTER INSERT ON posts BEGIN
    INSERT INTO post_search_ids (post_id) VALUES (new.id);
    INSERT INTO posts_fts (rowid, title, excerpt, content_text)
    SELECT id, new.title, new.excerpt, new.content_text
    FROM post_search_ids WHERE post_id = new.id;
END;

CREATE TRIGGER posts_search_update AFTER UPDATE OF id, title, excerpt, content_text ON posts
WHEN old.id IS NOT new.id OR old.title IS NOT new.title
    OR old.excerpt IS NOT new.excerpt OR old.content_text IS NOT new.content_text
BEGIN
    DELETE FROM posts_fts WHERE rowid = (SELECT id FROM post_search_ids WHERE post_id = old.id);
    UPDATE post_search_ids SET post_id = new.id WHERE post_id = old.id;
    INSERT INTO posts_fts (rowid, title, excerpt, content_text)
    SELECT id, new.title, new.excerpt, new.content_text
    FROM post_search_ids WHERE post_id = new.id;
END;

CREATE TRIGGER posts_search_delete AFTER DELETE ON posts BEGIN
    DELETE FROM posts_fts WHERE rowid = (SELECT id FROM post_search_ids WHERE post_id = old.id);
    DELETE FROM post_search_ids WHERE post_id = old.id;
END;
