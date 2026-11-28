package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type AgentKey struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expires_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	IssuedBy  string     `json:"-"`
}

func CreateAgentKey(ctx context.Context, db DBTX, key AgentKey, hash string) (AgentKey, error) {
	id, err := NewID()
	if err != nil {
		return AgentKey{}, err
	}
	scopes, err := json.Marshal(key.Scopes)
	if err != nil {
		return AgentKey{}, err
	}
	key.ID = id
	now := formatTime(time.Now().UTC())
	_, err = db.ExecContext(ctx, `INSERT INTO api_keys (id, name, prefix, token_hash, scopes, expires_at, created_at, updated_at, issued_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, key.Name, key.Prefix, hash, string(scopes), nullTime(key.ExpiresAt), now, now, key.IssuedBy)
	return key, err
}

func ListAgentKeys(ctx context.Context, db DBTX) ([]AgentKey, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, name, prefix, scopes, expires_at, revoked_at, issued_by
		FROM api_keys WHERE issued_by IS NOT NULL ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := []AgentKey{}
	for rows.Next() {
		key, err := scanAgentKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, rows.Err()
}

func ResolveAgentKey(ctx context.Context, db DBTX, hash string, now time.Time) (AgentKey, error) {
	return scanAgentKey(db.QueryRowContext(ctx, `SELECT k.id, k.name, k.prefix, k.scopes, k.expires_at, k.revoked_at, k.issued_by
		FROM api_keys k JOIN users u ON u.id = k.issued_by WHERE k.token_hash = ? AND k.revoked_at IS NULL
		AND (k.expires_at IS NULL OR k.expires_at > ?) AND u.active = 1 AND u.role = 'owner'`, hash, formatTime(now)))
}

func RevokeAgentKey(ctx context.Context, db DBTX, id string) error {
	now := formatTime(time.Now().UTC())
	result, err := db.ExecContext(ctx, `UPDATE api_keys SET revoked_at = COALESCE(revoked_at, ?), updated_at = ?
		WHERE id = ? AND issued_by IS NOT NULL`, now, now, id)
	if err != nil {
		return err
	}
	return requireRowsAffected(result)
}

func scanAgentKey(row rowScanner) (AgentKey, error) {
	var key AgentKey
	var scopes string
	var expiry, revoked sql.NullString
	err := row.Scan(&key.ID, &key.Name, &key.Prefix, &scopes, &expiry, &revoked, &key.IssuedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentKey{}, ErrNotFound
	}
	if err != nil {
		return AgentKey{}, err
	}
	if err := json.Unmarshal([]byte(scopes), &key.Scopes); err != nil {
		return AgentKey{}, err
	}
	key.ExpiresAt, err = parseTimePtr(expiry)
	if err != nil {
		return AgentKey{}, err
	}
	key.RevokedAt, err = parseTimePtr(revoked)
	return key, err
}

type AgentActivity struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	Action    string    `json:"action"`
	CreatedAt time.Time `json:"created_at"`
}

func RecordAgentActivity(ctx context.Context, db DBTX, contentID string, key AgentKey, action string) error {
	id, err := NewID()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO agent_content_activity (id, content_id, agent_id, agent_name, action, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, contentID, key.ID, key.Name, action, formatTime(time.Now().UTC()))
	return err
}

func ListAgentActivity(ctx context.Context, db DBTX, contentID string) ([]AgentActivity, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, agent_id, agent_name, action, created_at FROM agent_content_activity
		WHERE content_id = ? ORDER BY created_at DESC, id DESC LIMIT 50`, contentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []AgentActivity{}
	for rows.Next() {
		var entry AgentActivity
		var stamp string
		if err := rows.Scan(&entry.ID, &entry.AgentID, &entry.AgentName, &entry.Action, &stamp); err != nil {
			return nil, err
		}
		entry.CreatedAt, err = parseTime(stamp)
		if err != nil {
			return nil, err
		}
		items = append(items, entry)
	}
	return items, rows.Err()
}
