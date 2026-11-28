package http

import (
	"encoding/xml"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/store"
)

func TestDiscoveryAvailabilityConfigurationAndPublicVisibility(t *testing.T) {
	env := newTestEnv(t, false)
	paths := []string{"/api/v1/feed.xml", "/api/v1/atom.xml", "/api/v1/sitemap.xml"}
	for _, path := range paths {
		resp := env.do(t, http.MethodGet, path, nil)
		_, body := readJSON(t, resp)
		if resp.StatusCode != http.StatusNotFound || errorCode(t, body) != "api_disabled" {
			t.Fatalf("before setup %s: %d %v", path, resp.StatusCode, body)
		}
	}
	env.setup(t)
	for _, path := range paths[:2] {
		resp := env.do(t, http.MethodGet, path, nil)
		_, body := readJSON(t, resp)
		if resp.StatusCode != http.StatusConflict || errorCode(t, body) != "post_url_template_required" {
			t.Fatalf("unconfigured %s: %d %v", path, resp.StatusCode, body)
		}
	}
	resp := env.do(t, http.MethodPatch, "/api/admin/v1/settings", map[string]any{
		"post_url_template": "https://product.example.com/blog/{slug}",
	})
	_, settings := readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || settings["settings"].(map[string]any)["post_url_template"] != "https://product.example.com/blog/{slug}" {
		t.Fatalf("configure template: %d %v", resp.StatusCode, settings)
	}
	now := time.Now().UTC()
	for _, tc := range []struct {
		slug        string
		status      string
		publishedAt *time.Time
	}{
		{"live", store.PostStatusPublished, timePtr(now.Add(-time.Hour))},
		{"draft-secret", store.PostStatusDraft, timePtr(now.Add(-time.Hour))},
		{"archived-secret", store.PostStatusArchived, timePtr(now.Add(-time.Hour))},
		{"scheduled-secret", store.PostStatusScheduled, timePtr(now.Add(-time.Hour))},
		{"future-secret", store.PostStatusPublished, timePtr(now.Add(time.Hour))},
		{"undated-secret", store.PostStatusPublished, nil},
	} {
		p := env.createPost(t, map[string]any{"title": tc.slug, "slug": tc.slug})
		env.setPostState(t, p["id"].(string), tc.status, tc.publishedAt)
	}
	for i, path := range paths {
		resp := env.doWith(t, &http.Client{}, http.MethodGet, path, nil)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status=%d error=%v body=%s", path, resp.StatusCode, err, body)
		}
		wantType := []string{"application/rss+xml", "application/atom+xml", "application/xml"}[i]
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), wantType) || !strings.Contains(string(body), "https://product.example.com/blog/live") {
			t.Fatalf("%s: incorrect XML type/URL: %s", path, body)
		}
		if strings.Contains(string(body), "secret") || strings.Contains(string(body), "owner@example.com") {
			t.Fatalf("%s exposed non-public metadata: %s", path, body)
		}
		var root struct{ XMLName xml.Name }
		if err := xml.Unmarshal(body, &root); err != nil {
			t.Fatal(err)
		}
	}
	env.setPublicAPIEnabled(t, false)
	for _, path := range paths {
		resp := env.do(t, http.MethodGet, path, nil)
		_, body := readJSON(t, resp)
		if resp.StatusCode != http.StatusNotFound || errorCode(t, body) != "api_disabled" {
			t.Fatalf("disabled %s: %d %v", path, resp.StatusCode, body)
		}
	}
	env.setPublicAPIEnabled(t, true)
	resp = env.do(t, http.MethodPatch, "/api/admin/v1/settings", map[string]any{"post_url_template": nil})
	_, settings = readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || settings["settings"].(map[string]any)["post_url_template"] != nil {
		t.Fatal("clearing the template failed")
	}
}

