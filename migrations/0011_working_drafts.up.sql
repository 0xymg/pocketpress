CREATE TABLE working_drafts (
    post_id TEXT PRIMARY KEY REFERENCES posts(id) ON DELETE CASCADE,
    id TEXT UNIQUE NOT NULL,
    snapshot TEXT NOT NULL CHECK(json_valid(snapshot)),
    base_hash BLOB NOT NULL,
    editor_id TEXT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    updated_at TEXT NOT NULL,
    scheduled_for TEXT
);
CREATE INDEX idx_working_drafts_schedule ON working_drafts(scheduled_for) WHERE scheduled_for IS NOT NULL;
-- Taking content offline cancels its pending publication, while preserving edits.
CREATE TRIGGER working_draft_unpublish AFTER UPDATE OF status ON posts
WHEN OLD.status = 'published' AND NEW.status <> 'published'
BEGIN
    UPDATE working_drafts SET scheduled_for = NULL WHERE post_id = NEW.id AND scheduled_for IS NOT NULL;
END;
