package captcha

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSiteverify(t *testing.T) {
	config := Config{Turnstile: Keys{"ts-site", "ts-secret"}, HCaptcha: Keys{"hc-site", "hc-secret"}}
	for _, tc := range []struct {
		name, provider, result string
		want                   error
	}{
		{"turnstile valid", Turnstile, `{"success":true,"action":"form_submit","hostname":"cms.test"}`, nil},
		{"different action", Turnstile, `{"success":true,"action":"login","hostname":"cms.test"}`, ErrRejected},
		{"different host", Turnstile, `{"success":true,"action":"form_submit","hostname":"other.test"}`, ErrRejected},
		{"provider rejected response", Turnstile, `{"success":false,"error-codes":["timeout-or-duplicate"]}`, ErrRejected},
		{"operator secret rejected", Turnstile, `{"success":false,"error-codes":["invalid-input-secret"]}`, ErrUnavailable},
		{"missing success", Turnstile, `{}`, ErrUnavailable},
		{"malformed JSON", Turnstile, "<html>", ErrUnavailable},
		{"hcaptcha verifies with site key", HCaptcha, `{"success":true,"hostname":"not-provided"}`, nil},
		{"hcaptcha duplicate", HCaptcha, `{"success":false,"error-codes":["already-seen-response"]}`, ErrRejected},
		{"hcaptcha sitekey mismatch", HCaptcha, `{"success":false,"error-codes":["sitekey-secret-mismatch"]}`, ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := New(config, roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
					t.Fatal("unexpected verification request")
				}
				if err := r.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if r.PostForm.Get("response") != "test-token" || r.PostForm.Get("remoteip") != "127.0.0.1" {
					t.Fatal("missing visitor parameters")
				}
				if tc.provider == Turnstile {
					if r.URL.String() != "https://challenges.cloudflare.com/turnstile/v0/siteverify" || r.PostForm.Get("secret") != "ts-secret" {
						t.Fatal("unexpected Turnstile request")
					}
				} else if r.URL.String() != "https://api.hcaptcha.com/siteverify" || r.PostForm.Get("sitekey") != "hc-site" || r.PostForm.Get("secret") != "hc-secret" {
					t.Fatal("unexpected hCaptcha request")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.result)), Header: http.Header{}}, nil
			}))
			err := v.Verify(t.Context(), tc.provider, "test-token", "127.0.0.1", func(host string) bool { return host == "cms.test" })
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestProviderFailureIsClosed(t *testing.T) {
	v := New(Config{Turnstile: Keys{"public", "secret"}}, roundTrip(func(r *http.Request) (*http.Response, error) { return nil, errors.New("simulated transport error") }))
	for _, tc := range []struct {
		provider, token string
		want            error
	}{
		{HCaptcha, "token", ErrUnavailable}, {Turnstile, "", ErrRejected}, {Turnstile, strings.Repeat("t", 2049), ErrRejected}, {Turnstile, "token", ErrUnavailable},
	} {
		if err := v.Verify(context.Background(), tc.provider, tc.token, "", nil); !errors.Is(err, tc.want) {
			t.Fatalf("%s error %v", tc.provider, err)
		}
	}
	v = New(Config{HCaptcha: Keys{"public", "secret"}}, roundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 307, Header: http.Header{"Location": []string{"https://unexpected.test"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}))
	if err := v.Verify(t.Context(), HCaptcha, "token", "", nil); err != ErrUnavailable {
		t.Fatal("unexpected redirect result")
	}
}
