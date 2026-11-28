CREATE TABLE form_captcha_redemptions (
    token_hash TEXT PRIMARY KEY,
    expires_at INTEGER NOT NULL
);
CREATE INDEX idx_form_captcha_expiry ON form_captcha_redemptions(expires_at);
