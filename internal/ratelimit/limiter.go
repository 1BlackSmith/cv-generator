package ratelimit

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type entry struct {
	count int
	reset time.Time
}

type Limiter struct {
	mu         sync.Mutex
	entries    map[string]entry
	maxEntries int
}

func New(maxEntries int) *Limiter {
	return &Limiter{entries: make(map[string]entry), maxEntries: max(maxEntries, 1000)}
}

func (l *Limiter) Allow(key string, limit int, window time.Duration) (bool, time.Duration) {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	current, exists := l.entries[key]
	if !exists || !now.Before(current.reset) {
		if len(l.entries) >= l.maxEntries {
			for existingKey, item := range l.entries {
				if !now.Before(item.reset) {
					delete(l.entries, existingKey)
				}
			}
			if len(l.entries) >= l.maxEntries {
				return false, window
			}
		}
		l.entries[key] = entry{count: 1, reset: now.Add(window)}
		return true, 0
	}
	if current.count >= limit {
		return false, time.Until(current.reset)
	}
	current.count++
	l.entries[key] = current
	return true, 0
}

func ClientIP(request *http.Request) string {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err == nil {
		return host
	}
	return request.RemoteAddr
}

func Reject(response http.ResponseWriter, retryAfter time.Duration) {
	seconds := max(int(retryAfter.Round(time.Second).Seconds()), 1)
	response.Header().Set("Retry-After", strconv.Itoa(seconds))
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(http.StatusTooManyRequests)
	_, _ = response.Write([]byte(`{"error":"Слишком много запросов. Попробуйте позже"}` + "\n"))
}
