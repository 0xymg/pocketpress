package http

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestFullTextSearchPublicVisibilityAndFilters(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	cat := env.createCategory(t, "News")
	tag := env.createTag(t, "Release")
	makePost := func(title, status string, publishedAt *time.Time, tagged bool) {
		t.Helper()
		body := map[string]any{"title": title, "excerpt": "Café update", "content_html": "<p>Unique submarine launch</p>"}
		if tagged {
			body["categories"] = []string{cat}
			body["tags"] = []string{tag}
		}
		p := env.createPost(t, body)
		env.setPostState(t, p["id"].(string), status, publishedAt)
	}
	now := time.Now()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	makePost("Public review", store.PostStatusPublished, &past, true)
	makePost("Public untagged", store.PostStatusPublished, &past, false)
	makePost("Private draft", store.PostStatusDraft, &past, true)
	makePost("Archived", store.PostStatusArchived, &past, true)
	makePost("Scheduled", store.PostStatusScheduled, &past, true)
	makePost("Future", store.PostStatusPublished, &future, true)

	query := "?search=" + url.QueryEscape("cafe subma")
	for _, path := range []string{"/api/v1/posts", "/api/v1/categories/news/posts", "/api/v1/tags/release/posts"} {
		resp := env.doWith(t, &http.Client{}, http.MethodGet, path+query+"&per_page=1&sort=title", nil)
		_, body := readJSON(t, resp)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status=%d cache=%q body=%v", path, resp.StatusCode, resp.Header.Get("Cache-Control"), body)
		}
		wantTotal := float64(1)
		if path == "/api/v1/posts" {
			wantTotal = 2
		}
		items := dataArr(t, body)
		if len(items) != 1 || items[0].(map[string]any)["slug"] != "public-review" || metaObj(t, body)["total_items"] != wantTotal {
			t.Fatalf("%s unexpected visibility or pagination: %v", path, body)
		}
	}
	resp := env.do(t, http.MethodGet, "/api/admin/v1/posts"+query+"&status=draft", nil)
	_, body := readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || metaObj(t, body)["total_items"] != float64(1) ||
		body["posts"].([]any)[0].(map[string]any)["slug"] != "private-draft" {
		t.Fatalf("draft search status=%d body=%v", resp.StatusCode, body)
	}
}
