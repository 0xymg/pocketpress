ALTER TABLE custom_field_groups RENAME TO custom_field_groups_old;
CREATE TABLE custom_field_groups (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('post', 'page')),
    fields TEXT NOT NULL CHECK (json_valid(fields))
);
-- Refuse to downgrade if shared groups would be lost.
INSERT INTO custom_field_groups (id, name, kind, fields)
SELECT id, name, kind, fields FROM custom_field_groups_old;
DROP TABLE custom_field_groups_old;
CREATE INDEX idx_custom_field_groups_kind ON custom_field_groups (kind, name, id);
