package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const formAdminPath = "/api/admin/v1/forms"
const formPublicPath = "/api/v1/forms/contact"

func sampleFormDefinition() map[string]any {
	return map[string]any{"name": "Contact", "slug": "contact", "fields": []map[string]any{{"key": "email", "label": "Your email", "type": "email", "required": true}}, "submit_label": "Get in touch", "success_message": "Your message is on its way."}
}

func TestFormPublishingAndSubmissions(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "forms-editor@example.com")
	guest := env.srv.Client()
	def := sampleFormDefinition()
	for _, method := range []string{"GET", "POST"} {
		roadmapJSON(t, env.doWith(t, guest, method, formAdminPath, def), 401)
	}
	form := roadmapJSON(t, env.doWith(t, editor, "POST", formAdminPath, def), 201)["form"].(map[string]any)
	admin := formAdminPath + "/" + form["id"].(string)
	roadmapJSON(t, env.doWith(t, guest, "GET", admin+"/submissions", nil), 401)
	if items := roadmapJSON(t, env.do(t, "GET", formAdminPath, nil), 200)["forms"].([]any); len(items) != 1 {
		t.Fatalf("unexpected forms: %v", items)
	}
	if code := errorCode(t, roadmapJSON(t, env.do(t, "POST", formAdminPath, def), 409)); code != "slug_taken" {
		t.Fatalf("unexpected conflict %s", code)
	}
	roadmapJSON(t, env.doWith(t, guest, "GET", formPublicPath, nil), 404)
	roadmapJSON(t, env.doWith(t, guest, "POST", formPublicPath+"/submissions", map[string]any{"website": "bot"}), 404)
	pub := roadmapJSON(t, env.doWith(t, editor, "POST", admin+"/publish", nil), 200)["form"].(map[string]any)
	if pub["slug_locked"] != true {
		t.Fatalf("published slug is not locked")
	}
	view := roadmapJSON(t, env.doWith(t, guest, "GET", formPublicPath, nil), 200)["data"].(map[string]any)
	if view["submit_label"] != "Get in touch" || view["success_message"] != def["success_message"] || view["id"] != nil {
		t.Fatalf("unexpected public view: %v", view)
	}
	roadmapJSON(t, env.doWith(t, guest, "GET", formPublicPath+"/submissions", nil), 404)
	def["fields"] = []map[string]any{{"key": "name", "label": "Full name", "type": "text", "required": true}}
	roadmapJSON(t, env.doWith(t, editor, "PUT", admin, def), 200)
	submit := func(input map[string]any, want int) map[string]any {
		t.Helper()
		return roadmapJSON(t, env.doWith(t, guest, "POST", formPublicPath+"/submissions", input), want)
	}
	invalid := submit(map[string]any{"values": map[string]string{"email": "bad-email"}}, 400)
	if errorCode(t, invalid) != "validation_failed" || invalid["error"].(map[string]any)["details"].(map[string]any)["values.email"] == nil {
		t.Fatal("public validation is not field-specific")
	}
	spam := submit(map[string]any{"website": "unwanted", "values": map[string]string{"nonexistent": "value"}}, 201)
	saved := submit(map[string]any{"values": map[string]string{"email": "one@example.com"}}, 201)
	spamJSON, _ := json.Marshal(spam)
	savedJSON, _ := json.Marshal(saved)
	if string(savedJSON) != string(spamJSON) || string(savedJSON) != `{"data":{"submitted":true}}` {
		t.Fatalf("submission acknowledgement exposed information: %s", savedJSON)
	}
	inbox := roadmapJSON(t, env.doWith(t, editor, "GET", admin+"/submissions?page=1&per_page=1", nil), 200)
	if inbox["total_items"] != float64(1) || inbox["page"] != float64(1) || inbox["per_page"] != float64(1) {
		t.Fatalf("unexpected inbox pagination %v", inbox)
	}
	sub := inbox["submissions"].([]any)[0].(map[string]any)
	if sub["values"].(map[string]any)["email"] != "one@example.com" || sub["schema"].(map[string]any)["fields"].([]any)[0].(map[string]any)["label"] != "Your email" {
		t.Fatalf("historical form/answer missing: %v", sub)
	}
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
	submit(map[string]any{"values": map[string]string{"email": "two@example.com"}}, 400)
	env.setPublicAPIEnabled(t, false)
	if code := errorCode(t, submit(map[string]any{"values": map[string]string{"name": "Visitor"}}, 404)); code != "api_disabled" {
		t.Fatal("public API toggle did not disable submissions")
	}
	env.setPublicAPIEnabled(t, true)
	if code := errorCode(t, roadmapJSON(t, env.doWith(t, editor, "DELETE", admin, nil), 409)); code != "form_has_submissions" {
		t.Fatal("deleting stored submissions was not prevented")
	}
	roadmapJSON(t, env.doWith(t, editor, "POST", admin+"/unpublish", nil), 200)
	roadmapJSON(t, env.doWith(t, guest, "GET", formPublicPath, nil), 404)
	submit(map[string]any{"values": map[string]string{"name": "Visitor"}}, 404)
	roadmapJSON(t, env.do(t, "GET", admin+"/submissions", nil), 200)
	id := sub["id"].(string)
	row := admin + "/submissions/" + id
	roadmapJSON(t, env.doWith(t, guest, "DELETE", row, nil), 401)
	other := roadmapJSON(t, env.do(t, "POST", formAdminPath, map[string]any{"name": "Another form"}), 201)["form"].(map[string]any)
	otherRow := formAdminPath + "/" + other["id"].(string) + "/submissions/" + id
	if code := errorCode(t, roadmapJSON(t, env.doWith(t, editor, "DELETE", otherRow, nil), 404)); code != "submission_not_found" {
		t.Fatalf("unexpected mismatched submission error: %s", code)
	}
	roadmapJSON(t, env.doWith(t, guest, "DELETE", formPublicPath+"/submissions/"+id, nil), 404)
	if inbox := roadmapJSON(t, env.do(t, "GET", admin+"/submissions", nil), 200); inbox["total_items"] != float64(1) {
		t.Fatal("a mismatched delete removed somebody else's response")
	}
	roadmapJSON(t, env.doWith(t, editor, "DELETE", row, nil), 204)
	roadmapJSON(t, env.doWith(t, editor, "DELETE", row, nil), 404)
	roadmapJSON(t, env.doWith(t, editor, "DELETE", admin, nil), 204)
}

