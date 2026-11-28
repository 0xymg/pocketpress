ALTER TABLE settings ADD COLUMN setup_storage_driver TEXT
    CHECK (setup_storage_driver IN ('local', 's3'));
