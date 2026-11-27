package ratelimit

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterRejectsRequestsOverWindowLimit(t *testing.T) {
	limiter := New(1000)
	for range 2 {
		if allowed, _ := limiter.Allow("user:1", 2, time.Minute); !allowed {
			t.Fatal("request below the limit was rejected")
		}
	}
	if allowed, retry := limiter.Allow("user:1", 2, time.Minute); allowed || retry <= 0 {
		t.Fatalf("request over the limit was not rejected: allowed=%v retry=%s", allowed, retry)
	}
}

func TestClientIPDoesNotTrustForwardedHeaders(t *testing.T) {
	request := httptest.NewRequest("GET", "/", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	request.Header.Set("X-Forwarded-For", "203.0.113.20")
	if got := ClientIP(request); got != "192.0.2.10" {
		t.Fatalf("unexpected client IP: %s", got)
	}
}
