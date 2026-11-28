package publicapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocketpress/pocketpress/internal/captcha"
	"github.com/pocketpress/pocketpress/internal/forms"
	"github.com/pocketpress/pocketpress/internal/http/middleware"
	"github.com/pocketpress/pocketpress/internal/store"
)

func (h *Handler) formError(w http.ResponseWriter, err error) {
	var invalid *forms.ValidationError
	switch {
	case errors.Is(err, captcha.ErrUnavailable):
		h.writeError(w, http.StatusServiceUnavailable, "captcha_unavailable", "Form verification is temporarily unavailable.")
	case errors.Is(err, forms.ErrCaptchaChanged):
		h.writeError(w, http.StatusConflict, "form_changed", "The form changed. Reload it before submitting.")
	case errors.Is(err, captcha.ErrRejected), errors.Is(err, forms.ErrCaptchaReplay):
		middleware.WriteErrorDetails(w, http.StatusBadRequest, "validation_failed", "Check your answers.", map[string]string{"captcha_token": "Complete the verification and try again."})
	case errors.Is(err, store.ErrNotFound):
		h.writeError(w, http.StatusNotFound, "form_not_found", "The requested form was not found.")
	case errors.As(err, &invalid):
		middleware.WriteErrorDetails(w, http.StatusBadRequest, "validation_failed", "Check your answers.", invalid.Fields)
	default:
		h.serverError(w, err)
	}
}

func (h *Handler) publicForm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	form, err := h.forms.GetPublic(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.formError(w, err)
		return
	}
	key := h.captcha.SiteKey(form.CaptchaProvider)
	if form.CaptchaProvider != "" && key == "" {
		h.formError(w, captcha.ErrUnavailable)
		return
	}
	h.writeData(w, r, http.StatusOK, "no-store", struct {
		forms.Definition
		SiteKey string `json:"captcha_site_key,omitempty"`
	}{Definition: form, SiteKey: key})
}

const maxFormSubmissionBytes = 256 << 10

func (h *Handler) submitForm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.formAttempts.AllowRequest(w, middleware.ClientIP(r, h.trustedProxies)) {
		return
	}
	var input struct {
		Values       map[string]json.RawMessage `json:"values"`
		Website      string                     `json:"website"`
		CaptchaToken string                     `json:"captcha_token"`
	}
	if !middleware.ReadJSON(w, r, &input, maxFormSubmissionBytes) {
		return
	}
	slug := r.PathValue("slug")
	form, err := h.forms.GetPublic(r.Context(), slug)
	if err != nil {
		h.formError(w, err)
		return
	}
	if strings.TrimSpace(input.Website) == "" {
		if input.Values == nil {
			h.formError(w, &forms.ValidationError{Fields: map[string]string{"values": "Provide a JSON object with your answers."}})
			return
		}
		digest := ""
		if form.CaptchaProvider != "" {
			if err := h.verifyFormCaptcha(r, form.CaptchaProvider, input.CaptchaToken); err != nil {
				h.formError(w, err)
				return
			}
			sum := sha256.Sum256([]byte(form.CaptchaProvider + "\x00" + input.CaptchaToken))
			digest = hex.EncodeToString(sum[:])
		}
		if _, err := h.forms.SubmitVerified(r.Context(), slug, input.Values, form.CaptchaProvider, digest); err != nil {
			h.formError(w, err)
			return
		}
	}
	h.writeData(w, r, http.StatusCreated, "no-store", map[string]bool{"submitted": true})
}

func (h *Handler) SetFormCaptcha(v *captcha.Verifier, publicURL string, corsOrigins []string) {
	h.captcha = v
	h.captchaOrigins = append([]string{publicURL}, corsOrigins...)
}

func (h *Handler) verifyFormCaptcha(r *http.Request, provider, token string) error {
	var hosts []string
	if provider == captcha.Turnstile {
		settings, err := store.GetSettings(r.Context(), h.db)
		if err != nil {
			return captcha.ErrUnavailable
		}
		hosts = append(hosts, h.captchaOrigins...)
		hosts = append(hosts, settings.SiteURL)
		hosts = append(hosts, settings.CORSOrigins...)
		// A local developer may have no configured CMS URL yet. Never derive
		// an externally trusted hostname from an untrusted Host header.
		u := url.URL{Host: r.Host}
		peer := net.ParseIP(middleware.ClientIP(r, h.trustedProxies))
		host := u.Hostname()
		if peer.IsLoopback() && (strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()) {
			hosts = append(hosts, "http://"+r.Host)
		}
	}
	allowed := func(host string) bool {
		for _, origin := range hosts {
			u, err := url.Parse(origin)
			if err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && strings.EqualFold(u.Hostname(), host) {
				return true
			}
		}
		return false
	}
	return h.captcha.Verify(r.Context(), provider, token, middleware.ClientIP(r, h.trustedProxies), allowed)
}
