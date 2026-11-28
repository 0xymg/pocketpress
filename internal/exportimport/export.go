// Package exportimport decodes blog post exports without accessing the network.
package exportimport

import (
	"bytes"
	"errors"
	"html"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	MaxFileBytes = 16 << 20
	MaxPosts     = 2000
	MaxBodyBytes = 2 << 20
)

type Post struct {
	Title, Slug, Excerpt, HTML string
	Categories, Tags           []string
	Warnings                   []string
	BodyTooLarge               bool
}

type Export struct {
	Posts     []Post
	Skipped   int
	bodyBytes int
}

func Parse(format string, data []byte, sourceURL *url.URL) (Export, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(data) > MaxFileBytes {
		return Export{}, errors.New("The export must be at most 16 MiB.")
	}
	if !utf8.Valid(data) {
		return Export{}, errors.New("Choose a UTF-8 export file.")
	}
	var result Export
	var err error
	switch format {
	case "ghost":
		result, err = parseGhost(data, sourceURL)
	case "wordpress":
		result, err = parseWordPress(data, sourceURL)
	default:
		return Export{}, errors.New("Choose the Ghost or WordPress export format.")
	}
	if err != nil {
		return Export{}, err
	}
	if len(result.Posts) == 0 {
		return Export{}, errors.New("The export contains no blog posts.")
	}
	return result, nil
}

func (e *Export) add(post Post) error {
	if len(e.Posts) >= MaxPosts {
		return errors.New("The export contains more than 2,000 posts. Split it into smaller files.")
	}
	e.bodyBytes += len(post.HTML)
	if e.bodyBytes > 2*MaxFileBytes {
		return errors.New("The converted export is too large. Split it into smaller files.")
	}
	e.Posts = append(e.Posts, post)
	return nil
}

// HTML can grow when repeated references and editor nodes are expanded.
// Reject over-limit bodies instead of exposing partial output in the review.
type limitedHTML struct {
	text     strings.Builder
	exceeded bool
}

func (b *limitedHTML) WriteString(s string) {
	if b.exceeded {
		return
	}
	if len(s) > MaxBodyBytes-b.text.Len() {
		b.exceeded = true
		return
	}
	b.text.WriteString(s)
}

func (b *limitedHTML) Write(p []byte) (int, error) {
	b.WriteString(string(p))
	return len(p), nil
}

func (b *limitedHTML) String() string { return b.text.String() }

func (p *Post) resolveReferences(base *url.URL) {
	if p.BodyTooLarge || len(p.HTML) > MaxBodyBytes {
		p.HTML = ""
		p.BodyTooLarge = true
		return
	}
	p.HTML, p.BodyTooLarge = normalizeReferences(p.HTML, base, &p.Warnings)
}

// WebURL accepts an optional canonical base with no embedded credentials.
func WebURL(raw string) *url.URL {
	if len(raw) > 2048 {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil
	}
	return u
}

func imageHTML(src, alt string) string {
	return `<img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(alt) + `">`
}
