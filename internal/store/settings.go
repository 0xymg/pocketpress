package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// Settings is the single row of the settings table (singleton: id is
// always 1).
type Settings struct {
	AvailableLocales           []string
	RequireReviewBeforePublish bool
	SiteName                   string
	SiteURL                    string
	AdminTitle                 string
	Locale                     string
	Timezone                   string
	DefaultAuthor              string // user ID, "" means unset (NULL in storage)
	CORSOrigins                []string
	PublicAPIEnabled           bool
	PreviewURLTemplate         string
	PostURLTemplate            string
	PageURLTemplate            string
	WebhookUserAgent           string
	SetupStorageDriver         string
}

// settingsID is the fixed primary key of the singleton settings row.
const settingsID = 1

// CreateSettings inserts the singleton settings row. It is a plain
// INSERT, not an upsert: the settings.id PRIMARY KEY CHECK (id = 1)
// constraint means a second call fails with a constraint violation. That
// is intentional — it is what makes "setup cannot run twice" (see the
// development plan's Phase 2 acceptance criteria) hold at the storage
// layer instead of relying only on an application-level check.
func CreateSettings(ctx context.Context, db DBTX, s Settings) (Settings, error) {
	corsOrigins, err := marshalCORSOrigins(s.CORSOrigins)
	if err != nil {
		return Settings{}, err
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO settings (
			id, site_name, site_url, admin_title, locale, timezone,
			default_author, cors_origins, public_api_enabled,
			preview_url_template, webhook_user_agent, post_url_template, page_url_template, setup_storage_driver, available_locales, require_review_before_publish
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		settingsID, s.SiteName, s.SiteURL, s.AdminTitle, s.Locale, s.Timezone,
		nullString(s.DefaultAuthor), corsOrigins, boolToInt(s.PublicAPIEnabled),
		nullString(s.PreviewURLTemplate), s.WebhookUserAgent, nullString(s.PostURLTemplate), nullString(s.PageURLTemplate), nullString(s.SetupStorageDriver), settingsLocales(s), boolToInt(s.RequireReviewBeforePublish),
	)
	if err != nil {
		return Settings{}, fmt.Errorf("insert settings: %w", err)
	}

	return s, nil
}

// GetSettings returns the singleton settings row. Returns ErrNotFound if
// setup has not created it yet.
func GetSettings(ctx context.Context, db DBTX) (Settings, error) {
	row := db.QueryRowContext(ctx, `
		SELECT site_name, site_url, admin_title, locale, timezone,
			default_author, cors_origins, public_api_enabled,
			preview_url_template, webhook_user_agent, post_url_template, page_url_template, setup_storage_driver, available_locales, require_review_before_publish
		FROM settings
		WHERE id = ?`,
		settingsID,
	)

	var (
		s                  Settings
		defaultAuthor      sql.NullString
		corsOrigins        string
		publicAPIEnabled   int
		previewURLTemplate sql.NullString
		postURLTemplate    sql.NullString
		pageURLTemplate    sql.NullString
		setupStorageDriver sql.NullString
		availableLocales   string
		requireReview      int
	)

	err := row.Scan(&s.SiteName, &s.SiteURL, &s.AdminTitle, &s.Locale, &s.Timezone,
		&defaultAuthor, &corsOrigins, &publicAPIEnabled, &previewURLTemplate, &s.WebhookUserAgent, &postURLTemplate, &pageURLTemplate, &setupStorageDriver, &availableLocales, &requireReview,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, ErrNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("scan settings: %w", err)
	}

	s.DefaultAuthor = stringOrEmpty(defaultAuthor)
	s.PublicAPIEnabled = publicAPIEnabled != 0
	s.PreviewURLTemplate = stringOrEmpty(previewURLTemplate)
	s.PostURLTemplate = stringOrEmpty(postURLTemplate)
	s.PageURLTemplate = stringOrEmpty(pageURLTemplate)
	s.SetupStorageDriver = stringOrEmpty(setupStorageDriver)
	s.RequireReviewBeforePublish = requireReview != 0
	if err := json.Unmarshal([]byte(availableLocales), &s.AvailableLocales); err != nil {
		return Settings{}, err
	}

	if s.CORSOrigins, err = unmarshalCORSOrigins(corsOrigins); err != nil {
		return Settings{}, err
	}

	return s, nil
}

// UpdateSettings overwrites the singleton settings row. Returns
// ErrNotFound if setup has not created it yet.
func UpdateSettings(ctx context.Context, db *sql.DB, s Settings) error {
	corsOrigins, err := marshalCORSOrigins(s.CORSOrigins)
	if err != nil {
		return err
	}

	res, err := db.ExecContext(ctx, `
		UPDATE settings SET
			site_name = ?, site_url = ?, admin_title = ?, locale = ?, timezone = ?,
			default_author = ?, cors_origins = ?, public_api_enabled = ?,
			preview_url_template = ?, webhook_user_agent = ?, post_url_template = ?, page_url_template = ?, available_locales = ?, require_review_before_publish = ?
		WHERE id = ?`,
		s.SiteName, s.SiteURL, s.AdminTitle, s.Locale, s.Timezone,
		nullString(s.DefaultAuthor), corsOrigins, boolToInt(s.PublicAPIEnabled),
		nullString(s.PreviewURLTemplate), s.WebhookUserAgent, nullString(s.PostURLTemplate), nullString(s.PageURLTemplate), settingsLocales(s), boolToInt(s.RequireReviewBeforePublish), settingsID,
	)
	if err != nil {
		return fmt.Errorf("update settings: %w", err)
	}
	return requireRowsAffected(res)
}

// IsInitialized reports whether PocketPress has completed first-run setup:
// at least one active owner exists, and the singleton settings row exists.
// Both must hold, since setup creates them together (see the development
// plan's "After setup" sequence).
func IsInitialized(ctx context.Context, db DBTX) (bool, error) {
	var ownerExists bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM users WHERE role = ? AND active = 1)`, RoleOwner,
	).Scan(&ownerExists); err != nil {
		return false, fmt.Errorf("check owner exists: %w", err)
	}
	if !ownerExists {
		return false, nil
	}

	var settingsExists bool
	if err := db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM settings WHERE id = ?)`, settingsID,
	).Scan(&settingsExists); err != nil {
		return false, fmt.Errorf("check settings exists: %w", err)
	}

	return settingsExists, nil
}

// GetSetupStorageDriver returns the installer choice, or an empty string
// when uploads should use the deployment's default.
func GetSetupStorageDriver(ctx context.Context, db DBTX) (string, error) {
	var driver sql.NullString
	err := db.QueryRowContext(ctx, `SELECT setup_storage_driver FROM settings WHERE id = ?`, settingsID).Scan(&driver)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get setup storage driver: %w", err)
	}
	return stringOrEmpty(driver), nil
}

func marshalCORSOrigins(origins []string) (string, error) {
	if origins == nil {
		origins = []string{}
	}
	b, err := json.Marshal(origins)
	if err != nil {
		return "", fmt.Errorf("marshal cors_origins: %w", err)
	}
	return string(b), nil
}

func unmarshalCORSOrigins(raw string) ([]string, error) {
	var origins []string
	if err := json.Unmarshal([]byte(raw), &origins); err != nil {
		return nil, fmt.Errorf("unmarshal cors_origins: %w", err)
	}
	return origins, nil
}

func settingsLocales(s Settings) string {
	locales := s.AvailableLocales
	if len(locales) == 0 {
		locale := s.Locale
		if locale == "" {
			locale = "en"
		}
		locales = []string{locale}
	}
	raw, _ := json.Marshal(locales)
	return string(raw)
}
