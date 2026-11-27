package captcha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/config"
)

var ErrRejected = errors.New("captcha verification failed")

type Verifier struct {
	settings config.CaptchaConfig
	client   *http.Client
	endpoint string
}

type siteVerifyResponse struct {
	Success     bool      `json:"success"`
	Score       float64   `json:"score"`
	Action      string    `json:"action"`
	ChallengeAt time.Time `json:"challenge_ts"`
	Hostname    string    `json:"hostname"`
	ErrorCodes  []string  `json:"error-codes"`
}

func New(settings config.CaptchaConfig) *Verifier {
	return &Verifier{settings: settings, client: &http.Client{Timeout: 5 * time.Second}, endpoint: "https://www.google.com/recaptcha/api/siteverify"}
}

func (v *Verifier) Enabled() bool {
	return v.settings.SiteKey != "" && v.settings.SecretKey != ""
}

func (v *Verifier) SiteKey() string {
	return v.settings.SiteKey
}

func (v *Verifier) Verify(ctx context.Context, token, action, remoteIP string) error {
	if !v.Enabled() {
		if v.settings.SiteKey == "" && v.settings.SecretKey == "" {
			return nil
		}
		return errors.New("reCAPTCHA configuration is incomplete")
	}
	if strings.TrimSpace(token) == "" {
		return ErrRejected
	}
	form := url.Values{"secret": {v.settings.SecretKey}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := v.client.Do(request)
	if err != nil {
		return fmt.Errorf("verify reCAPTCHA: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("verify reCAPTCHA: Google returned %s", response.Status)
	}
	var result siteVerifyResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&result); err != nil {
		return fmt.Errorf("decode reCAPTCHA response: %w", err)
	}
	age := time.Since(result.ChallengeAt)
	hostAllowed := len(v.settings.AllowedHostnames) == 0 || slices.Contains(v.settings.AllowedHostnames, result.Hostname)
	if !result.Success || result.Action != action || result.Score < v.settings.MinimumScore || !hostAllowed || age < -15*time.Second || age > 2*time.Minute {
		return ErrRejected
	}
	return nil
}
