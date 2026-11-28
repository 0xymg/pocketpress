package app

import (
	"strings"
	"testing"
)

func TestFormCaptchaConfiguration(t *testing.T) {
	for _, prefix := range []string{"PP_TURNSTILE_", "PP_HCAPTCHA_"} {
		e := map[string]string{prefix + "SITE_KEY": "public-site"}
		config := LoadConfig(fakeEnv(e))
		if err := config.Validate(); err == nil || !strings.Contains(err.Error(), prefix+"SECRET_KEY") {
			t.Fatal("incomplete CAPTCHA configuration accepted")
		}
		e[prefix+"SECRET_KEY"] = "private-test-secret"
		config = LoadConfig(fakeEnv(e))
		if err := config.Validate(); err != nil {
			t.Fatal(err)
		}
		delete(e, prefix+"SITE_KEY")
		if err := LoadConfig(fakeEnv(e)).Validate(); err == nil || strings.Contains(err.Error(), "private-test-secret") {
			t.Fatal("missing site key or secret exposed in error")
		}
	}
}
