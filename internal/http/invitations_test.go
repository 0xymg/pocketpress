package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const invitationPath = "/api/admin/v1/invitations"

func invitationToken(t *testing.T, payload map[string]any) string {
	t.Helper()
	u, err := url.Parse(payload["invite_url"].(string))
	if err != nil || u.Path != "/invite" || u.RawQuery != "" {
		t.Fatal("invalid invitation link")
	}
	fragment, err := url.ParseQuery(u.Fragment)
	if err != nil || fragment.Get("token") == "" {
		t.Fatal("missing fragment token")
	}
	return fragment.Get("token")
}

func TestUserInvitationRoutes(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	editor := env.newEditorClient(t, "team-editor@example.com")
	guestJar, _ := cookiejar.New(nil)
	guest := &http.Client{Jar: guestJar}
	issue := map[string]string{"email": "new-editor@example.com", "role": "editor"}
	roadmapJSON(t, env.doWith(t, guest, "GET", invitationPath, nil), 401)
	for _, route := range []struct{ method, path string }{{"GET", ""}, {"POST", ""}, {"POST", "/id/reissue"}, {"DELETE", "/id"}} {
		roadmapJSON(t, env.doWith(t, editor, route.method, invitationPath+route.path, issue), 403)
	}
	roadmapJSON(t, env.do(t, "POST", invitationPath, map[string]string{"email": "new@example.com", "role": "admin"}), 400)
	invite := roadmapJSON(t, env.do(t, "POST", invitationPath, issue), 201)
	if invite["delivery"] != "manual" || !strings.HasPrefix(invite["invite_url"].(string), "/invite#") {
		t.Fatal("expected root-relative manual link")
	}
	it := invite["invitation"].(map[string]any)
	if it["status"] != "pending" || it["created_at"] == nil || it["expires_at"] == nil {
		t.Fatalf("bad invitation metadata %v", it)
	}
	token := invitationToken(t, invite)
	id := it["id"].(string)
	if conflict := roadmapJSON(t, env.do(t, "POST", invitationPath, map[string]string{"email": "NEW-editor@example.com", "role": "owner"}), 409); errorCode(t, conflict) != "invitation_pending" {
		t.Fatal("duplicate invite was not distinguished")
	}
	list := roadmapJSON(t, env.do(t, "GET", invitationPath, nil), 200)
	listJSON, _ := json.Marshal(list)
	if list["smtp_configured"] != false || len(list["invitations"].([]any)) != 1 || strings.Contains(string(listJSON), token) || strings.Contains(string(listJSON), "invite_url") {
		t.Fatal("owner listing exposed a credential or omitted invite")
	}
	lookup := func(raw string, status int) map[string]any {
		t.Helper()
		resp := env.doWith(t, guest, "POST", invitationPath+"/lookup", map[string]string{"token": raw})
		if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("missing private response headers")
		}
		return roadmapJSON(t, resp, status)
	}
	got := lookup(token, 200)["invitation"].(map[string]any)
	if len(got) != 3 || got["role"] != "editor" || got["email"] != issue["email"] {
		t.Fatalf("public lookup metadata %v", got)
	}
	reissued := roadmapJSON(t, env.do(t, "POST", invitationPath+"/"+id+"/reissue", nil), 200)
	newToken := invitationToken(t, reissued)
	if newToken == token || reissued["invitation"].(map[string]any)["id"] != id {
		t.Fatal("rotation did not replace exactly one invite")
	}
	if errorCode(t, lookup(token, 404)) != "invalid_invitation" {
		t.Fatal("rotated invite was not rejected")
	}
	lookup(newToken, 200)
	accept := map[string]string{"token": newToken, "name": "Editor", "password": "a local test passphrase"}
	accept["role"] = "owner"
	roadmapJSON(t, env.doWith(t, guest, "POST", invitationPath+"/accept", accept), 400)
	delete(accept, "role")
	session := env.doWith(t, guest, "POST", invitationPath+"/accept", accept)
	if len(session.Cookies()) != 1 || !session.Cookies()[0].HttpOnly || session.Cookies()[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("missing session cookie flags")
	}
	user := roadmapJSON(t, session, 201)["user"].(map[string]any)
	if user["role"] != "editor" || user["email"] != issue["email"] {
		t.Fatal("role/email did not come from invitation")
	}
	roadmapJSON(t, env.doWith(t, guest, "GET", "/api/admin/v1/auth/me", nil), 200)
	roadmapJSON(t, env.doWith(t, guest, "GET", invitationPath, nil), 403)
	roadmapJSON(t, env.doWith(t, guest, "POST", invitationPath+"/accept", accept), 404)
	lookup(newToken, 404)
	if conflict := roadmapJSON(t, env.do(t, "POST", invitationPath, issue), 409); errorCode(t, conflict) != "email_taken" {
		t.Fatal("registered email was not rejected")
	}
	for _, role := range []string{"owner", "editor"} {
		i := roadmapJSON(t, env.do(t, "POST", invitationPath, map[string]string{"email": "second-" + role + "@example.com", "role": role}), 201)
		iid := i["invitation"].(map[string]any)["id"].(string)
		key := invitationToken(t, i)
		if role == "owner" {
			accept["token"] = key
			if second := roadmapJSON(t, env.doWith(t, guest, "POST", invitationPath+"/accept", accept), 201)["user"].(map[string]any); second["role"] != "owner" {
				t.Fatal("owner invite lost role")
			}
			roadmapJSON(t, env.doWith(t, guest, "GET", invitationPath, nil), 200)
		} else {
			roadmapJSON(t, env.do(t, "DELETE", invitationPath+"/"+iid, nil), 204)
			lookup(key, 404)
		}
	}
	empty := roadmapJSON(t, env.do(t, "GET", invitationPath, nil), 200)
	if len(empty["invitations"].([]any)) != 0 {
		t.Fatalf("consumed or revoked invitations still listed: %v", empty)
	}
	resp := env.do(t, "GET", "/invite", nil)
	defer resp.Body.Close()
	if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("invitation document missing privacy headers")
	}
}

