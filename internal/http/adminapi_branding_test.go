package http

import (
	"net/http"
	"testing"
)

func TestAdminBranding(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "editor@example.com")
	anon := &http.Client{}
	const brandingPath = "/api/admin/v1/settings/branding"

	for _, tc := range []struct {
		client *http.Client
		status int
	}{
		{anon, http.StatusUnauthorized},
		{editor, http.StatusForbidden},
	} {
		resp := env.doWith(t, tc.client, http.MethodPut, brandingPath, map[string]any{"logo_id": nil})
		raw, _ := readJSON(t, resp)
		if resp.StatusCode != tc.status {
			t.Fatalf("change logo status = %d, want %d: %s", resp.StatusCode, tc.status, raw)
		}
	}

	for _, body := range []map[string]any{{}, {"logo_id": "missing"}, {"logo_id": 42}} {
		resp := env.do(t, http.MethodPut, brandingPath, body)
		raw, data := readJSON(t, resp)
		if resp.StatusCode != http.StatusBadRequest || errorCode(t, data) != "validation_failed" {
			t.Fatalf("invalid logo = %d, want 400 validation_failed: %s", resp.StatusCode, raw)
		}
	}

	const title = "Studio Desk"
	resp := env.do(t, http.MethodPatch, "/api/admin/v1/settings", map[string]any{"admin_title": title})
	if raw, _ := readJSON(t, resp); resp.StatusCode != http.StatusOK {
		t.Fatalf("change title status = %d: %s", resp.StatusCode, raw)
	}
	logo := env.createMedia(t, "studio-logo.png", pngBytes(t))
	logoID := logo["id"].(string)
	logoURL := logo["url"].(string)

	assertBranding := func(resp *http.Response, wantLogo bool) {
		t.Helper()
		raw, data := readJSON(t, resp)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("branding status = %d: %s", resp.StatusCode, raw)
		}
		branding, ok := data["branding"].(map[string]any)
		if !ok || branding["title"] != title {
			t.Fatalf("missing branding title: %s", raw)
		}
		if wantLogo {
			customLogo, ok := branding["logo"].(map[string]any)
			if !ok || customLogo["id"] != logoID || customLogo["url"] != logoURL {
				t.Fatalf("unexpected custom logo: %s", raw)
			}
		} else if branding["logo"] != nil {
			t.Fatalf("expected default logo: %s", raw)
		}
	}

	assertBranding(env.do(t, http.MethodPut, brandingPath, map[string]any{"logo_id": logoID}), true)
	assertBranding(env.doWith(t, anon, http.MethodGet, "/api/admin/v1/setup/status", nil), true)
	assertBranding(env.do(t, http.MethodPut, brandingPath, map[string]any{"logo_id": nil}), false)

	// Resetting branding leaves the original media available to pick again.
	assertBranding(env.do(t, http.MethodPut, brandingPath, map[string]any{"logo_id": logoID}), true)
	resp = env.do(t, http.MethodDelete, "/api/admin/v1/media/"+logoID, nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete logo media status = %d, want 204", resp.StatusCode)
	}
	assertBranding(env.doWith(t, anon, http.MethodGet, "/api/admin/v1/setup/status", nil), false)
}
