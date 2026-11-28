package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicFormEmbeds(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	def := sampleFormDefinition()
	def["name"] = "Public <Contact> & team"
	fi := roadmapJSON(t, env.do(t, "POST", formAdminPath, def), 201)["form"].(map[string]any)
	form := formAdminPath + "/" + fi["id"].(string)
	roadmapJSON(t, env.do(t, "POST", form+"/publish", nil), 200)
	def["name"] = "Unpublished name"
	roadmapJSON(t, env.do(t, "PUT", form, def), 200)
	// Only the explicit CMS base determines where the generated iframe points.
	cms := httptest.NewServer(NewRouter(Config{DB: env.db, Logger: discardLogger(), PublicURL: "https://cms.example.test/blog-admin"}))
	defer cms.Close()
	get := func(server, path, etag string) (string, string, int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Forwarded-Host", "untrusted.example")
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, m := readJSON(t, resp)
		if resp.StatusCode != 200 {
			return "", resp.Header.Get("ETag"), resp.StatusCode
		}
		return m["data"].(map[string]any)["content_html"].(string), resp.Header.Get("ETag"), resp.StatusCode
	}
	const shortcode = `[form slug="contact"]`
	const text = `<p>Before</p><p><span>[form slug=&quot;contact&quot;]</span></p><pre><code>[form slug="contact"]</code></pre><p>After</p><iframe src="https://arbitrary.example"></iframe>`
	for _, kind := range []string{"post", "page"} {
		id := env.createPost(t, map[string]any{"kind": kind, "title": kind, "slug": kind, "content_html": text})["id"].(string)
		admin := "/api/admin/v1/posts/" + id
		stored := roadmapJSON(t, env.do(t, "GET", admin, nil), 200)["post"].(map[string]any)["content_html"].(string)
		if strings.Contains(stored, "<iframe") || !strings.Contains(stored, "[form slug=") {
			t.Fatalf("unexpected saved source %s", stored)
		}
		token := roadmapJSON(t, env.do(t, "POST", admin+"/preview-token", nil), 200)
		previewPath := "/api/v1/preview/" + kind + "s/" + kind + "?token=" + token["token"].(string)
		local, _, status := get(env.srv.URL, previewPath, "")
		if status != 200 || !strings.Contains(local, `src="/f/contact"`) || strings.Count(local, "<iframe") != 1 {
			t.Fatalf("preview: %d %s", status, local)
		}
		env.setPublicAPIEnabled(t, false)
		hidden, _, _ := get(env.srv.URL, previewPath, "")
		if strings.Contains(hidden, "<iframe") || strings.Contains(hidden, "Public &lt;Contact") {
			t.Fatalf("disabled public form exposed: %s", hidden)
		}
		env.setPublicAPIEnabled(t, true)
		roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
		path := "/api/v1/" + kind + "s/" + kind
		html, tag, status := get(cms.URL, path, "")
		if status != 200 || strings.Count(html, "<iframe") != 1 || !strings.Contains(html, `src="https://cms.example.test/blog-admin/f/contact"`) ||
			!strings.Contains(html, `title="Public &lt;Contact&gt; &amp; team"`) || strings.Contains(html, "Unpublished") || strings.Contains(html, "arbitrary.example") || strings.Contains(html, "untrusted.example") {
			t.Fatalf("public %s = %d %s", kind, status, html)
		}
		copyPath := admin + "/working-draft"
		edited := roadmapJSON(t, env.do(t, "PATCH", copyPath, map[string]string{"content_html": "<p>Working copy</p>" + shortcode}), 200)
		if !strings.Contains(edited["post"].(map[string]any)["content_html"].(string), "[form slug=") {
			t.Fatal("working copy lost its editable shortcode")
		}
		copyToken := roadmapJSON(t, env.do(t, "POST", copyPath+"/preview-token", nil), 200)
		preview, _, status := get(env.srv.URL, copyToken["preview_api_path"].(string), "")
		if status != 200 || !strings.Contains(preview, `src="/f/contact"`) || !strings.Contains(preview, "Working copy") {
			t.Fatalf("working copy preview: %d %s", status, preview)
		}
		if _, _, status := get(cms.URL, path, tag); status != 304 {
			t.Fatalf("expected conditional response, got %d", status)
		}
		resp := env.do(t, "GET", "/api/v1/"+kind+"s", nil)
		if resp.Header.Get("Cache-Control") != "public, max-age=0, must-revalidate" {
			t.Fatalf("embedded list cache: %s", resp.Header.Get("Cache-Control"))
		}
		rows := roadmapJSON(t, resp, 200)["data"].([]any)
		if !strings.Contains(rows[0].(map[string]any)["content_html"].(string), `src="/f/contact"`) {
			t.Fatal("list did not expand shortcode")
		}
	}
	imported := markdownImportBody()
	imported["markdown"] = "---\ntitle: Imported form\n---\n" + shortcode
	imported["content_html"] = "<p>" + shortcode + "</p>"
	post := roadmapJSON(t, env.do(t, "POST", "/api/admin/v1/posts/import/markdown", imported), 201)["post"].(map[string]any)
	roadmapJSON(t, env.do(t, "POST", "/api/admin/v1/posts/"+post["id"].(string)+"/publish", nil), 200)
	body, _, status := get(cms.URL, "/api/v1/posts/imported-form", "")
	if status != 200 || !strings.Contains(body, `src="https://cms.example.test/blog-admin/f/contact"`) {
		t.Fatalf("imported form shortcode was not rendered: %d %s", status, body)
	}

	path := "/api/v1/pages/page"
	_, liveTag, _ := get(cms.URL, path, "")
	roadmapJSON(t, env.do(t, "POST", form+"/publish", nil), 200)
	html, newTag, status := get(cms.URL, path, liveTag)
	if status != 200 || liveTag == newTag || !strings.Contains(html, `title="Unpublished name"`) {
		t.Fatalf("republishing not reflected: %d %s", status, html)
	}
	roadmapJSON(t, env.do(t, "POST", form+"/unpublish", nil), 200)
	html, _, status = get(cms.URL, path, newTag)
	if status != 200 || strings.Contains(html, "<iframe") || !strings.Contains(html, "<pre><code>") {
		t.Fatalf("unpublish: %d %s", status, html)
	}
	roadmapJSON(t, env.do(t, "DELETE", form, nil), 204)
	html, _, _ = get(cms.URL, path, "")
	if strings.Contains(html, "<iframe") {
		t.Fatal("deleted form was embedded")
	}
}
