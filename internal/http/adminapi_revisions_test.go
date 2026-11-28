package http

import (
	"net/http"
	"testing"
)

func TestPostRevisionHistory(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "revisions@example.com")
	created := env.createPost(t, map[string]any{
		"title": "First title", "excerpt": "First excerpt", "content_html": "<p>First body</p>",
	})
	postID := created["id"].(string)
	postPath := "/api/admin/v1/posts/" + postID
	historyPath := postPath + "/revisions"
	response := env.doWith(t, editor, http.MethodPatch, postPath, map[string]any{
		"title": "Second title", "excerpt": "Second excerpt", "content_html": "<p>Second body</p>",
	})
	if raw, _ := readJSON(t, response); response.StatusCode != http.StatusOK {
		t.Fatalf("edit post: %d %s", response.StatusCode, raw)
	}

	response = env.doWith(t, editor, http.MethodGet, historyPath, nil)
	raw, data := readJSON(t, response)
	if response.StatusCode != http.StatusOK || response.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("list revisions: %d %s", response.StatusCode, raw)
	}
	history, ok := data["revisions"].([]any)
	if !ok || len(history) != 2 {
		t.Fatalf("expected two revisions: %s", raw)
	}
	latest := history[0].(map[string]any)
	earlier := history[1].(map[string]any)
	if latest["title"] != "Second title" || latest["editor_name"] != "Editor" || earlier["title"] != "First title" {
		t.Fatalf("wrong revision ordering or metadata: %s", raw)
	}
	if _, hasBody := latest["content_html"]; hasBody {
		t.Fatalf("revision list included document content: %s", raw)
	}
	earlierID := earlier["id"].(string)
	detailPath := historyPath + "/" + earlierID
	response = env.doWith(t, editor, http.MethodGet, detailPath, nil)
	raw, data = readJSON(t, response)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("read revision: %d %s", response.StatusCode, raw)
	}
	revision := data["revision"].(map[string]any)
	if revision["excerpt"] != "First excerpt" || revision["content_html"] != "<p>First body</p>" || revision["content_json"] != "{}" {
		t.Fatalf("wrong snapshot: %s", raw)
	}
	response = env.do(t, http.MethodGet, postPath, nil)
	raw, data = readJSON(t, response)
	if response.StatusCode != http.StatusOK || data["post"].(map[string]any)["title"] != "Second title" {
		t.Fatalf("reading history changed current post: %d %s", response.StatusCode, raw)
	}

	other := env.createPost(t, map[string]any{"title": "Another post"})
	otherHistoryPath := "/api/admin/v1/posts/" + other["id"].(string) + "/revisions"
	for _, tc := range []struct {
		client *http.Client
		path   string
		status int
	}{
		{&http.Client{}, historyPath, http.StatusUnauthorized},
		{&http.Client{}, detailPath, http.StatusUnauthorized},
		{editor, otherHistoryPath + "/" + earlierID, http.StatusNotFound},
		{editor, "/api/admin/v1/posts/missing/revisions", http.StatusNotFound},
	} {
		response := env.doWith(t, tc.client, http.MethodGet, tc.path, nil)
		raw, _ := readJSON(t, response)
		if response.StatusCode != tc.status {
			t.Fatalf("get %s = %d, want %d: %s", tc.path, response.StatusCode, tc.status, raw)
		}
	}
}
