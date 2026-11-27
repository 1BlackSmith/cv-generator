package captcha

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
)

func TestVerifierChecksActionScoreAndHostname(t *testing.T) {
	challenge := time.Now().UTC().Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(response, `{"success":true,"score":0.9,"action":"register","challenge_ts":%q,"hostname":"folio.example"}`, challenge)
	}))
	defer server.Close()
	verifier := New(config.CaptchaConfig{
		SiteKey: "site", SecretKey: "secret", MinimumScore: 0.5, AllowedHostnames: []string{"folio.example"},
	})
	verifier.endpoint = server.URL
	if err := verifier.Verify(t.Context(), "response", "register", "192.0.2.1"); err != nil {
		t.Fatalf("valid response rejected: %v", err)
	}
	if err := verifier.Verify(t.Context(), "response", "login", "192.0.2.1"); err != ErrRejected {
		t.Fatalf("wrong action was not rejected: %v", err)
	}
}

func TestVerifierAllowsExplicitlyDisabledCaptcha(t *testing.T) {
	if err := New(config.CaptchaConfig{}).Verify(t.Context(), "", "register", ""); err != nil {
		t.Fatalf("disabled verifier returned an error: %v", err)
	}
}
