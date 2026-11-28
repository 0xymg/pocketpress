package store

import (
	"regexp"
	"strings"
)

var (
	nocaseColumn   = regexp.MustCompile(`([a-z_.]+) COLLATE NOCASE`)
	conflictUpdate = regexp.MustCompile(`ON CONFLICT\([a-z_]+\) DO UPDATE SET`)
	excludedColumn = regexp.MustCompile(`excluded\.([a-z_]+)`)
	sqliteSearch   = regexp.MustCompile(`(?s)posts\.id IN \(\s*SELECT s.post_id FROM posts_fts.*?WHERE posts_fts MATCH \?\s*\)`)
)

// The queries shared by the repositories use question-mark parameters.
// These rewrites are limited to the SQLite primitives used by the queries:
// text search, JSON traversal and MySQL's equivalent of ON CONFLICT.
func adaptQuery(engine, query string) string {
	if strings.Contains(query, " COLLATE NOCASE") {
		query = nocaseColumn.ReplaceAllString(query, "LOWER($1)")
	}
	if engine == PostgreSQL {
		query = strings.ReplaceAll(query, "INSTR(", "strpos(")
		query = strings.ReplaceAll(query, "folder_id IS NULLIF(?, '')", "folder_id IS NOT DISTINCT FROM NULLIF(?, '')")
		query = strings.ReplaceAll(query, "SELECT value FROM json_each(?)", "SELECT value FROM jsonb_array_elements_text(CAST(? AS jsonb)) AS items(value)")
		query = sqliteSearch.ReplaceAllStringFunc(query, func(string) string {
			return `to_tsvector('simple', pocketpress_search_text(title || ' ' || COALESCE(excerpt, '') || ' ' || content_text))
				@@ to_tsquery('simple', replace(replace(replace(pocketpress_search_text(CAST(? AS text)), '"', ''), '*', ':*'), ' AND ', ' & '))`
		})
		if strings.Contains(query, "json_tree(") {
			query = strings.ReplaceAll(query, "FROM custom_field_groups g, json_tree(g.fields) f WHERE f.atom = ? AND (f.key = 'default' OR f.path LIKE '%.default%')",
				`FROM custom_field_groups g WHERE jsonb_path_exists(g.fields::jsonb, 'strict $.**.default.** ? (@ == $id)', jsonb_build_object('id', CAST(? AS text)), true)`)
			query = strings.ReplaceAll(query, "FROM posts p, json_tree(p.custom_fields) f WHERE f.atom = ?",
				`FROM posts p WHERE jsonb_path_exists(p.custom_fields::jsonb, 'strict $.** ? (@ == $id)', jsonb_build_object('id', CAST(? AS text)), true)`)
			query = strings.ReplaceAll(query, "FROM working_drafts d, json_tree(json_extract(d.snapshot, '$.Row.CustomFields')) f WHERE f.atom = ?",
				`FROM working_drafts d WHERE jsonb_path_exists(json_extract(d.snapshot, '$.Row.CustomFields')::jsonb, 'strict $.** ? (@ == $id)', jsonb_build_object('id', CAST(? AS text)), true)`)
		}
		return dbBindings(query)
	}

	query = strings.ReplaceAll(query, "folder_id IS NULLIF(?, '')", "folder_id <=> NULLIF(?, '')")
	query = strings.ReplaceAll(query, "SELECT ? UNION ALL SELECT f.parent_id", "SELECT CAST(? AS CHAR(36)) UNION ALL SELECT f.parent_id")
	query = strings.ReplaceAll(query, "SELECT value FROM json_each(?)", "SELECT value FROM JSON_TABLE(?, '$[*]' COLUMNS(value VARCHAR(255) PATH '$')) AS items")
	query = strings.ReplaceAll(query, "json_extract(published_schema,'$.name')", "JSON_UNQUOTE(JSON_EXTRACT(published_schema,'$.name'))")
	query = strings.ReplaceAll(query, "json_extract(d.snapshot,'$.Row.Title')", "JSON_UNQUOTE(JSON_EXTRACT(d.snapshot,'$.Row.Title'))")
	for _, path := range []string{"CoverImage", "OGImage"} {
		expr := "json_extract(d.snapshot, '$.Row." + path + "')"
		query = strings.ReplaceAll(query, expr, "JSON_UNQUOTE("+expr+")")
	}
	query = sqliteSearch.ReplaceAllStringFunc(query, func(string) string {
		return `MATCH(title, excerpt, content_text) AGAINST (CONCAT('+', REPLACE(REPLACE(?, '"', ''), ' AND ', ' +')) IN BOOLEAN MODE)`
	})
	if strings.Contains(query, "json_tree(") {
		query = strings.ReplaceAll(query, "FROM custom_field_groups g, json_tree(g.fields) f WHERE f.atom = ? AND (f.key = 'default' OR f.path LIKE '%.default%')",
			`FROM custom_field_groups g WHERE JSON_SEARCH(g.fields, 'one', ?, NULL, '$**.default') IS NOT NULL`)
		query = strings.ReplaceAll(query, "FROM posts p, json_tree(p.custom_fields) f WHERE f.atom = ?",
			`FROM posts p WHERE JSON_SEARCH(p.custom_fields, 'one', ?) IS NOT NULL`)
		query = strings.ReplaceAll(query, "FROM working_drafts d, json_tree(json_extract(d.snapshot, '$.Row.CustomFields')) f WHERE f.atom = ?",
			`FROM working_drafts d WHERE JSON_SEARCH(JSON_UNQUOTE(JSON_EXTRACT(d.snapshot, '$.Row.CustomFields')), 'one', ?) IS NOT NULL`)
	}
	if strings.Contains(query, "ON CONFLICT(token_hash) DO NOTHING") {
		query = strings.Replace(query, "INSERT INTO", "INSERT IGNORE INTO", 1)
		return strings.Replace(query, "ON CONFLICT(token_hash) DO NOTHING", "", 1)
	}
	if strings.Contains(query, "ON CONFLICT(") {
		query = conflictUpdate.ReplaceAllString(query, "ON DUPLICATE KEY UPDATE")
		query = excludedColumn.ReplaceAllString(query, "VALUES($1)")
	}
	return query
}
