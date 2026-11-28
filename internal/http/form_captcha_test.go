package http

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pocketpress/pocketpress/internal/captcha"
)

type challengeTransport func(*http.Request) (*http.Response, error)

func (f challengeTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestFormCAPTCHALifecycle(t *testing.T) {
	env := newTestEnv(t, false)
	entered := make(chan struct{})
	resume := make(chan struct{})
	transport := challengeTransport(func(r *http.Request) (*http.Response, error) {
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		token := r.PostForm.Get("response")
		if token == "wait" {
			close(entered)
			select {
			case <-resume:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
		body := `{"success":true,"action":"form_submit","hostname":"cms.test"}`
		if token == "reject" {
			body = `{"success":false,"error-codes":["invalid-input-response"]}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	config := Config{DB: env.db, Logger: discardLogger(), PublicURL: "https://cms.test", AppSecret: testAppSecret,
		FormCaptcha: captcha.New(captcha.Config{Turnstile: captcha.Keys{SiteKey: "visible-site-key", SecretKey: "must-stay-private"}}, transport)}
	server := httptest.NewServer(NewRouter(config))
	t.Cleanup(server.Close)
	env.srv = server
	env.setup(t)
	public := env.srv.Client()
	roadmapJSON(t, env.doWith(t, public, "GET", formAdminPath+"/captcha-providers", nil), 401)
	settings := roadmapJSON(t, env.do(t, "GET", formAdminPath+"/captcha-providers", nil), 200)
	raw, _ := json.Marshal(settings)
	if string(raw) != `{"providers":[{"provider":"turnstile","site_key":"visible-site-key"}]}` {
		t.Fatalf("unexpected provider list: %s", raw)
	}
	def := sampleFormDefinition()
	def["captcha_provider"] = "hcaptcha"
	f := roadmapJSON(t, env.do(t, "POST", formAdminPath, def), 201)["form"].(map[string]any)
	admin := formAdminPath + "/" + f["id"].(string)
	path := formPublicPath + "/submissions"
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 400)
	def["captcha_provider"] = "turnstile"
	roadmapJSON(t, env.do(t, "PUT", admin, def), 200)
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
	view := roadmapJSON(t, env.doWith(t, public, "GET", formPublicPath, nil), 200)["data"].(map[string]any)
	if view["captcha_site_key"] != "visible-site-key" || view["captcha_provider"] != "turnstile" {
		t.Fatal("published configuration missing")
	}
	submit := func(token string, want int) map[string]any {
		t.Helper()
		return roadmapJSON(t, env.doWith(t, public, "POST", path, map[string]any{"values": map[string]string{"email": "visitor@example.com"}, "captcha_token": token}), want)
	}
	for _, token := range []string{"", "reject"} {
		err := submit(token, 400)["error"].(map[string]any)
		if err["details"].(map[string]any)["captcha_token"] == nil {
			t.Fatal("missing challenge field error")
		}
	}
	submit("valid", 201)
	submit("valid", 400)
	// Providers may report a repeat token as successful briefly after first use.
	if inbox := roadmapJSON(t, env.do(t, "GET", admin+"/submissions", nil), 200); inbox["total_items"] != float64(1) {
		t.Fatal("replay stored twice")
	}
	// Simulate a restart without the provider's keys on the same database.
	disabled := config
	disabled.FormCaptcha = nil
	without := httptest.NewServer(NewRouter(disabled))
	defer without.Close()
	resp, err := without.Client().Get(without.URL + formPublicPath)
	if err != nil {
		t.Fatal(err)
	}
	roadmapJSON(t, resp, 503)
	resp, err = without.Client().Post(without.URL+path, "application/json", strings.NewReader(`{"values":{"email":"a@example.com"},"captcha_token":"test"}`))
	if err != nil {
		t.Fatal(err)
	}
	roadmapJSON(t, resp, 503)
	// Change the live provider while an earlier request is waiting on Siteverify.
	reply := make(chan *http.Response, 1)
	go func() {
		reply <- env.doWith(t, public, "POST", path, map[string]any{"captcha_token": "wait", "values": map[string]string{"email": "a@example.com"}})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("verification request did not arrive")
	}
	def["captcha_provider"] = ""
	roadmapJSON(t, env.do(t, "PUT", admin, def), 200)
	old := roadmapJSON(t, env.doWith(t, public, "GET", formPublicPath, nil), 200)["data"].(map[string]any)
	if old["captcha_provider"] != "turnstile" {
		t.Fatal("draft CAPTCHA changes applied early")
	}
	roadmapJSON(t, env.do(t, "POST", admin+"/publish", nil), 200)
	close(resume)
	if code := errorCode(t, roadmapJSON(t, <-reply, 409)); code != "form_changed" {
		t.Fatalf("unexpected conflict %s", code)
	}
	now := roadmapJSON(t, env.doWith(t, public, "GET", formPublicPath, nil), 200)["data"].(map[string]any)
	if now["captcha_site_key"] != nil || now["captcha_provider"] != nil {
		t.Fatal("unprotected form exposed CAPTCHA configuration")
	}
	submit("", 201)
}
