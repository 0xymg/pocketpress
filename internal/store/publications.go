package store

import (
	"context"
	"fmt"
	"time"
)

// Publication is the lightweight public projection used by feeds/sitemaps.
// Loading a sitemap never loads editor documents, HTML bodies or media.
type Publication struct {
	Kind         string
	ID           string
	Title        string
	Slug         string
	Excerpt      string
	CanonicalURL string
	Author       string
	PublishedAt  time.Time
	UpdatedAt    time.Time
}

func ListPublications(ctx context.Context, db DBTX, now time.Time, limit int, includePosts, includePages, indexableOnly bool) ([]Publication, error) {
	var postKind, pageKind string
	if includePosts {
		postKind = PostKindPost
	}
	if includePages {
		pageKind = PostKindPage
	}
	rows, err := db.QueryContext(ctx, `
		SELECT p.kind, p.id, p.title, p.slug, COALESCE(p.excerpt, ''),
			COALESCE(p.canonical_url, ''), u.name, p.published_at, p.updated_at
		FROM posts p JOIN users u ON u.id = p.author
		WHERE p.kind IN (?, ?) AND p.status = ? AND p.published_at IS NOT NULL AND p.published_at <= ?
		  AND (? = 0 OR p.seo_noindex = 0)
		ORDER BY p.published_at DESC, p.id DESC LIMIT ?`, postKind, pageKind, PostStatusPublished, formatTime(now), boolToInt(indexableOnly), limit)
	if err != nil {
		return nil, fmt.Errorf("query public publications: %w", err)
	}
	defer rows.Close()
	posts := make([]Publication, 0)
	for rows.Next() {
		var p Publication
		var publishedAt, updatedAt string
		if err := rows.Scan(&p.Kind, &p.ID, &p.Title, &p.Slug, &p.Excerpt, &p.CanonicalURL, &p.Author, &publishedAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan publication: %w", err)
		}
		if p.PublishedAt, err = parseTime(publishedAt); err != nil {
			return nil, err
		}
		if p.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate publications: %w", err)
	}
	return posts, nil
}
