CREATE TABLE user_invitations (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE COLLATE NOCASE,
    role TEXT NOT NULL CHECK (role IN ('owner','editor')),
    invited_by TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT UNIQUE NOT NULL,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL
);

-- Any path that registers an address invalidates its outstanding invitation.
-- The link cannot become usable again if the account later changes address.
CREATE TRIGGER invitations_user_created AFTER INSERT ON users
BEGIN
    DELETE FROM user_invitations WHERE email = NEW.email;
END;

CREATE TRIGGER invitations_user_email AFTER UPDATE OF email ON users
WHEN NEW.email <> OLD.email
BEGIN
    DELETE FROM user_invitations WHERE email = NEW.email;
END;

CREATE TRIGGER invitations_owner_removed AFTER UPDATE OF active, role ON users
WHEN NEW.active = 0 OR NEW.role <> 'owner'
BEGIN
    DELETE FROM user_invitations WHERE invited_by = NEW.id;
END;
