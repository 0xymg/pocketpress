package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pocketpress/pocketpress/internal/captcha"
	"github.com/pocketpress/pocketpress/internal/forms"
	"github.com/pocketpress/pocketpress/internal/store"
)

func TestPublishedCaptchaControlsHostedFormCSP(t *testing.T) {
	env := newTestEnv(t, false)
	env.setup(t)
	keys := captcha.Keys{SiteKey: "test-site", SecretKey: "test-secret"}
	verifier := captcha.New(captcha.Config{Turnstile: keys, HCaptcha: keys}, nil)
	cfg := Config{DB: env.db, Logger: discardLogger(), AppSecret: testAppSecret, FormCaptcha: verifier}
	handler := NewRouter(cfg)
	policy := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != 200 {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Header().Get("Content-Security-Policy")
	}
	admin := policy("/forms")
	baseline := policy("/f/contact")
	service := forms.NewService(env.db)
	draft := forms.Input{Name: "Contact", Slug: "contact", CaptchaProvider: captcha.Turnstile,
		Fields: []forms.Field{{Key: "email", Label: "Email", Type: "email"}}}
	f, err := service.Create(t.Context(), draft)
	if err != nil {
		t.Fatal(err)
	}
	publish := func() {
		t.Helper()
		if _, err := service.Publish(t.Context(), f.ID, func(p string) bool { return verifier.SiteKey(p) != "" }); err != nil {
			t.Fatal(err)
		}
	}
	assertPolicy := func(want string) {
		t.Helper()
		if got := policy("/f/contact"); got != want {
			t.Errorf("hosted policy = %q; want %q", got, want)
		}
		if got := policy("/forms"); got != admin || strings.Contains(got, "hcaptcha.com") || strings.Contains(got, "cloudflare.com") {
			t.Errorf("admin policy = %q", got)
		}
	}
	assertPolicy(baseline)
	publish()
	const challenges = "https://challenges.cloudflare.com"
	turnstile := strings.Replace(baseline, "script-src 'self'", "script-src 'self' "+challenges, 1) + "; frame-src 'self' " + challenges
	assertPolicy(turnstile)
	draft.CaptchaProvider = captcha.HCaptcha
	if _, err = service.Update(t.Context(), f.ID, draft); err != nil {
		t.Fatal(err)
	}
	assertPolicy(turnstile)
	publish()
	const assets = "https://hcaptcha.com https://*.hcaptcha.com"
	hcaptcha := strings.NewReplacer(
		"script-src 'self'", "script-src 'self' "+assets,
		"style-src 'self'", "style-src 'self' "+assets,
		"connect-src 'self'", "connect-src 'self' "+assets,
	).Replace(baseline) + "; frame-src 'self' " + assets
	assertPolicy(hcaptcha)

	env.setPublicAPIEnabled(t, false)
	assertPolicy(baseline)
	env.setPublicAPIEnabled(t, true)
	cfg.FormCaptcha = captcha.New(captcha.Config{Turnstile: keys}, nil)
	handler = NewRouter(cfg)
	assertPolicy(baseline)
	handler = NewRouter(Config{DB: env.db, Logger: discardLogger(), AppSecret: testAppSecret, FormCaptcha: verifier})
	if _, err = service.Unpublish(t.Context(), f.ID); err != nil {
		t.Fatal(err)
	}
	assertPolicy(baseline)
}

func TestHostedFormFramingUsesConfiguredOriginsOnly(t *testing.T) {
	env := newTestEnvWithCORS(t, []string{"https://static.example.test:8443", "*"})
	env.setup(t)
	settings, err := store.GetSettings(t.Context(), env.db)
	if err != nil {
		t.Fatal(err)
	}
	settings.SiteURL = "https://Brand.example.test:443/blog/"
	settings.CORSOrigins = []string{"https://preview.example.test", "https://brand.example.test", "https://*.example.test"}
	if err := store.UpdateSettings(t.Context(), env.db, settings); err != nil {
		t.Fatal(err)
	}
	headers := func(path string) http.Header {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, env.srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "https://visitor.example.test")
		resp, err := env.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.Header
	}

	form := headers("/f/contact")
	admin := headers("/forms")
	if got := form.Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Errorf("hosted form's legacy frame fallback = %q", got)
	}
	if !strings.HasPrefix(form.Get("Content-Type"), "text/html") || !strings.Contains(form.Get("Cache-Control"), "no-store") {
		t.Fatalf("form response headers = %v", form)
	}
	policy := form.Get("Content-Security-Policy")
	sources := "frame-ancestors 'self' https://static.example.test:8443 https://brand.example.test https://preview.example.test"
	if !strings.Contains(policy, sources) || strings.Replace(policy, sources, "frame-ancestors 'none'", 1) != admin.Get("Content-Security-Policy") {
		t.Fatalf("unexpected hosted policy %q", policy)
	}
	settings.CORSOrigins = nil
	if err := store.UpdateSettings(t.Context(), env.db, settings); err != nil {
		t.Fatal(err)
	}
	if got := headers("/f/contact").Get("Content-Security-Policy"); strings.Contains(got, "preview.example.test") {
		t.Errorf("removed origin present on next load: %q", got)
	}
	for _, path := range []string{"/", "/forms", "/login", "/f/", "/f/contact/edit", "/f/Bad_Slug", "/api/v1/forms/contact"} {
		h := headers(path)
		if h.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s became frameable: %v", path, h)
		}
		if csp := h.Get("Content-Security-Policy"); csp != "" && !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s relaxed CSP: %s", path, csp)
		}
	}
}

func TestHostedFormOriginNormalization(t *testing.T) {
	tests := map[string]string{
		"HTTPS://MÜNCHEN.example:443": "https://xn--mnchen-3ya.example",
		"http://[::1]:8090":           "http://[::1]:8090",
		"http://localhost:80":         "http://localhost",
		"https://www.example.test/":   "https://www.example.test",
		"*":                           "", "https://*.example.test": "", "https://example.test:65536": "",
		"https://name@example.test": "", "https://example.test/path": "",
		"https://example.test?debug=true": "", "javascript:alert(1)": "",
	}
	for raw, want := range tests {
		if got := frameOrigin(raw, true); got != want {
			t.Errorf("origin %q = %q, want %q", raw, got, want)
		}
	}
}
