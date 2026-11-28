-- A frontend-owned permalink template; intentionally unset until the owner
-- configures their actual blog route (PocketPress does not render a website).
ALTER TABLE settings ADD COLUMN post_url_template TEXT;
