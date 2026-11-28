// Package discovery renders public blog metadata as RSS, Atom and sitemap
// documents. It has no HTTP or database dependencies.
package discovery

import (
	"encoding/xml"
	"errors"
	"net/url"
	"strings"
	"time"
)

const MaxSitemapPosts = 50_000

var (
	ErrURLTemplate = errors.New("Post URL template must be an absolute http(s) URL containing {slug} in its path or query, without credentials or a fragment.")
	ErrSitemapSize = errors.New("sitemap exceeds the 50,000 post or 50 MiB limit")
)

type Site struct {
	Name            string
	URL             string
	Locale          string
	PostURLTemplate string
	PageURLTemplate string
}

// Post contains only public metadata; no email addresses or editor documents.
type Post struct {
	IsPage       bool
	ID           string
	Title        string
	Slug         string
	Excerpt      string
	CanonicalURL string
	Author       string
	PublishedAt  time.Time
	UpdatedAt    time.Time
}

func ValidatePostURLTemplate(template string) error {
	u, err := url.Parse(template)
	if err != nil || !safeURL(u) || !strings.Contains(template, "{slug}") || !strings.Contains(u.Path+"?"+u.RawQuery, "{slug}") {
		return ErrURLTemplate
	}
	remaining := strings.ReplaceAll(template, "{slug}", "example-post")
	if strings.ContainsAny(remaining, "{}") || len(remaining) >= 2048 {
		return ErrURLTemplate
	}
	return nil
}

// SameOrigin reports whether the supplied templates address the same site.
func SameOrigin(a, b string) bool {
	left, _ := url.Parse(a)
	right, _ := url.Parse(b)
	return left != nil && right != nil && left.Scheme == right.Scheme &&
		strings.EqualFold(left.Host, right.Host)
}

func safeURL(u *url.URL) bool {
	return u != nil && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.Opaque == ""
}

// PostURL prefers a valid canonical URL. A malformed legacy canonical URL
// falls back to the configured template rather than breaking every entry.
func PostURL(template string, post Post) (string, error) {
	if err := ValidatePostURLTemplate(template); err != nil {
		return "", err
	}
	if u, err := url.Parse(post.CanonicalURL); err == nil && safeURL(u) {
		if canonical := u.String(); len(canonical) < 2048 {
			return canonical, nil
		}
	}
	parts := strings.SplitN(template, "?", 2)
	result := strings.ReplaceAll(parts[0], "{slug}", url.PathEscape(post.Slug))
	if len(parts) == 2 {
		result += "?" + strings.ReplaceAll(parts[1], "{slug}", url.QueryEscape(post.Slug))
	}
	u, err := url.Parse(result)
	if err != nil || !safeURL(u) {
		return "", ErrURLTemplate
	}
	result = u.String()
	if len(result) >= 2048 {
		return "", ErrURLTemplate
	}
	return result, nil
}

func modified(post Post) time.Time {
	if post.PublishedAt.After(post.UpdatedAt) {
		return post.PublishedAt.UTC()
	}
	return post.UpdatedAt.UTC()
}

func latest(posts []Post) time.Time {
	// Empty feeds need a stable Atom updated value and a stable ETag.
	updated := time.Unix(0, 0).UTC()
	for _, post := range posts {
		if m := modified(post); m.After(updated) {
			updated = m
		}
	}
	return updated
}

func document(value any) ([]byte, error) {
	body, err := xml.Marshal(value)
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}
