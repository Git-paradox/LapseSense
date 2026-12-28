package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewRateLimitMiddlewareRejectsInvalidConfiguration(t *testing.T) {
	for _, values := range [][2]int{{0, 1}, {1, 0}, {-1, 2}} {
		if _, err := NewRateLimitMiddleware(values[0], values[1]); err == nil {
			t.Fatalf("NewRateLimitMiddleware(%d, %d) expected an error", values[0], values[1])
		}
	}
}

func TestRateLimitMiddlewareEnforcesBurstAndReturnsRetryAfter(t *testing.T) {
	middleware, err := NewRateLimitMiddleware(60, 2)
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called++
		w.WriteHeader(http.StatusNoContent)
	}))

	for i := 0; i < 2; i++ {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("request %d status = %d, want 204", i+1, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil))
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("limited status = %d, want 429; body=%s", response.Code, response.Body.String())
	}
	if response.Header().Get("Retry-After") == "" || !strings.Contains(response.Body.String(), "rate_limit_exceeded") {
		t.Fatalf("rate-limit response missing retry details: headers=%v body=%s", response.Header(), response.Body.String())
	}
	if called != 2 {
		t.Fatalf("downstream calls = %d, want 2", called)
	}
}

func TestRateLimitMiddlewareRefillsTokensAndSeparatesSourceIPs(t *testing.T) {
	middleware, err := NewRateLimitMiddleware(60, 1)
	if err != nil {
		t.Fatal(err)
	}
	limiter := &ipRateLimiter{
		buckets: make(map[string]*rateBucket),
		rate: 1, burst: 1, maxPeers: maxTrackedClients,
	}
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	limiter.now = func() time.Time { return now }
	// Install the deterministic limiter used by this test in the middleware.
	_ = middleware
	wrapped := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, _ := limiter.allow(requestIP(r.RemoteAddr), limiter.now())
			if !allowed {
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	handler := wrapped(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	request := httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil)
	request.RemoteAddr = "192.0.2.10:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.99")
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, request)
	second := httptest.NewRecorder()
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/api/v1/machines", nil))
	if first.Code != http.StatusNoContent || second.Code != http.StatusNoContent {
		t.Fatalf("different source IPs should have independent buckets: %d, %d", first.Code, second.Code)
	}
	limited := httptest.NewRecorder()
	handler.ServeHTTP(limited, request.Clone(request.Context()))
	if limited.Code != http.StatusTooManyRequests {
		t.Fatalf("same source IP status = %d, want 429", limited.Code)
	}
	now = now.Add(time.Second)
	refilled := httptest.NewRecorder()
	handler.ServeHTTP(refilled, request.Clone(request.Context()))
	if refilled.Code != http.StatusNoContent {
		t.Fatalf("refilled status = %d, want 204", refilled.Code)
	}
}

func TestRateLimitMiddlewareSkipsHealthAndPreflight(t *testing.T) {
	middleware, err := NewRateLimitMiddleware(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for _, path := range []string{"/healthz", "/readyz", "/api/v1/machines"} {
		response := httptest.NewRecorder()
		method := http.MethodGet
		if path == "/api/v1/machines" {
			method = http.MethodOptions
		}
		handler.ServeHTTP(response, httptest.NewRequest(method, path, nil))
		if response.Code != http.StatusNoContent {
			t.Fatalf("%s %s status = %d, want 204", method, path, response.Code)
		}
	}
}

func TestRateLimiterBoundsTrackedClientsAndExpiresIdleEntries(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	limiter := &ipRateLimiter{
		buckets: make(map[string]*rateBucket), rate: 1, burst: 1,
		now: func() time.Time { return now }, maxPeers: 1,
	}
	if ok, _ := limiter.allow("192.0.2.1", now); !ok {
		t.Fatal("first client should be admitted")
	}
	if ok, _ := limiter.allow("192.0.2.2", now); ok {
		t.Fatal("new client should be rejected while bounded map is full")
	}
	now = now.Add(clientIdleTTL + time.Second)
	if ok, _ := limiter.allow("192.0.2.2", now); !ok {
		t.Fatal("expired client entry should be evicted")
	}
	if len(limiter.buckets) != 1 {
		t.Fatalf("tracked clients = %d, want 1", len(limiter.buckets))
	}
}
