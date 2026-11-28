package discovery_test

import (
	"bytes"
	"encoding/xml"
	"errors"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/discovery"
)

func site() discovery.Site {
	return discovery.Site{
		Name: "News & updates", URL: "https://product.example.com", Locale: "en",
		PostURLTemplate: "https://product.example.com/blog/{slug}",
	}
}

func post() discovery.Post {
	return discovery.Post{
		ID: "01950c00-0000-7000-8000-000000000001", Title: "Café & <news>",
		Slug: "release", Excerpt: `Read <script>alert("x")</script> & more.`, Author: "Ada & Grace",
		PublishedAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC),
		UpdatedAt:   time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC),
	}
}

func TestPostURLTemplateValidation(t *testing.T) {
	for _, template := range []string{
		"", "https://example.com/blog", "//example.com/{slug}", "javascript:{slug}",
		"https://{slug}.example.com/", "https://example.com/#{slug}",
		"https://user:secret@example.com/{slug}", "https://:443/{slug}",
		"https://example.com/{slug}/{token}", "https://example.com/{slug}#fragment",
		"https://example.com/%7Bslug%7D",
		"https://example.com/" + strings.Repeat("a", 2048) + "/{slug}",
	} {
		if err := discovery.ValidatePostURLTemplate(template); !errors.Is(err, discovery.ErrURLTemplate) {
			t.Errorf("template %q: error=%v, want ErrURLTemplate", template, err)
		}
	}
	for _, template := range []string{"https://example.com/blog/{slug}", "http://localhost:3000/{slug}", "https://example.com/post?slug={slug}"} {
		if err := discovery.ValidatePostURLTemplate(template); err != nil {
			t.Errorf("template %q: %v", template, err)
		}
	}
}

func TestPostURLUsesCanonicalAndEscapesPathAndQuery(t *testing.T) {
	p := post()
	p.Slug = "a/b & c"
	got, err := discovery.PostURL("https://example.com/blog/{slug}?post={slug}", p)
	if err != nil || got != "https://example.com/blog/a%2Fb%20&%20c?post=a%2Fb+%26+c" {
		t.Fatalf("escaped URL=%q error=%v", got, err)
	}
	p.CanonicalURL = "https://other.example.com/original?x=1&y=2"
	if got, err = discovery.PostURL(site().PostURLTemplate, p); err != nil || got != p.CanonicalURL {
		t.Fatalf("canonical URL=%q error=%v", got, err)
	}
	p.CanonicalURL = "javascript:alert(1)"
	p.Slug = "release"
	if got, err = discovery.PostURL(site().PostURLTemplate, p); err != nil || got != "https://product.example.com/blog/release" {
		t.Fatalf("legacy invalid canonical fallback=%q error=%v", got, err)
	}
	if got, err = discovery.PostURL("https://example.com/yazılar/{slug}", p); err != nil || got != "https://example.com/yaz%C4%B1lar/release" {
		t.Fatalf("Unicode path was not URL encoded: URL=%q error=%v", got, err)
	}
}

