package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ResolveSlugRedirect returns the current public slug for a former public URL.
func ResolveSlugRedirect(ctx context.Context, db DBTX, kind, slug string, now time.Time) (string, error) {
	var target string
	err := db.QueryRowContext(ctx, `
		SELECT p.slug
		FROM slug_redirects r JOIN posts p ON p.id = r.post_id AND p.kind = r.kind
		WHERE r.kind = ? AND r.slug = ? AND p.slug <> r.slug
		  AND p.status = 'published' AND p.published_at <= ?
		  AND NOT EXISTS (
		      SELECT 1 FROM posts live WHERE live.slug = r.slug AND live.kind = r.kind
		        AND live.status = 'published' AND live.published_at <= ?
		  )`, kind, slug, formatTime(now), formatTime(now)).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return target, err
}
