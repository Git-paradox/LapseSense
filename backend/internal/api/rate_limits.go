package api

import (
	"errors"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultRequestsPerMinute = 120
	defaultRequestBurst      = 30
	maxTrackedClients        = 10000
	clientIdleTTL            = 2 * time.Minute
)

type rateBucket struct {
	tokens    float64
	lastFill  time.Time
	lastSeen  time.Time
}

type ipRateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*rateBucket
	rate     float64
	burst    float64
	now      func() time.Time
	maxPeers int
}

// NewRateLimitMiddleware creates a bounded per-source-IP token bucket.
// Forwarding headers are deliberately ignored because this service does not
// have a trusted-proxy configuration.
func NewRateLimitMiddleware(requestsPerMinute, burst int) (func(http.Handler) http.Handler, error) {
	if requestsPerMinute < 1 || burst < 1 {
		return nil, errors.New("rate limit and burst must both be positive")
	}
	limiter := &ipRateLimiter{
		buckets:  make(map[string]*rateBucket),
		rate:     float64(requestsPerMinute) / 60,
		burst:    float64(burst),
		now:      time.Now,
		maxPeers: maxTrackedClients,
	}
	return rateLimitMiddleware(limiter), nil
}

func rateLimitMiddleware(limiter *ipRateLimiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions || r.URL.Path == "/healthz" ||
				r.URL.Path == "/readyz" || !strings.HasPrefix(r.URL.Path, "/api/v1/") {
				next.ServeHTTP(w, r)
				return
			}
			ip := requestIP(r.RemoteAddr)
			allowed, retryAfter := limiter.allow(ip, limiter.now())
			if !allowed {
				seconds := int(math.Ceil(retryAfter.Seconds()))
				if seconds < 1 {
					seconds = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(seconds))
				writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func requestIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

func (limiter *ipRateLimiter) allow(ip string, now time.Time) (bool, time.Duration) {
	limiter.mu.Lock()
	defer limiter.mu.Unlock()

	bucket, exists := limiter.buckets[ip]
	if !exists {
		if len(limiter.buckets) >= limiter.maxPeers {
			for address, candidate := range limiter.buckets {
				if now.Sub(candidate.lastSeen) > clientIdleTTL {
					delete(limiter.buckets, address)
				}
			}
			if len(limiter.buckets) >= limiter.maxPeers {
				return false, time.Second
			}
		}
		bucket = &rateBucket{tokens: limiter.burst, lastFill: now, lastSeen: now}
		limiter.buckets[ip] = bucket
	} else {
		elapsed := now.Sub(bucket.lastFill).Seconds()
		if elapsed > 0 {
			bucket.tokens = math.Min(limiter.burst, bucket.tokens+elapsed*limiter.rate)
			bucket.lastFill = now
		}
		bucket.lastSeen = now
	}

	if bucket.tokens >= 1 {
		bucket.tokens--
		return true, 0
	}
	return false, time.Duration(math.Ceil((1-bucket.tokens)/limiter.rate*float64(time.Second)))
}
