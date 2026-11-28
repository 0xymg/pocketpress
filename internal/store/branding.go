package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type AdminBranding struct {
	Title        string
	LogoID       string
	LogoFilename string
}

func GetAdminBranding(ctx context.Context, db *sql.DB) (AdminBranding, error) {
	var branding AdminBranding
	err := db.QueryRowContext(ctx, `
		SELECT settings.admin_title, COALESCE(media.id, ''), COALESCE(media.original_name, '')
		FROM settings
		LEFT JOIN media ON media.id = settings.admin_logo
		WHERE settings.id = ?`, settingsID,
	).Scan(&branding.Title, &branding.LogoID, &branding.LogoFilename)
	if errors.Is(err, sql.ErrNoRows) {
		return AdminBranding{}, ErrNotFound
	}
	if err != nil {
		return AdminBranding{}, fmt.Errorf("get admin branding: %w", err)
	}
	return branding, nil
}

// SetAdminLogo changes only the logo. An empty ID restores the default.
// Return ErrNotFound if the settings row or the selected image is missing.
func SetAdminLogo(ctx context.Context, db *sql.DB, id string) error {
	result, err := db.ExecContext(ctx, `
		UPDATE settings SET admin_logo = NULLIF(?, '')
		WHERE id = ? AND (? = '' OR EXISTS (SELECT 1 FROM media WHERE id = ?))`,
		id, settingsID, id, id,
	)
	if err != nil {
		return fmt.Errorf("set admin logo: %w", err)
	}
	return requireRowsAffected(result)
}
