package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestStandalonePagesAreListedAndPublishedSeparately(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	env.setPublicAPIEnabled(t, true)

	post := env.createPost(t, map[string]any{"title": "Blog entry", "slug": "blog"})
	page := env.createPost(t, map[string]any{
		"kind": "page", "title": "About us", "slug": "about",
		"content_html": `<img src="/sample.png" width="320" style="display: block; margin-left: auto; margin-right: 0px; max-width: 100%; height: auto; position: fixed;">`,
	})
	if page["kind"] != "page" || page["status"] != "draft" {
		t.Fatalf("expected page draft, got %#v", page)
	}

	request := func(method, path string, want int) map[string]any {
		t.Helper()
		resp := env.do(t, method, path, nil)
		raw, data := readJSON(t, resp)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
		}
		return data
	}
	checkList := func(path, key string, id any) {
		t.Helper()
		data := request(http.MethodGet, path, http.StatusOK)
		rows, ok := data[key].([]any)
		if !ok || len(rows) != 1 || rows[0].(map[string]any)["id"] != id {
			t.Fatalf("%s: expected only %v, got %#v", path, id, data)
		}
	}

	adminPath := "/api/admin/v1/posts"
	checkList(adminPath, "posts", post["id"])
	checkList(adminPath+"?kind=page&search=about", "posts", page["id"])
	request(http.MethodGet, "/api/v1/pages/about", http.StatusNotFound)
	request(http.MethodPost, adminPath+"/"+post["id"].(string)+"/publish", http.StatusOK)
	request(http.MethodPost, adminPath+"/"+page["id"].(string)+"/publish", http.StatusOK)

	checkList("/api/v1/posts", "data", post["id"])
	checkList("/api/v1/pages", "data", page["id"])
	request(http.MethodGet, "/api/v1/posts/about", http.StatusNotFound)
	request(http.MethodGet, "/api/v1/pages/blog", http.StatusNotFound)
	published := request(http.MethodGet, "/api/v1/pages/about", http.StatusOK)["data"].(map[string]any)
	html := published["content_html"].(string)
	for _, expected := range []string{`width="320"`, "display: block", "margin-left: auto", "margin-right: 0px", "max-width: 100%", "height: auto"} {
		if !strings.Contains(html, expected) {
			t.Fatalf("expected %q in published HTML: %s", expected, html)
		}
	}
	if strings.Contains(html, "position") {
		t.Fatalf("unexpected positioning style in published HTML: %s", html)
	}

	copy := request(http.MethodPost, adminPath+"/"+page["id"].(string)+"/duplicate", http.StatusCreated)["post"].(map[string]any)
	if copy["kind"] != "page" || copy["status"] != "draft" {
		t.Fatalf("expected duplicated page draft, got %#v", copy)
	}
}
