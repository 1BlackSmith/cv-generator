package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/1BlackSmith/cv-generator/internal/auth"
	"github.com/1BlackSmith/cv-generator/internal/ratelimit"
)

func (h *Handler) limitIP(scope string, limit int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		key := "ip:" + scope + ":" + ratelimit.ClientIP(request)
		if allowed, retry := h.limiter.Allow(key, limit, window); !allowed {
			ratelimit.Reject(response, retry)
			return
		}
		next(response, request)
	}
}

func (h *Handler) limitUser(scope string, limit int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		user := request.Context().Value(userContextKey{}).(auth.User)
		if allowed, retry := h.limiter.Allow("user:"+scope+":"+user.ID, limit, window); !allowed {
			ratelimit.Reject(response, retry)
			return
		}
		next(response, request)
	}
}

func (h *Handler) limitWeb(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if !strings.HasPrefix(request.URL.Path, "/api/") || request.URL.Path == "/api/health" {
			next.ServeHTTP(response, request)
			return
		}
		key := "ip:web:" + ratelimit.ClientIP(request)
		if allowed, retry := h.limiter.Allow(key, h.rateSettings.WebPerMinute, time.Minute); !allowed {
			ratelimit.Reject(response, retry)
			return
		}
		next.ServeHTTP(response, request)
	})
}
