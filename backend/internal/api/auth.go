package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

// NewAuthMiddleware requires independent, non-empty credentials for operator
// and analytics clients. Credentials are compared in constant time.
func NewAuthMiddleware(operatorKey, analyticsKey string) (func(http.Handler) http.Handler, error) {
	if strings.TrimSpace(operatorKey) == "" || strings.TrimSpace(analyticsKey) == "" {
		return nil, errors.New("OPERATOR_API_KEY and ANALYTICS_API_KEY must both be configured")
	}
	if secureEqual(operatorKey, analyticsKey) {
		return nil, errors.New("operator and analytics API keys must be different")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
				next.ServeHTTP(w, r)
				return
			}
			if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
				next.ServeHTTP(w, r)
				return
			}

			provided := bearerToken(r.Header.Get("Authorization"))
			operatorMatch := secureEqual(provided, operatorKey)
			analyticsMatch := secureEqual(provided, analyticsKey)
			role := "unauthorized"
			if provided != "" && operatorMatch {
				role = "operator"
			} else if provided != "" && analyticsMatch {
				role = "analytics"
			}

			if role == "unauthorized" {
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, http.StatusUnauthorized, "authentication_required")
				return
			}
			if role == "analytics" && !analyticsRouteAllowed(r.Method, r.URL.Path) {
				writeError(w, http.StatusForbidden, "insufficient_role")
				return
			}
			if role == "operator" && r.Method == http.MethodPost && r.URL.Path == "/api/v1/predictions" {
				writeError(w, http.StatusForbidden, "insufficient_role")
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

func bearerToken(header string) string {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func secureEqual(left, right string) bool {
	leftHash := sha256.Sum256([]byte(left))
	rightHash := sha256.Sum256([]byte(right))
	return subtle.ConstantTimeCompare(leftHash[:], rightHash[:]) == 1
}

func analyticsRouteAllowed(method, path string) bool {
	if method == http.MethodPost && path == "/api/v1/predictions" {
		return true
	}
	if method == http.MethodGet && path == "/api/v1/machines" {
		return true
	}
	return method == http.MethodGet &&
		strings.HasPrefix(path, "/api/v1/machines/") &&
		strings.HasSuffix(path, "/telemetry")
}
