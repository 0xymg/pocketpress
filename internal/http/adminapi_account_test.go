package http

import (
	"net/http"
	"net/http/cookiejar"
	"testing"
)

func TestSelfServiceAccount(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	const email = "writer@example.com"
	const pass = "writer-password"
	const path = "/api/admin/v1/auth/me"

	request := func(client *http.Client, method, url string, body any, want int) map[string]any {
		t.Helper()
		resp := env.doWith(t, client, method, url, body)
		raw, m := readJSON(t, resp)
		if resp.StatusCode != want {
			t.Fatalf("%s %s = %d, want %d: %s", method, url, resp.StatusCode, want, raw)
		}
		return m
	}
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar}
	}
	login := func(client *http.Client, loginEmail, password string, status int) {
		t.Helper()
		request(client, "POST", "/api/admin/v1/auth/login", map[string]string{"email": loginEmail, "password": password}, status)
	}
	request(env.client, "POST", "/api/admin/v1/users", map[string]string{"name": "Writer", "email": email, "password": pass, "role": "editor"}, 201)
	first, second := newClient(), newClient()
	login(first, email, pass, 200)
	login(second, email, pass, 200)
	request(newClient(), "PATCH", path, map[string]string{"name": "X"}, 401)
	request(env.client, "PATCH", path, map[string]string{"name": "Publisher"}, 200)
	for _, in := range []map[string]any{
		{"name": "No update", "role": "owner"}, {"active": true}, {"name": "No update", "id": "other-user"},
		{"name": "No update", "email": "OWNER@example.com", "current_password": pass},
		{"name": "No update", "email": "different@example.com"},
		{"name": "No update", "email": "different@example.com", "current_password": "wrong"},
		{"name": "No update", "new_password": "short", "current_password": pass},
		{"name": "No update", "new_password": "çççççç", "current_password": pass},
		{"name": "No update", "email": "invalid-email"},
	} {
		request(first, "PATCH", path, in, 400)
	}
	before := request(second, "GET", path, nil, 200)["user"].(map[string]any)
	if before["name"] != "Writer" || before["email"] != email || before["role"] != "editor" || before["active"] != true {
		t.Fatalf("invalid patch partially applied: %#v", before)
	}
	request(first, "PATCH", path, map[string]string{"email": email, "name": "  New name  "}, 200)
	if user := request(second, "GET", path, nil, 200)["user"].(map[string]any); user["name"] != "New name" {
		t.Fatalf("name-only patch = %v", user)
	}

	const changedEmail = "changed@example.com"
	const changedPass = "updated-password"
	updated := request(first, "PATCH", path, map[string]string{"email": changedEmail, "new_password": changedPass, "current_password": pass}, 200)["user"].(map[string]any)
	if updated["email"] != changedEmail || updated["password_hash"] != nil || updated["role"] != "editor" {
		t.Fatalf("account result = %#v", updated)
	}
	request(first, "GET", path, nil, 200)
	request(second, "GET", path, nil, 401)
	owner := request(env.client, "GET", path, nil, 200)["user"].(map[string]any)
	if owner["name"] != "Publisher" || owner["email"] != "owner@example.com" {
		t.Fatalf("owner account changed = %#v", owner)
	}
	login(newClient(), email, pass, 401)
	login(newClient(), changedEmail, pass, 401)
	login(newClient(), changedEmail, changedPass, 200)
}

func TestAccountReauthenticationRateLimit(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	url := "/api/admin/v1/auth/me"
	credentials := map[string]string{"email": "new@example.com", "current_password": "wrong-password"}
	for i := 0; i < 5; i++ {
		response := env.do(t, "PATCH", url, credentials)
		_, body := readJSON(t, response)
		if response.StatusCode != 400 || errorCode(t, body) != "validation_failed" {
			t.Fatalf("credential check %d: %d %v", i, response.StatusCode, body)
		}
	}
	// A display-name edit can still succeed without resetting failed checks.
	response := env.do(t, "PATCH", url, map[string]string{"name": "New name"})
	readJSON(t, response)
	if response.StatusCode != 200 {
		t.Fatalf("name edit: %d", response.StatusCode)
	}
	response = env.do(t, "PATCH", url, credentials)
	_, body := readJSON(t, response)
	if response.StatusCode != 429 || errorCode(t, body) != "rate_limited" || response.Header.Get("Retry-After") == "" {
		t.Fatalf("sixth check: %d %v", response.StatusCode, body)
	}
}
