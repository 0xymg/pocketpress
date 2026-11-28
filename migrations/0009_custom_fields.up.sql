CREATE TABLE custom_field_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('post', 'page')),
    fields TEXT NOT NULL CHECK (json_valid(fields))
);
CREATE INDEX idx_custom_field_groups_kind ON custom_field_groups (kind, name, id);
ALTER TABLE posts ADD COLUMN custom_fields TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(custom_fields));
ALTER TABLE post_revisions ADD COLUMN custom_fields TEXT CHECK (custom_fields IS NULL OR json_valid(custom_fields));
