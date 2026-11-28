package http

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/mcp"
	"github.com/pocketpress/pocketpress/internal/store"
)

func roadmapJSON(t *testing.T, response *http.Response, want int) map[string]any {
	t.Helper()
	raw, data := readJSON(t, response)
	if response.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d: %s", response.Request.Method, response.Request.URL.Path, response.StatusCode, want, raw)
	}
	return data
}

func TestPagePreviewSitemapAndEvents(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	roadmapJSON(t, env.do(t, "PATCH", "/api/admin/v1/settings", map[string]any{
		"post_url_template": "https://example.com/blog/{slug}", "page_url_template": "https://example.com/{slug}",
		"preview_url_template": "https://example.com/preview/{collection}/{slug}?token={token}",
	}), 200)
	webhookID, _ := env.createWebhookViaAPI(t, map[string]any{
		"name": "Pages", "url": "https://example.com/hooks",
		"events": []string{"page.published", "page.updated", "page.unpublished", "page.deleted"},
	})
	p := env.createPost(t, map[string]any{"kind": "page", "title": "Page draft", "content_html": "<p>Hidden</p>"})
	id := p["id"].(string)
	admin := "/api/admin/v1/posts/" + id
	public := "/api/v1/pages/page-draft"
	preview := roadmapJSON(t, env.do(t, "POST", admin+"/preview-token", nil), 200)
	if !strings.Contains(preview["preview_url"].(string), "/preview/pages/page-draft?") {
		t.Fatalf("preview template: %#v", preview)
	}
	route := "/api/v1/preview/pages/page-draft"
	missing := env.do(t, "GET", route, nil)
	if missing.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("missing token response must not be cached")
	}
	roadmapJSON(t, missing, 401)
	data := roadmapJSON(t, env.do(t, "GET", route+"?token="+url.QueryEscape(preview["token"].(string)), nil), 200)
	if data["data"].(map[string]any)["content_html"] != "<p>Hidden</p>" {
		t.Fatal("could not preview the page")
	}
	roadmapJSON(t, env.do(t, "GET", public, nil), 404)
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
	xmlHas := func(path, fragment string, want bool) {
		t.Helper()
		resp := env.do(t, "GET", path, nil)
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || strings.Contains(string(body), fragment) != want {
			t.Fatalf("get %s: status %d, %s, %v", path, resp.StatusCode, body, err)
		}
	}
	xmlHas("/api/v1/sitemap.xml", "https://example.com/page-draft", true)
	xmlHas("/api/v1/feed.xml", "Page draft", false)
	roadmapJSON(t, env.do(t, "PATCH", admin, map[string]any{"slug": "our-page"}), 200)
	roadmapJSON(t, env.do(t, "POST", admin+"/unpublish", nil), 200)
	roadmapJSON(t, env.do(t, "GET", "/api/v1/pages/our-page", nil), 404)
	xmlHas("/api/v1/sitemap.xml", "https://example.com/our-page", false)
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
	roadmapJSON(t, env.do(t, "DELETE", admin, nil), 204)

	deliveries, err := store.ListDeliveriesForWebhook(t.Context(), env.db, webhookID, 20, 0)
	if err != nil || len(deliveries) != 5 {
		t.Fatalf("expected all five page lifecycle events: %v, %v", deliveries, err)
	}
	var updated bool
	for _, delivery := range deliveries {
		if delivery.Event == "page.updated" {
			updated = strings.Contains(delivery.Payload, `"page":{"id":`) &&
				strings.Contains(delivery.Payload, `"previous_slug":"page-draft"`)
		}
	}
	if !updated {
		t.Fatal("page rename did not supply the old slug for invalidation")
	}
}

