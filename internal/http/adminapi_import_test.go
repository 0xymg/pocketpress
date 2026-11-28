package http

import (
	"net/http"
	"net/http/cookiejar"
	"testing"
)

func markdownImportBody() map[string]any {
	return map[string]any{
		"filename": "release.md", "markdown": "---\ntitle: Imported article\ncategories: [News]\ntags: [Release]\n---\n# Hello\n\nBody",
		"content_json": `{"root":{"type":"root","children":[]}}`, "content_html": "<h1>Hello</h1><p>Body</p>",
	}
}

func TestMarkdownImportAPIRequiresAuthAndAllowsEditors(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	for _, path := range []string{"/api/admin/v1/posts/import/markdown/preview", "/api/admin/v1/posts/import/markdown"} {
		resp := env.doWith(t, &http.Client{}, http.MethodPost, path, markdownImportBody())
		_, body := readJSON(t, resp)
		if resp.StatusCode != http.StatusUnauthorized || errorCode(t, body) != "unauthorized" {
			t.Fatalf("anonymous %s: %d %v", path, resp.StatusCode, body)
		}
	}
	resp := env.do(t, http.MethodPost, "/api/admin/v1/users", map[string]any{
		"name": "Editor", "email": "import-editor@example.com", "password": "editor-strong-pass", "role": "editor",
	})
	_, userBody := readJSON(t, resp)
	if resp.StatusCode != http.StatusCreated {
		t.Fatal(userBody)
	}
	userID := userBody["user"].(map[string]any)["id"]
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	resp = env.doWith(t, client, http.MethodPost, "/api/admin/v1/auth/login", map[string]any{"email": "import-editor@example.com", "password": "editor-strong-pass"})
	readJSON(t, resp)
	resp = env.doWith(t, client, http.MethodPost, "/api/admin/v1/posts/import/markdown/preview", markdownImportBody())
	_, previewBody := readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || len(previewBody["preview"].(map[string]any)["errors"].(map[string]any)) != 0 {
		t.Fatalf("editor preview: %d %v", resp.StatusCode, previewBody)
	}
	resp = env.doWith(t, client, http.MethodPost, "/api/admin/v1/posts/import/markdown", markdownImportBody())
	_, body := readJSON(t, resp)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("editor import: %d %v", resp.StatusCode, body)
	}
	p := body["post"].(map[string]any)
	if p["status"] != "draft" || p["author"].(map[string]any)["id"] != userID {
		t.Fatalf("import permissions/state=%v", p)
	}
	resp = env.do(t, http.MethodGet, "/api/v1/posts/imported-article", nil)
	readJSON(t, resp)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatal("import was published")
	}
}

func TestMarkdownImportAPISlugConflictAndInvalidInput(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	env.createPost(t, map[string]any{"title": "Imported article"})
	resp := env.do(t, http.MethodPost, "/api/admin/v1/posts/import/markdown/preview", markdownImportBody())
	_, body := readJSON(t, resp)
	if resp.StatusCode != http.StatusOK || body["preview"].(map[string]any)["errors"].(map[string]any)["slug"] == nil {
		t.Fatalf("conflict preview=%v", body)
	}
	resp = env.do(t, http.MethodPost, "/api/admin/v1/posts/import/markdown", markdownImportBody())
	_, body = readJSON(t, resp)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, body) != "validation_failed" {
		t.Fatalf("conflict import=%v", body)
	}
	bad := markdownImportBody()
	bad["markdown"] = "---\ntitle: [bad]\n---\nBody"
	resp = env.do(t, http.MethodPost, "/api/admin/v1/posts/import/markdown/preview", bad)
	_, body = readJSON(t, resp)
	if resp.StatusCode != http.StatusBadRequest || errorCode(t, body) != "validation_failed" {
		t.Fatalf("invalid frontmatter=%v", body)
	}
}
