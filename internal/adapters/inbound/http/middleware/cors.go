package middleware

import (
	"net/http"
	"os"
	"strings"
)

// CORS adds permissive CORS headers for browser-based UIs (dev/proxy-friendly).
// Allowed origins can be restricted via QUEWE_CORS_ORIGINS (comma-separated).
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && corsAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Debug-Principal-Id, Idempotency-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func corsAllowed(origin string) bool {
	if v := strings.TrimSpace(os.Getenv("QUEWE_CORS_ORIGINS")); v != "" {
		for _, o := range strings.Split(v, ",") {
			if strings.TrimSpace(o) == origin {
				return true
			}
		}
		return false
	}
	// Default: allow localhost/127.0.0.1 origins for dev UI.
	return strings.HasPrefix(origin, "http://localhost") ||
		strings.HasPrefix(origin, "http://127.0.0.1") ||
		strings.HasPrefix(origin, "https://localhost") ||
		strings.HasPrefix(origin, "https://127.0.0.1")
}
