package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Invitation contains exactly the shareable metadata of an unconsumed invite.
// The token digest is used only in SQL lookups and is never returned.
type Invitation struct {
	ID        string
	Email     string
	Role      string
	Status    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

const invitationColumns = "id,email,role,created_at,expires_at"

func scanInvitation(row rowScanner, now time.Time) (Invitation, error) {
	var inv Invitation
	var created, expires string
	err := row.Scan(&inv.ID, &inv.Email, &inv.Role, &created, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return inv, ErrNotFound
	}
	if err != nil {
		return inv, err
	}
	inv.CreatedAt, err = parseTime(created)
	if err != nil {
		return inv, err
	}
	inv.ExpiresAt, err = parseTime(expires)
	if err != nil {
		return inv, err
	}
	inv.Status = "pending"
	if !inv.ExpiresAt.After(now) {
		inv.Status = "expired"
	}
	return inv, nil
}

func ListInvitations(ctx context.Context, db DBTX, now time.Time) ([]Invitation, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+invitationColumns+` FROM user_invitations ORDER BY created_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Invitation{}
	for rows.Next() {
		inv, err := scanInvitation(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func GetInvitationByTokenHash(ctx context.Context, db DBTX, hash string, now time.Time) (Invitation, error) {
	return scanInvitation(db.QueryRowContext(ctx, `SELECT `+invitationColumns+` FROM user_invitations WHERE token_hash=? AND expires_at>?`, hash, formatTime(now)), now)
}

func GetInvitationByEmail(ctx context.Context, db DBTX, email string, now time.Time) (Invitation, error) {
	return scanInvitation(db.QueryRowContext(ctx, `SELECT `+invitationColumns+` FROM user_invitations WHERE LOWER(email)=LOWER(?)`, email), now)
}

// Keep the active-owner check in the issuance statement itself, in case the
// caller loses that role after HTTP authorization but before persistence.
func InsertInvitation(ctx context.Context, db DBTX, email, role, issuer, hash string, now, expires time.Time) (Invitation, error) {
	id, err := newID()
	if err != nil {
		return Invitation{}, err
	}
	result, err := db.ExecContext(ctx, `INSERT INTO user_invitations(id,email,role,invited_by,token_hash,created_at,expires_at)
		SELECT ?,?,?,id,?,?,? FROM users WHERE id=? AND active=1 AND role='owner'`,
		id, email, role, hash, formatTime(now), formatTime(expires), issuer)
	if err != nil {
		return Invitation{}, err
	}
	if err := requireRowsAffected(result); err != nil {
		return Invitation{}, err
	}
	return scanInvitation(db.QueryRowContext(ctx, `SELECT `+invitationColumns+` FROM user_invitations WHERE id=?`, id), now)
}

func RotateInvitation(ctx context.Context, db DBTX, id, issuer, hash string, now, expires time.Time) (Invitation, error) {
	result, err := db.ExecContext(ctx, `UPDATE user_invitations SET token_hash=?, invited_by=?, created_at=?, expires_at=?
		WHERE id=? AND EXISTS (SELECT 1 FROM users WHERE id=? AND active=1 AND role='owner')`,
		hash, issuer, formatTime(now), formatTime(expires), id, issuer)
	if err != nil {
		return Invitation{}, err
	}
	if err := requireRowsAffected(result); err != nil {
		return Invitation{}, err
	}
	return scanInvitation(db.QueryRowContext(ctx, `SELECT `+invitationColumns+` FROM user_invitations WHERE id=?`, id), now)
}

func DeleteInvitation(ctx context.Context, db DBTX, id string) error {
	res, err := db.ExecContext(ctx, `DELETE FROM user_invitations WHERE id=?`, id)
	if err != nil {
		return err
	}
	return requireRowsAffected(res)
}

func RevokeInvitation(ctx context.Context, db DBTX, id, issuerID string) error {
	res, err := db.ExecContext(ctx, `DELETE FROM user_invitations WHERE id=?
		AND EXISTS (SELECT 1 FROM users WHERE id=? AND active=1 AND role='owner')`, id, issuerID)
	if err != nil {
		return err
	}
	return requireRowsAffected(res)
}