func TestCustomFieldEditorLifecycle(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "field-editor@example.com")
	group := map[string]any{"name": "Hero", "kind": "page", "fields": []map[string]any{
		{"key": "headline", "label": "Headline", "type": "text", "required": true},
		{"key": "show_cta", "label": "Show CTA", "type": "boolean", "default": false},
		{"key": "hero_image", "label": "Hero image", "type": "media"},
		{"key": "serial", "label": "Serial number", "type": "number"},
	}}
	groups := "/api/admin/v1/custom-field-groups"
	roadmapJSON(t, env.doWith(t, editor, "POST", groups, group), 403)
	roadmapJSON(t, env.do(t, "POST", groups, group), 201)
	roadmapJSON(t, env.doWith(t, editor, "GET", groups+"?kind=page", nil), 200)
	p := env.createPost(t, map[string]any{"kind": "page", "title": "Landing page"})
	admin := "/api/admin/v1/posts/" + p["id"].(string)
	roadmapJSON(t, env.doWith(t, editor, "POST", admin+"/publish", nil), 400)
	roadmapJSON(t, env.doWith(t, editor, "PATCH", admin, map[string]any{"custom_fields": map[string]any{"headline": 3}}), 400)
	media := env.createMedia(t, "hero.png", pngBytes(t))
	fields := map[string]any{"headline": "Built for teams", "hero_image": media["id"], "serial": json.Number("9007199254740993")}
	roadmapJSON(t, env.doWith(t, editor, "PATCH", admin, map[string]any{"custom_fields": fields}), 200)
	roadmapJSON(t, env.doWith(t, editor, "POST", admin+"/publish", nil), 200)
	publicPath := "/api/v1/pages/landing-page"
	pub := roadmapJSON(t, env.do(t, "GET", publicPath, nil), 200)["data"].(map[string]any)
	values := pub["custom_fields"].(map[string]any)
	if values["headline"] != "Built for teams" || values["show_cta"] != false ||
		values["hero_image"].(map[string]any)["url"] != media["url"] {
		t.Fatalf("invalid typed values: %v", values)
	}
	// Read the raw number so a frontend using arbitrary precision gets the stored value.
	raw := env.do(t, "GET", publicPath, nil)
	defer raw.Body.Close()
	var result struct {
		Data struct {
			CustomFields map[string]json.RawMessage `json:"custom_fields"`
		} `json:"data"`
	}
	if err := json.NewDecoder(raw.Body).Decode(&result); err != nil || string(result.Data.CustomFields["serial"]) != "9007199254740993" {
		t.Fatalf("public custom number %s, error %v", result.Data.CustomFields["serial"], err)
	}
	roadmapJSON(t, env.do(t, "DELETE", "/api/admin/v1/media/"+media["id"].(string), nil), 400)
	history := roadmapJSON(t, env.do(t, "GET", admin+"/revisions", nil), 200)["revisions"].([]any)
	if len(history) != 2 {
		t.Fatalf("expected custom-field edit to create a revision: %v", history)
	}
}

func TestSharedCustomFieldGroup(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	const groups = "/api/admin/v1/custom-field-groups"
	group := func(kind, key string) map[string]any {
		return map[string]any{"name": key, "kind": kind, "fields": []map[string]any{
			{"key": key, "label": "CTA", "type": "text", "required": true},
		}}
	}
	roadmapJSON(t, env.do(t, "POST", groups, group("page", "page_only")), 201)
	roadmapJSON(t, env.do(t, "POST", groups, group("post", "page_only")), 201)
	roadmapJSON(t, env.do(t, "POST", groups, group("both", "page_only")), 400)
	postGroup := roadmapJSON(t, env.do(t, "POST", groups, group("post", "cta")), 201)["group"].(map[string]any)
	shared := groups + "/" + postGroup["id"].(string)
	roadmapJSON(t, env.do(t, "PUT", shared, group("both", "cta")), 200)
	roadmapJSON(t, env.do(t, "PUT", shared, group("post", "cta")), 400)
	for _, kind := range []string{"post", "page"} {
		listed := roadmapJSON(t, env.do(t, "GET", groups+"?kind="+kind, nil), 200)["groups"].([]any)
		if len(listed) != 2 || listed[0].(map[string]any)["kind"] != "both" ||
			listed[0].(map[string]any)["id"] != postGroup["id"] {
			t.Fatalf("%s definitions: %v", kind, listed)
		}
		post := env.createPost(t, map[string]any{"kind": kind, "title": "Shared " + kind})
		path := "/api/admin/v1/posts/" + post["id"].(string)
		roadmapJSON(t, env.do(t, "POST", path+"/publish", nil), 400)
		values := map[string]any{"cta": kind + " action", "page_only": "Required value"}
		roadmapJSON(t, env.do(t, "PATCH", path, map[string]any{"custom_fields": values}), 200)
		roadmapJSON(t, env.do(t, "POST", path+"/publish", nil), 200)
	}
	for _, kind := range []string{"post", "page"} {
		path := "/api/v1/" + kind + "s/shared-" + kind
		data := roadmapJSON(t, env.do(t, "GET", path, nil), 200)["data"].(map[string]any)
		if values := data["custom_fields"].(map[string]any); values["cta"] != kind+" action" {
			t.Fatalf("%s values: %v", kind, values)
		}
	}
}

