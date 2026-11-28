DROP INDEX idx_media_folder_items;
ALTER TABLE media DROP COLUMN folder_id;
DROP INDEX idx_media_folder_sibling_names;
UPDATE media_folders SET parent_id = NULL;
DROP TABLE media_folders;
