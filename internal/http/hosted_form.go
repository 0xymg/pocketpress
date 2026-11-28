package http

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/pocketpress/pocketpress/internal/captcha"
	"github.com/pocketpress/pocketpress/internal/content"
	"github.com/pocketpress/pocketpress/internal/forms"
	"github.com/pocketpress/pocketpress/internal/store"
	"golang.org/x/net/idna"
)

var frameHostname = regexp.MustCompile(`^[a-z0-9.-]+$`)

// frameOrigin converts a configured site URL or CORS origin into one concrete
// CSP host-source. Only the normalized origin reaches the response header.
func frameOrigin(raw string, originOnly bool) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return ""
	}
	if originOnly && (u.Path != "" && u.Path != "/" || u.ForceQuery || u.RawQuery != "" || u.Fragment != "") {
		return ""
	}
	host := u.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil && ip.Zone() == "" {
		host = ip.String()
		if ip.Is6() {
			host = "[" + host + "]"
		}
	} else {
		host, err = idna.Lookup.ToASCII(host)
		host = strings.ToLower(host)
		if err != nil || !frameHostname.MatchString(host) || strings.HasPrefix(u.Host, "[") {
			return ""
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return ""
		}
		if !(u.Scheme == "http" && n == 80 || u.Scheme == "https" && n == 443) {
			host = net.JoinHostPort(strings.Trim(host, "[]"), strconv.FormatUint(n, 10))
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return ""
	}
	return u.Scheme + "://" + host
}

// hostedForm serves the public renderer with the same bootstrap hashes as the
// admin SPA. Only this exact document route can be embedded. The resource's
// enforced frame-ancestors directive takes precedence over the SAMEORIGIN
// fallback in modern browsers (CSP Level 3, section 6.4.2.2).
func hostedForm(spa http.Handler, cfg Config, formService *forms.Service, spaCSP string) http.Handler {
	policies := map[string]string{}
	for _, provider := range cfg.FormCaptcha.Providers() {
		policies[provider.Name] = captchaDocumentPolicy(spaCSP, provider.Name)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		if slug == "" || len(slug) > content.MaxSlugLen || slug != content.Slugify(slug) || r.URL.EscapedPath() != "/f/"+slug {
			http.NotFound(w, r)
			return
		}

		sources := []string{"'self'"}
		seen := map[string]bool{}
		add := func(raw string, originOnly bool) {
			if origin := frameOrigin(raw, originOnly); origin != "" && !seen[origin] {
				sources = append(sources, origin)
				seen[origin] = true
			}
		}
		for _, origin := range cfg.CORSOrigins {
			add(origin, true)
		}
		policy := spaCSP
		if cfg.DB != nil {
			if settings, err := store.GetSettings(r.Context(), cfg.DB); err == nil {
				if len(policies) > 0 && settings.PublicAPIEnabled {
					if live, err := formService.GetPublic(r.Context(), slug); err == nil {
						if selected, ok := policies[live.CaptchaProvider]; ok {
							policy = selected
						}
					}
				}
				add(settings.SiteURL, false)
				for _, origin := range settings.CORSOrigins {
					add(origin, true)
				}
			}
		}
		policy = strings.Replace(policy, "frame-ancestors 'none'", "frame-ancestors "+strings.Join(sources, " "), 1)
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.Header().Set("Cache-Control", "no-store")
		spa.ServeHTTP(w, r)
	})
}

// Provider domains are fixed here. Form data only selects a known provider
// and never contributes arbitrary script or connection origins to the policy.
func captchaDocumentPolicy(policy, provider string) string {
	const turnstile = "https://challenges.cloudflare.com"
	const hcaptcha = "https://hcaptcha.com https://*.hcaptcha.com"
	switch provider {
	case captcha.Turnstile:
		policy = strings.Replace(policy, "script-src 'self'", "script-src 'self' "+turnstile, 1)
		return policy + "; frame-src 'self' " + turnstile
	case captcha.HCaptcha:
		for _, directive := range []string{"script-src", "style-src", "connect-src"} {
			prefix := directive + " 'self'"
			policy = strings.Replace(policy, prefix, prefix+" "+hcaptcha, 1)
		}
		return policy + "; frame-src 'self' " + hcaptcha
	default:
		return policy
	}
}
