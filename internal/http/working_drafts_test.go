package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/mcp"
)

func TestWorkingDraftHTTP(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	id := env.createPost(t, map[string]any{"kind": "page", "title": "Original landing", "slug": "home"})["id"].(string)
	post := "/api/admin/v1/posts/" + id
	copyPath := post + "/working-draft"
	roadmapJSON(t, env.do(t, "POST", post+"/publish", nil), 200)
	roadmapJSON(t, env.do(t, "PATCH", post, map[string]string{"expected_status": "draft", "title": "Stale draft editor"}), 412)
	roadmapJSON(t, env.do(t, "GET", copyPath, nil), 404)
	update := func(method, path string, body any, header, value string, want int) map[string]any {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, env.srv.URL+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(header, value)
		resp, err := env.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return roadmapJSON(t, resp, want)
	}
	change := map[string]any{"title": "Redesigned landing", "slug": "new-home"}
	first := update("PATCH", copyPath, change, "If-None-Match", "*", 200)
	if first["post"].(map[string]any)["title"] != "Redesigned landing" {
		t.Fatalf("incorrect working copy: %v", first)
	}
	update("PATCH", copyPath, change, "If-None-Match", "*", 412)
	roadmapJSON(t, env.do(t, "GET", "/api/v1/pages/new-home", nil), 404)
	if title := roadmapJSON(t, env.do(t, "GET", "/api/v1/pages/home", nil), 200)["data"].(map[string]any)["title"]; title != "Original landing" {
		t.Fatalf("live content changed: %s", title)
	}
	token := roadmapJSON(t, env.do(t, "POST", copyPath+"/preview-token", nil), 200)
	previewPath := token["preview_api_path"].(string)
	resp := env.do(t, "GET", previewPath, nil)
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("working preview was cacheable")
	}
	if title := roadmapJSON(t, resp, 200)["data"].(map[string]any)["title"]; title != "Redesigned landing" {
		t.Fatalf("wrong preview: %s", title)
	}
	roadmapJSON(t, env.do(t, "GET", strings.Replace(previewPath, "/pages/", "/posts/", 1), nil), 404)
	roadmapJSON(t, env.do(t, "GET", strings.Replace(previewPath, "/new-home?", "/home?", 1), nil), 404)
	stale := `"` + first["working_draft"].(map[string]any)["updated_at"].(string) + `"`
	scheduled := update("POST", copyPath+"/schedule", map[string]any{"scheduled_for": time.Now().Add(time.Hour).UTC()}, "If-Match", stale, 200)
	if scheduled["working_draft"].(map[string]any)["scheduled_for"] == nil {
		t.Fatal("missing scheduled time")
	}
	update("DELETE", copyPath, nil, "If-Match", stale, 412)
	update("POST", copyPath+"/publish", nil, "If-Match", stale, 412)
	roadmapJSON(t, env.do(t, "DELETE", copyPath, nil), 204)
	roadmapJSON(t, env.do(t, "GET", previewPath, nil), 404)
	update("PATCH", copyPath, change, "If-None-Match", "*", 200)
	roadmapJSON(t, env.do(t, "GET", previewPath, nil), 401)
	roadmapJSON(t, env.do(t, "POST", copyPath+"/publish", nil), 200)
	roadmapJSON(t, env.do(t, "GET", copyPath, nil), 404)
	if title := roadmapJSON(t, env.do(t, "GET", "/api/v1/pages/new-home", nil), 200)["data"].(map[string]any)["title"]; title != "Redesigned landing" {
		t.Fatalf("promotion failed: %s", title)
	}
}

func TestDraftOnlyMCPWorkingCopy(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	id := env.makePost(t, "Public title", "public-title", "published")
	key := roadmapJSON(t, env.do(t, "POST", "/api/admin/v1/agent-keys", map[string]any{"name": "Copy editor"}), 201)["token"].(string)
	var rpc strings.Builder
	rpc.WriteString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	call := func(name string, args map[string]any) {
		t.Helper()
		line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		if err != nil {
			t.Fatal(err)
		}
		rpc.Write(line)
		rpc.WriteByte('\n')
	}
	args := map[string]any{"id": id, "data": map[string]any{"title": "Suggested title"}, "expected_updated_at": ""}
	call("save_working_draft", args)
	call("save_working_draft", args) // concurrent creation should be rejected
	call("preview_working_draft", map[string]any{"id": id})
	call("publish_working_draft", map[string]any{"id": id})
	call("schedule_working_draft", map[string]any{"id": id, "data": map[string]any{"scheduled_for": time.Now().Add(time.Hour).UTC()}})
	call("submit_for_review", map[string]any{"id": id})
	call("get_review", map[string]any{"id": id})
	var output bytes.Buffer
	if err := mcp.Serve(t.Context(), strings.NewReader(rpc.String()), &output, env.srv.URL, key, "test"); err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		var reply map[string]any
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err)
		}
		out = append(out, reply["result"].(map[string]any))
	}
	if title := out[1]["structuredContent"].(map[string]any)["post"].(map[string]any)["title"]; title != "Suggested title" {
		t.Fatalf("MCP save: %v", out[1])
	}
	expectError := func(i int, code string) {
		t.Helper()
		if out[i]["isError"] != true || !strings.Contains(out[i]["content"].([]any)[0].(map[string]any)["text"].(string), code) {
			t.Fatalf("MCP reply %d: %v", i, out[i])
		}
	}
	expectError(2, "412")
	path := out[3]["structuredContent"].(map[string]any)["preview_api_path"].(string)
	roadmapJSON(t, env.do(t, "GET", path, nil), 200)
	expectError(4, "403")
	expectError(5, "403")
	for _, i := range []int{6, 7} {
		if r := out[i]["structuredContent"].(map[string]any)["review"].(map[string]any); r["status"] != "pending" || r["submitted_by_agent"] != true {
			t.Fatalf("MCP review reply %d: %v", i, r)
		}
	}
	if title := roadmapJSON(t, env.do(t, "GET", "/api/v1/posts/public-title", nil), 200)["data"].(map[string]any)["title"]; title != "Public title" {
		t.Fatalf("agent changed live title: %s", title)
	}
}