func TestRSSMetadataEscapingAndStableIdentity(t *testing.T) {
	p := post()
	body, err := discovery.RSS(site(), []discovery.Post{p})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		XMLName xml.Name
		Version string `xml:"version,attr"`
		Channel struct {
			Title string `xml:"title"`
			Link  string `xml:"link"`
			Build string `xml:"lastBuildDate"`
			Items []struct {
				Title       string `xml:"title"`
				Link        string `xml:"link"`
				Description string `xml:"description"`
				Creator     string `xml:"http://purl.org/dc/elements/1.1/ creator"`
				Date        string `xml:"pubDate"`
				GUID        struct {
					Value     string `xml:",chardata"`
					Permalink string `xml:"isPermaLink,attr"`
				} `xml:"guid"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.XMLName.Local != "rss" || result.Version != "2.0" || result.Channel.Title != site().Name || len(result.Channel.Items) != 1 {
		t.Fatalf("invalid RSS: %s", body)
	}
	item := result.Channel.Items[0]
	if item.Title != p.Title || item.Creator != p.Author || item.Description != html.EscapeString(p.Excerpt) {
		t.Fatalf("public metadata did not round-trip safely: %+v", item)
	}
	if item.GUID.Value != "urn:uuid:"+p.ID || item.GUID.Permalink != "false" || item.Link != "https://product.example.com/blog/release" {
		t.Fatalf("incorrect identity/URL: %+v", item)
	}
	if _, err := time.Parse(time.RFC1123Z, item.Date); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("<script>")) {
		t.Fatal("unescaped excerpt markup")
	}
	p.Slug = "renamed"
	renamed, _ := discovery.RSS(site(), []discovery.Post{p})
	if !bytes.Contains(renamed, []byte(item.GUID.Value)) {
		t.Fatal("renaming a slug changed the entry identity")
	}
}

func TestAtomRequiredMetadataAndPlainTextSummary(t *testing.T) {
	p := post()
	body, err := discovery.Atom(site(), []discovery.Post{p})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		XMLName xml.Name
		ID      string `xml:"id"`
		Updated string `xml:"updated"`
		Entries []struct {
			ID        string `xml:"id"`
			Published string `xml:"published"`
			Updated   string `xml:"updated"`
			Author    struct {
				Name string `xml:"name"`
			} `xml:"author"`
			Summary struct {
				Type string `xml:"type,attr"`
				Text string `xml:",chardata"`
			} `xml:"summary"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.XMLName.Space != "http://www.w3.org/2005/Atom" || result.ID != site().URL || result.Updated != "2026-11-20T12:00:00Z" || len(result.Entries) != 1 {
		t.Fatalf("invalid Atom: %s", body)
	}
	entry := result.Entries[0]
	if entry.ID != "urn:uuid:"+p.ID || entry.Summary.Type != "text" || entry.Summary.Text != p.Excerpt || entry.Author.Name != p.Author {
		t.Fatalf("incorrect Atom entry: %+v", entry)
	}
	if _, err := time.Parse(time.RFC3339, entry.Published); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyFeedsAreValidAndStable(t *testing.T) {
	for _, render := range []func(discovery.Site, []discovery.Post) ([]byte, error){discovery.RSS, discovery.Atom, discovery.Sitemap} {
		first, err := render(site(), nil)
		if err != nil {
			t.Fatal(err)
		}
		second, err := render(site(), nil)
		if err != nil || !bytes.Equal(first, second) {
			t.Fatalf("empty document changed: %v", err)
		}
		var root struct{ XMLName xml.Name }
		if err := xml.Unmarshal(first, &root); err != nil {
			t.Fatalf("invalid empty XML: %v", err)
		}
		if _, err := render(discovery.Site{}, nil); !errors.Is(err, discovery.ErrURLTemplate) {
			t.Fatalf("unconfigured renderer: %v", err)
		}
	}
}

func TestSitemapCanonicalHostDeduplicationAndModificationTime(t *testing.T) {
	p := post()
	p.CanonicalURL = "https://product.example.com/blog/custom?x=1&y=2"
	newer := p
	newer.UpdatedAt = p.UpdatedAt.Add(time.Hour)
	external := p
	external.CanonicalURL = "https://other.example.com/original"
	wrongScheme := p
	wrongScheme.CanonicalURL = "http://product.example.com/blog/legacy"
	body, err := discovery.Sitemap(site(), []discovery.Post{p, newer, external, wrongScheme})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		XMLName xml.Name
		URLs    []struct {
			Location string `xml:"loc"`
			Modified string `xml:"lastmod"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.XMLName.Space != "http://www.sitemaps.org/schemas/sitemap/0.9" || len(result.URLs) != 1 {
		t.Fatalf("invalid sitemap: %s", body)
	}
	if result.URLs[0].Location != p.CanonicalURL || result.URLs[0].Modified != "2026-11-20T13:00:00Z" {
		t.Fatalf("wrong canonical or lastmod: %+v", result.URLs[0])
	}
}

func TestSitemapNeverSilentlyTruncates(t *testing.T) {
	if _, err := discovery.Sitemap(site(), make([]discovery.Post, discovery.MaxSitemapPosts+1)); !errors.Is(err, discovery.ErrSitemapSize) {
		t.Fatalf("oversized sitemap error=%v", err)
	}
}
