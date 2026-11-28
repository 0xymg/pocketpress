package http

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdvancedCustomFieldsRoundTrip(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	asset := env.createMedia(t, "team.png", pngBytes(t))
	editPath := "/api/admin/v1/posts/"
	groups := "/api/admin/v1/custom-field-groups"
	entry := env.createPost(t, map[string]any{"title": "Custom types"})
	page := env.createPost(t, map[string]any{"title": "Linked page", "kind": "page"})
	definition := map[string]any{"name": "Team settings", "kind": "both", "fields": []map[string]any{
		{"key": "password", "label": "Password", "type": "password"},
		{"key": "accent", "label": "Accent", "type": "color_picker"},
		{"key": "media", "label": "Gallery", "type": "gallery"},
		{"key": "target", "label": "Page Link", "type": "page_link"},
		{"key": "sizes", "label": "Sizes", "type": "checkbox", "options": []string{"Small", "Large"}},
		{"key": "priority", "label": "Priority", "type": "range", "min": 0, "max": 10, "step": 2},
		{"key": "rows", "label": "Contacts", "type": "repeater", "fields": []map[string]any{
			{"key": "email", "label": "Email", "type": "email", "required": true},
		}},
		{"key": "layout", "label": "Layout", "type": "flexible_content", "layouts": []map[string]any{
			{"key": "featured", "label": "Featured", "fields": []map[string]any{
				{"key": "headline", "label": "Headline", "type": "text"},
				{"key": "picture", "label": "Picture", "type": "media"},
				{"key": "internal", "label": "Internal", "type": "password"},
			}},
		}},
		{"key": "notice", "label": "Notice", "type": "message", "instructions": "For editors."},
		{"key": "body", "label": "Body", "type": "wysiwyg"},
	}}
	roadmapJSON(t, env.do(t, "POST", groups, definition), 201)
	entryPath := editPath + entry["id"].(string)
	change := func(fields map[string]any, status int) {
		t.Helper()
		roadmapJSON(t, env.do(t, "PATCH", entryPath, map[string]any{"custom_fields": fields}), status)
	}
	change(map[string]any{"target": entry["id"], "sizes": []string{"Invalid"}, "priority": 3}, 400)
	change(map[string]any{"rows": []any{map[string]any{}}}, 200)
	roadmapJSON(t, env.do(t, "POST", entryPath+"/publish", nil), 400)
	change(map[string]any{
		"password": "private example",
		"accent":   "#aabbcc",
		"media":    []any{asset["id"]},
		"target":   page["id"],
		"sizes":    []string{"Small"},
		"priority": 4,
		"rows":     []any{map[string]any{"email": "editor@example.test"}},
		"layout":   []any{map[string]any{"acf_fc_layout": "featured", "headline": "Hello", "picture": asset["id"], "internal": "nested private example"}},
		"body":     map[string]string{"html": "<p><strong>Welcome</strong></p><script>hidden</script>", "json": `{"root":{"type":"root","children":[]}}`},
	}, 200)
	roadmapJSON(t, env.do(t, "POST", entryPath+"/publish", nil), 200)
	assertProjection := func(path string) {
		t.Helper()
		response := roadmapJSON(t, env.do(t, "GET", path, nil), 200)
		data := response["data"].(map[string]any)["custom_fields"].(map[string]any)
		layout := data["layout"].([]any)[0].(map[string]any)
		image := data["media"].([]any)[0].(map[string]any)
		if data["notice"] != nil || data["password"] != nil || layout["internal"] != nil ||
			layout["acf_fc_layout"] != "featured" || layout["picture"].(map[string]any)["url"] != asset["url"] ||
			image["url"] != asset["url"] || data["target"] != page["id"] ||
			!strings.Contains(data["body"].(string), "<strong>Welcome</strong>") ||
			strings.Contains(data["body"].(string), "<script>") {
			t.Fatalf("unexpected public data: %#v", data)
		}
	}
	const slug = "custom-types"
	assertProjection("/api/v1/posts/" + slug)
	token := roadmapJSON(t, env.do(t, "POST", entryPath+"/preview-token", nil), 200)["token"].(string)
	assertProjection("/api/v1/preview/posts/" + slug + "?token=" + token)
	roadmapJSON(t, env.do(t, "DELETE", "/api/admin/v1/media/"+asset["id"].(string), nil), http.StatusBadRequest)
}
