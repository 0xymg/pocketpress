CREATE TABLE forms (
    id TEXT PRIMARY KEY,
    slug TEXT NOT NULL UNIQUE,
    slug_locked INTEGER NOT NULL DEFAULT 0 CHECK (slug_locked IN (0,1)),
    draft_schema TEXT NOT NULL CHECK (json_valid(draft_schema)),
    published_schema TEXT CHECK (published_schema IS NULL OR json_valid(published_schema)),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    published_at TEXT,
    CHECK ((published_schema IS NULL) = (published_at IS NULL))
);
CREATE TABLE form_submissions (
    id TEXT PRIMARY KEY,
    form_id TEXT NOT NULL REFERENCES forms(id) ON DELETE RESTRICT,
    schema_snapshot TEXT NOT NULL CHECK (json_valid(schema_snapshot)),
    field_values TEXT NOT NULL CHECK (json_valid(field_values)),
    created_at TEXT NOT NULL
);
CREATE INDEX idx_form_submissions_form_created ON form_submissions(form_id, created_at DESC, id DESC);