func TestPublicFormSubmissionCORSAndLimits(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	allowed := "https://site.example"
	roadmapJSON(t, env.do(t, "PATCH", "/api/admin/v1/settings", map[string]any{"cors_origins": []string{allowed}}), 200)
	f := roadmapJSON(t, env.do(t, "POST", formAdminPath, sampleFormDefinition()), 201)["form"].(map[string]any)
	roadmapJSON(t, env.do(t, "POST", formAdminPath+"/"+f["id"].(string)+"/publish", nil), 200)
	path := formPublicPath + "/submissions"
	request := func(method, path, origin, typ, body string) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, env.srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if typ != "" {
			req.Header.Set("Content-Type", typ)
		}
		if method == "OPTIONS" {
			req.Header.Set("Access-Control-Request-Method", "POST")
			req.Header.Set("Access-Control-Request-Headers", "content-type")
		}
		resp, err := env.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	for _, p := range []string{path, formPublicPath, formAdminPath} {
		resp := request("OPTIONS", p, allowed, "", "")
		resp.Body.Close()
		if p == path && (resp.StatusCode != 204 || resp.Header.Get("Access-Control-Allow-Origin") != allowed || resp.Header.Get("Access-Control-Allow-Methods") != "POST, OPTIONS" || resp.Header.Get("Access-Control-Allow-Headers") != "Content-Type" || resp.Header.Get("Access-Control-Allow-Credentials") != "") {
			t.Fatalf("invalid CORS preflight headers %v", resp.Header)
		}
		if p != path && strings.Contains(resp.Header.Get("Access-Control-Allow-Methods"), "POST") {
			t.Fatalf("CORS POST leaked to %s", p)
		}
	}
	body := `{"values":{"email":"valid@example.com"}}`
	bad := request("POST", path, "https://other.example", "application/json", body)
	if bad.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unlisted origin received CORS permissions")
	}
	roadmapJSON(t, bad, 403)
	roadmapJSON(t, request("POST", path, allowed, "text/plain", body), 415)
	roadmapJSON(t, request("POST", path, allowed, "application/json", `{"values":{"email":"`+strings.Repeat("x", 270<<10)+`"}}`), 413)
	roadmapJSON(t, request("POST", path, allowed, "application/json", body+" {}"), 400)
	resp := request("POST", path, allowed, "application/json", body)
	if resp.Header.Get("Access-Control-Allow-Origin") != allowed {
		t.Fatal("missing CORS response header")
	}
	roadmapJSON(t, resp, 201)
	for i := 0; i < 6; i++ {
		roadmapJSON(t, request("POST", path, "", "application/json", `{"website":"filled"}`), 201)
	}
	throttled := request("POST", path, allowed, "application/json", body)
	if throttled.Header.Get("Retry-After") == "" || throttled.Header.Get("Access-Control-Expose-Headers") != "Retry-After" {
		t.Fatal("missing retry time")
	}
	roadmapJSON(t, throttled, 429)
	// The form limiter is separate from customer login and form-definition reads.
	roadmapJSON(t, env.doWith(t, env.srv.Client(), "GET", formPublicPath, nil), 200)
	roadmapJSON(t, env.do(t, "POST", "/api/admin/v1/auth/login", map[string]string{"email": "owner@example.com", "password": "a-strong-password"}), 200)
}