type testInvitationMailer struct {
	path, recipient string
	err             error
}

func (m *testInvitationMailer) SendInvitation(ctx context.Context, recipient, path string) error {
	m.path, m.recipient = path, recipient
	return m.err
}

func TestInvitationDeliveryAndOrigin(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	mailer := &testInvitationMailer{}
	server := httptest.NewServer(NewRouter(Config{DB: env.db, Logger: discardLogger(), PublicURL: "https://cms.example.test", InvitationMailer: mailer, AppSecret: testAppSecret}))
	defer server.Close()
	issue := func(email string, wantDelivery string) {
		t.Helper()
		input := "{\"email\":\"" + email + "\",\"role\":\"editor\"}"
		req, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+invitationPath, strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		ownerURL, _ := url.Parse(env.srv.URL)
		for _, cookie := range env.client.Jar.Cookies(ownerURL) {
			req.AddCookie(cookie)
		}
		req.Host = "other.example.test"
		req.Header.Set("X-Forwarded-Host", "unexpected.example.test")
		req.Header.Set("Content-Type", "application/json")
		resp, err := env.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		payload := roadmapJSON(t, resp, 201)
		if payload["delivery"] != wantDelivery || payload["invite_url"] != "https://cms.example.test"+mailer.path || mailer.recipient != email {
			t.Fatal("delivery did not use configured origin and invitation recipient")
		}
		raw, _ := json.Marshal(payload)
		if strings.Contains(string(raw), "internal delivery failure") {
			t.Fatal("delivery error exposed")
		}
	}
	issue("with-mail@example.com", "sent")
	mailer.err = errors.New("internal delivery failure")
	issue("fallback@example.com", "failed")
	req, _ := http.NewRequestWithContext(t.Context(), "POST", server.URL+invitationPath+"/fake/reissue", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	response, err := env.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	roadmapJSON(t, response, 403)
}

func TestInvitationThrottleIsSeparateFromLogin(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	for i := 0; i < 6; i++ {
		resp := env.do(t, "POST", invitationPath+"/lookup", map[string]string{"token": "invalid"})
		expected := 404
		if i == 5 {
			expected = 429
			if resp.Header.Get("Retry-After") == "" {
				t.Fatal("missing retry time")
			}
		}
		roadmapJSON(t, resp, expected)
	}
	resp := env.do(t, "POST", "/api/admin/v1/auth/login", map[string]string{"email": "owner@example.com", "password": "a-strong-password"})
	roadmapJSON(t, resp, 200)
	// GET never exchanges a secret supplied via the URL query.
	resp = env.do(t, "GET", invitationPath+"/lookup?token=fake", nil)
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 400 {
		t.Fatalf("unexpected GET lookup status %d", resp.StatusCode)
	}
}
