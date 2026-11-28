// Package captcha verifies hosted form challenges with operator-configured providers.
package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	Turnstile       = "turnstile"
	HCaptcha        = "hcaptcha"
	TurnstileAction = "form_submit"
)

var (
	ErrRejected    = errors.New("the CAPTCHA response was rejected")
	ErrUnavailable = errors.New("the CAPTCHA provider is unavailable")
)

type Keys struct {
	SiteKey   string
	SecretKey string `json:"-"`
}
type Config struct{ Turnstile, HCaptcha Keys }

func (c Config) Validate() error {
	if (c.Turnstile.SiteKey == "") != (c.Turnstile.SecretKey == "") {
		return errors.New("PP_TURNSTILE_SITE_KEY and PP_TURNSTILE_SECRET_KEY must be set together")
	}
	if (c.HCaptcha.SiteKey == "") != (c.HCaptcha.SecretKey == "") {
		return errors.New("PP_HCAPTCHA_SITE_KEY and PP_HCAPTCHA_SECRET_KEY must be set together")
	}
	return nil
}

type Provider struct {
	Name    string `json:"provider"`
	SiteKey string `json:"site_key"`
}
type Verifier struct {
	config Config
	client *http.Client
}

func New(config Config, transport http.RoundTripper) *Verifier {
	return &Verifier{config: config, client: &http.Client{Transport: transport, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (v *Verifier) keys(name string) Keys {
	if v != nil {
		switch name {
		case Turnstile:
			return v.config.Turnstile
		case HCaptcha:
			return v.config.HCaptcha
		}
	}
	return Keys{}
}

func (v *Verifier) SiteKey(name string) string {
	k := v.keys(name)
	if k.SecretKey == "" {
		return ""
	}
	return k.SiteKey
}

func (v *Verifier) Providers() []Provider {
	result := []Provider{}
	for _, name := range []string{Turnstile, HCaptcha} {
		if key := v.SiteKey(name); key != "" {
			result = append(result, Provider{Name: name, SiteKey: key})
		}
	}
	return result
}

// Verify redeems a visitor's challenge exactly once with its original provider.
// The caller compares the verified provider with the published form at insert time.
func (v *Verifier) Verify(ctx context.Context, provider, token, clientIP string, hostAllowed func(string) bool) error {
	k := v.keys(provider)
	if k.SiteKey == "" || k.SecretKey == "" {
		return ErrUnavailable
	}
	if token == "" || len(token) > 32768 || (provider == Turnstile && len(token) > 2048) {
		return ErrRejected
	}
	fields := url.Values{"secret": {k.SecretKey}, "response": {token}}
	if ip := net.ParseIP(clientIP); ip != nil {
		fields.Set("remoteip", ip.String())
	}
	target := "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	if provider == HCaptcha {
		target = "https://api.hcaptcha.com/siteverify"
		fields.Set("sitekey", k.SiteKey)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(fields.Encode()))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := v.client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32769))
	if err != nil || len(raw) > 32768 {
		return ErrUnavailable
	}
	var result struct {
		Success  *bool    `json:"success"`
		Hostname string   `json:"hostname"`
		Action   string   `json:"action"`
		Errors   []string `json:"error-codes"`
	}
	if json.Unmarshal(raw, &result) != nil || result.Success == nil {
		return ErrUnavailable
	}
	if !*result.Success {
		for _, code := range result.Errors {
			switch code {
			case "internal-error", "missing-input-secret", "invalid-input-secret", "sitekey-secret-mismatch", "not-using-dummy-passcode", "bad-request":
				return ErrUnavailable
			}
		}
		return ErrRejected
	}
	// hCaptcha binds verification to the submitted sitekey. Its hostname is
	// browser-derived and explicitly unsuitable for authentication.
	if provider == Turnstile && (result.Action != TurnstileAction || result.Hostname == "" || hostAllowed == nil || !hostAllowed(result.Hostname)) {
		return ErrRejected
	}
	return nil
}
