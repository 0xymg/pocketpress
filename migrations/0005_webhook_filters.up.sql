ALTER TABLE webhooks ADD COLUMN filters TEXT NOT NULL DEFAULT '{"category_ids":[],"tag_ids":[]}';
