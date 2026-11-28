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

-- A review applies to one submission. Keep feedback after a correction and
-- require a fresh submission before the reviewer can approve the new text.
CREATE TRIGGER editorial_reviews_post_edit AFTER UPDATE ON posts
WHEN NEW.status = 'draft' AND OLD.status = 'draft'
BEGIN
    UPDATE editorial_reviews SET status = 'changes_requested',
        note = 'The draft changed after submission. Submit it again when it is ready.'
    WHERE content_id = NEW.id AND working_draft_id IS NULL AND status = 'pending';
END;

CREATE TRIGGER editorial_reviews_post_status AFTER UPDATE OF status ON posts
WHEN NEW.status <> OLD.status
BEGIN
    DELETE FROM editorial_reviews WHERE content_id = NEW.id;
END;

CREATE TRIGGER editorial_reviews_working_edit AFTER UPDATE ON working_drafts
BEGIN
    DELETE FROM editorial_reviews WHERE working_draft_id = NEW.id AND NEW.scheduled_for IS NOT NULL;
    UPDATE editorial_reviews SET status = 'changes_requested',
        note = 'The draft changed after submission. Submit it again when it is ready.'
    WHERE working_draft_id = NEW.id AND status = 'pending';
END;
