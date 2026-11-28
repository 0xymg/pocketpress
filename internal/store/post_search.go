package store

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// These bounds keep MATCH query work predictable during search-as-you-type.
const (
	maxPostSearchRunes = 256
	maxPostSearchTerms = 16
)

// postSearchClause treats input as plain text. Only the generated MATCH
// expression can contain operators. Search words match prefixes and each
// word must match somewhere in the indexed title, excerpt or body.
func postSearchClause(raw string, titleSubstring bool) (string, []any) {
	if utf8.RuneCountInString(raw) > maxPostSearchRunes {
		return "1 = 0", nil
	}
	words := strings.FieldsFunc(raw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && !unicode.Is(unicode.Co, r)
	})
	// A mark by itself can yield no SQLite tokens. Ignore such terms.
	terms := make([]string, 0, len(words))
	for _, word := range words {
		if strings.ContainsFunc(word, func(r rune) bool { return !unicode.IsMark(r) }) {
			terms = append(terms, `"`+word+`"*`)
		}
	}
	if len(terms) > maxPostSearchTerms {
		return "1 = 0", nil
	}
	const substring = "INSTR(LOWER(title), LOWER(?)) > 0"
	if len(terms) == 0 {
		if titleSubstring {
			return substring, []any{raw}
		}
		return "1 = 0", nil
	}
	const fullText = `posts.id IN (
		SELECT s.post_id FROM posts_fts
		JOIN post_search_ids s ON s.id = posts_fts.rowid
		WHERE posts_fts MATCH ?
	)`
	args := []any{strings.Join(terms, " AND ")}
	if titleSubstring {
		return "(" + fullText + " OR " + substring + ")", append(args, raw)
	}
	return fullText, args
}
