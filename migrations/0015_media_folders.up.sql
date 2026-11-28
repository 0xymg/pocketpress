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
