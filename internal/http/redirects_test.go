package http

import (
	"net/http"
	"testing"
	"time"
)

func TestPublicSlugRedirectLifecycle(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	env.setPublicAPIEnabled(t, true)
	for _, kind := range []string{"post", "page"} {
		t.Run(kind, func(t *testing.T) {
			slug := func(name string) string { return kind + "-" + name }
			entry := env.createPost(t, map[string]any{"kind": kind, "title": "A title", "slug": slug("draft")})
			id := entry["id"].(string)
			edit := func(id, name string) {
				t.Helper()
				resp := env.do(t, http.MethodPatch, "/api/admin/v1/posts/"+id, map[string]any{"slug": slug(name)})
				body, _ := readJSON(t, resp)
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("rename: %d %s", resp.StatusCode, body)
				}
			}
			assertRedirect := func(collection, from, to string) {
				t.Helper()
				resp := env.doWith(t, http.DefaultClient, http.MethodGet, "/api/v1/redirects/"+collection+"/"+slug(from), nil)
				_, body := readJSON(t, resp)
				if to == "" {
					if resp.StatusCode != http.StatusNotFound || body["error"].(map[string]any)["code"] != "redirect_not_found" {
						t.Fatalf("unexpected redirect for %s: %v", from, body)
					}
					return
				}
				data, ok := body["data"].(map[string]any)
				if !ok || resp.StatusCode != http.StatusOK || data["from_slug"] != slug(from) || data["to_slug"] != slug(to) || data["status"] != float64(301) {
					t.Fatalf("redirect %s -> %s: %v", from, to, body)
				}
			}
			collection := kind + "s"
			edit(id, "one")
			env.publishPost(t, id, time.Now().Add(-time.Hour))
			edit(id, "two")
			edit(id, "three")
			assertRedirect(collection, "one", "three")
			assertRedirect(collection, "two", "three")
			assertRedirect(collection, "three", "")
			assertRedirect(collection, "draft", "")
			otherCollection := "posts"
			if collection == "posts" {
				otherCollection = "pages"
			}
			assertRedirect(otherCollection, "one", "")

			env.setPostState(t, id, "archived", nil)
			edit(id, "unreleased")
			assertRedirect(collection, "one", "")
			edit(id, "four")
			env.publishPost(t, id, time.Now().Add(-time.Hour))
			assertRedirect(collection, "one", "four")
			assertRedirect(collection, "three", "four")
			assertRedirect(collection, "unreleased", "")

			reusedID := env.createPost(t, map[string]any{"kind": kind, "title": "Second title", "slug": slug("one")})["id"].(string)
			assertRedirect(collection, "one", "four")
			env.publishPost(t, reusedID, time.Now().Add(-time.Hour))
			assertRedirect(collection, "one", "")
			edit(reusedID, "five")
			assertRedirect(collection, "one", "five")
			// A future publication cannot be discovered through an older alias.
			env.publishPost(t, reusedID, time.Now().Add(time.Hour))
			assertRedirect(collection, "one", "")
			env.publishPost(t, reusedID, time.Now().Add(-time.Hour))
			assertRedirect(collection, "one", "five")
			resp := env.do(t, http.MethodDelete, "/api/admin/v1/posts/"+reusedID, nil)
			resp.Body.Close()
			if resp.StatusCode >= 300 {
				t.Fatalf("delete status: %d", resp.StatusCode)
			}
			assertRedirect(collection, "one", "")
			assertRedirect(collection, "two", "four")
		})
	}
	env.setPublicAPIEnabled(t, false)
	resp := env.do(t, http.MethodGet, "/api/v1/redirects/pages/page-two", nil)
	_, body := readJSON(t, resp)
	if resp.StatusCode != http.StatusNotFound || body["error"].(map[string]any)["code"] != "api_disabled" {
		t.Fatalf("disabled lookup: %v", body)
	}
}