func TestFeedLimitAndSitemapCompleteness(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	resp := env.do(t, http.MethodPatch, "/api/admin/v1/settings", map[string]any{"post_url_template": "https://product.example.com/blog/{slug}"})
	readJSON(t, resp)
	for i, slug := range []string{"oldest", "middle", "newest"} {
		p := env.createPost(t, map[string]any{"title": slug, "slug": slug})
		env.publishPost(t, p["id"].(string), time.Now().UTC().Add(time.Duration(i-4)*time.Hour))
	}
	for _, path := range []string{"/api/v1/feed.xml?limit=1", "/api/v1/atom.xml?limit=1", "/api/v1/sitemap.xml?limit=1"} {
		resp := env.do(t, http.MethodGet, path, nil)
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "/blog/newest") {
			t.Fatalf("%s: status=%d error=%v body=%s", path, resp.StatusCode, err, body)
		}
		wantOlder := strings.Contains(path, "sitemap")
		if strings.Contains(string(body), "/blog/oldest") != wantOlder || strings.Contains(string(body), "/blog/middle") != wantOlder {
			t.Fatalf("%s incorrectly limited results: %s", path, body)
		}
	}
}

func TestNoIndexOnPublishedEntries(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	const admin = "/api/admin/v1"
	const public = "/api/v1"
	roadmapJSON(t, env.do(t, http.MethodPatch, admin+"/settings", map[string]any{
		"post_url_template": "https://product.example.com/blog/{slug}",
		"page_url_template": "https://product.example.com/{slug}",
	}), 200)
	post := env.createPost(t, map[string]any{"title": "Campaign announcement", "slug": "campaign"})
	page := env.createPost(t, map[string]any{"kind": "page", "title": "Confirmation", "slug": "confirmation", "seo_noindex": true})
	for _, entry := range []map[string]any{post, page} {
		env.publishPost(t, entry["id"].(string), time.Now().Add(-time.Minute))
	}

	checkXML := func(path string, checks map[string]bool) {
		t.Helper()
		resp := env.do(t, http.MethodGet, public+path, nil)
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: status=%d error=%v body=%s", path, resp.StatusCode, err, b)
		}
		for url, want := range checks {
			if strings.Contains(string(b), url) != want {
				t.Fatalf("%s contains %q, want %t: %s", path, url, want, b)
			}
		}
	}
	checkSEO := func(path string, noindex bool) {
		t.Helper()
		data := dataObj(t, roadmapJSON(t, env.do(t, http.MethodGet, path, nil), 200))
		noIndexValue := data["seo"].(map[string]any)["noindex"]
		if (noindex && noIndexValue != true) || (!noindex && noIndexValue != nil) {
			t.Fatalf("seo.noindex = %v, want enabled %t", noIndexValue, noindex)
		}
	}

	checkSEO(public+"/pages/confirmation", true)
	checkXML("/sitemap.xml", map[string]bool{"/blog/campaign": true, "/confirmation": false})

	draft := admin + "/posts/" + post["id"].(string) + "/working-draft"
	out := roadmapJSON(t, env.do(t, http.MethodPatch, draft, map[string]any{"seo_noindex": true}), 200)
	if out["post"].(map[string]any)["seo_noindex"] != true {
		t.Fatalf("working draft has no noindex flag: %v", out)
	}
	preview := roadmapJSON(t, env.do(t, http.MethodPost, draft+"/preview-token", nil), 200)
	checkSEO(preview["preview_api_path"].(string), true)
	checkSEO(public+"/posts/campaign", false)
	checkXML("/sitemap.xml", map[string]bool{"/blog/campaign": true})

	roadmapJSON(t, env.do(t, http.MethodPost, draft+"/publish", nil), 200)
	checkSEO(public+"/posts/campaign", true)
	checkXML("/sitemap.xml", map[string]bool{"/blog/campaign": false, "/confirmation": false})
	checkXML("/feed.xml", map[string]bool{"/blog/campaign": true})

	roadmapJSON(t, env.do(t, http.MethodPatch, draft, map[string]any{"seo_noindex": false}), 200)
	roadmapJSON(t, env.do(t, http.MethodPost, draft+"/publish", nil), 200)
	checkSEO(public+"/posts/campaign", false)
	checkXML("/sitemap.xml", map[string]bool{"/blog/campaign": true, "/confirmation": false})
}
