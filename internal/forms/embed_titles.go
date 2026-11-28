package forms

import (
	"context"
	"encoding/json"
)

// PublishedEmbedTitles returns only the published display names of referenced
// forms. An authorized post preview can call this even when the public API
// is disabled, in which case its hosted forms are unavailable too.
func (s *Service) PublishedEmbedTitles(ctx context.Context, slugs []string) (map[string]string, error) {
	data, err := json.Marshal(slugs)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT slug, json_extract(published_schema,'$.name') FROM forms
		WHERE slug IN (SELECT value FROM json_each(?))
		  AND published_schema IS NOT NULL
		  AND EXISTS (SELECT 1 FROM settings WHERE id=1 AND public_api_enabled=1)`, string(data))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	titles := make(map[string]string)
	for rows.Next() {
		var slug, title string
		if err := rows.Scan(&slug, &title); err != nil {
			return nil, err
		}
		titles[slug] = title
	}
	return titles, rows.Err()
}
