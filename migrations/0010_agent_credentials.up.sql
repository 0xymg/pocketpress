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
