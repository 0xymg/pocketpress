package http

import (
	"net/http"
	"testing"
)

func TestEditorialReviewForHumanAndAgentDrafts(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "reviewer@example.com")
	token := roadmapJSON(t, env.do(t, "POST", "/api/admin/v1/agent-keys", map[string]any{"name": "Copywriter"}), 201)["token"].(string)
	agentRequest := func(method, path string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, env.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := env.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return roadmapJSON(t, resp, want)
	}
	agentRequest("GET", "/api/agent/v1/content/missing/review", 404)
	for _, kind := range []string{"post", "page"} {
		t.Run(kind, func(t *testing.T) {
			p := env.createPost(t, map[string]any{"kind": kind, "title": kind + " under review"})
			id := p["id"].(string)
			base := "/api/admin/v1/posts/" + id
			agent := "/api/agent/v1/content/" + id
			submit := func() string {
				review := agentRequest("POST", agent+"/review/submit", 200)["review"].(map[string]any)
				if !review["submitted_by_agent"].(bool) || review["submitted_by"] != "Copywriter" || review["kind"] != kind {
					t.Fatalf("submission: %v", review)
				}
				return review["id"].(string)
			}
			decision := func(action, reviewID, note string, want int) map[string]any {
				t.Helper()
				return roadmapJSON(t, env.doWith(t, editor, "POST", base+"/review/"+action, map[string]any{"review_id": reviewID, "note": note}), want)
			}
			reviewID := submit()
			if submit() != reviewID {
				t.Fatal("retry changed current submission")
			}
			agentRequest("POST", base+"/review/publish", 401)
			agentRequest("POST", agent+"/publish", 403)
			if got := len(roadmapJSON(t, env.doWith(t, editor, "GET", "/api/admin/v1/reviews", nil), 200)["reviews"].([]any)); got != 1 {
				t.Fatalf("queue count %d", got)
			}
			decision("changes", reviewID, " ", 400)
			decision("changes", reviewID, "Add the source.", 200)
			decision("publish", reviewID, "", 409)
			r := agentRequest("GET", agent+"/review", 200)["review"].(map[string]any)
			if r["note"] != "Add the source." || r["status"] != "changes_requested" {
				t.Fatal(r)
			}
			resubmitted := submit()
			if resubmitted == reviewID {
				t.Fatal("resubmission reused ID")
			}
			decision("publish", reviewID, "", 409)
			roadmapJSON(t, env.do(t, "PATCH", base, map[string]any{"excerpt": "Last-minute change"}), 200)
			decision("publish", resubmitted, "", 409)
			r = roadmapJSON(t, env.do(t, "POST", base+"/review/submit", nil), 200)["review"].(map[string]any)
			if r["submitted_by"] != "Owner" || r["submitted_by_agent"].(bool) {
				t.Fatal(r)
			}
			post := decision("publish", r["id"].(string), "", 200)["post"].(map[string]any)
			if post["status"] != "published" {
				t.Fatal(post)
			}
			if r := agentRequest("GET", agent+"/review", 200)["review"]; r != nil {
				t.Fatalf("completed review still visible: %v", r)
			}
			agentRequest("POST", agent+"/review/submit", 400)
			roadmapJSON(t, env.do(t, "PATCH", base+"/working-draft", map[string]any{"title": "New " + kind + " title"}), 200)
			working := submit()
			r = agentRequest("GET", agent+"/review", 200)["review"].(map[string]any)
			if !r["working_copy"].(bool) || r["title"] != "New "+kind+" title" {
				t.Fatal(r)
			}
			before := roadmapJSON(t, env.do(t, "GET", base, nil), 200)["post"].(map[string]any)
			if before["title"] != p["title"] {
				t.Fatal("working submission changed live entry")
			}
			roadmapJSON(t, env.do(t, "PATCH", base+"/working-draft", map[string]any{"title": "Final " + kind + " title"}), 200)
			decision("publish", working, "", 409)
			post = decision("publish", submit(), "", 200)["post"].(map[string]any)
			if post["title"] != "Final "+kind+" title" {
				t.Fatal(post)
			}
			if r := agentRequest("GET", agent+"/review", 200)["review"]; r != nil {
				t.Fatalf("promoted working review remains: %v", r)
			}
		})
	}
}