func TestScopedAgentAndMCPWorkflow(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	keys := "/api/admin/v1/agent-keys"
	editor := env.newEditorClient(t, "agent-editor@example.com")
	roadmapJSON(t, env.doWith(t, editor, "POST", keys, map[string]any{"name": "Agent"}), 403)
	k := roadmapJSON(t, env.do(t, "POST", keys, map[string]any{"name": "Editorial agent"}), 201)
	token := k["token"].(string)
	keyID := k["key"].(map[string]any)["id"].(string)
	listed := roadmapJSON(t, env.do(t, "GET", keys, nil), 200)
	serialized, _ := json.Marshal(listed)
	if strings.Contains(string(serialized), token) {
		t.Fatal("key was exposed by the list endpoint")
	}
	api := func(key, method, path string, body map[string]any, want int) map[string]any {
		t.Helper()
		var input io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			input = bytes.NewReader(raw)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, env.srv.URL+"/api/agent/v1"+path, input)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := env.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return roadmapJSON(t, resp, want)
	}
	api("", "GET", "/content", nil, 401)
	media := env.createMedia(t, "agent.png", pngBytes(t))
	rpc := func(input string) []map[string]any {
		t.Helper()
		var output bytes.Buffer
		if err := mcp.Serve(t.Context(), strings.NewReader(input), &output, env.srv.URL, token, "test"); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(output.String()), "\n")
		results := make([]map[string]any, len(lines))
		for i, line := range lines {
			if err := json.Unmarshal([]byte(line), &results[i]); err != nil {
				t.Fatalf("bad MCP message: %s (%v)", line, err)
			}
		}
		return results
	}
	const init = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"
	createArgs, _ := json.Marshal(map[string]any{"kind": "page", "title": "Agent draft", "content_html": "<p>Draft copy</p>", "cover_image": media["id"]})
	out := rpc(init + `{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"create_draft","arguments":{"data":` + string(createArgs) + `}}}` + "\n")
	if len(out) != 3 {
		t.Fatalf("expected 3 MCP replies, got %#v", out)
	}
	discover, _ := json.Marshal(out[1])
	if !strings.Contains(string(discover), "create_draft") || strings.Contains(string(discover), "publish_content") {
		t.Fatalf("tool list did not match scopes: %s", discover)
	}
	p := out[2]["result"].(map[string]any)["structuredContent"].(map[string]any)["post"].(map[string]any)
	id := p["id"].(string)
	if p["kind"] != "page" || p["status"] != "draft" || p["cover_image"].(map[string]any)["id"] != media["id"] {
		t.Fatalf("MCP draft did not preserve metadata: %v", p)
	}
	api(token, "PATCH", "/content/"+id, map[string]any{"content_html": "<p>Revised draft</p>"}, 200)
	api(token, "POST", "/content/"+id+"/publish", nil, 403)
	preview := api(token, "POST", "/content/"+id+"/preview", nil, 200)
	roadmapJSON(t, env.do(t, "GET", preview["preview_api_path"].(string), nil), 200)
	publisher := roadmapJSON(t, env.do(t, "POST", keys, map[string]any{
		"name": "Publisher", "scopes": []string{"content:publish"},
	}), 201)["token"].(string)
	api(publisher, "POST", "/content/"+id+"/publish", nil, 200)
	api(token, "PATCH", "/content/"+id, map[string]any{"title": "Forbidden live edit"}, 403)
	activity := roadmapJSON(t, env.doWith(t, editor, "GET", "/api/admin/v1/posts/"+id+"/agent-activity", nil), 200)["activity"].([]any)
	if len(activity) != 3 || activity[0].(map[string]any)["agent_name"] != "Publisher" {
		t.Fatalf("missing audit history: %v", activity)
	}
	roadmapJSON(t, env.do(t, "DELETE", keys+"/"+keyID, nil), 204)
	api(token, "GET", "/capabilities", nil, 401)
}
