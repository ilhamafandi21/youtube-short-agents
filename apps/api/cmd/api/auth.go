package main

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// requireAPIToken protects every API route except the liveness endpoint.
// An empty configured token fails closed instead of silently disabling auth.
func requireAPIToken(next http.Handler, configuredToken string) http.Handler {
	configuredToken = strings.TrimSpace(configuredToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Google OAuth redirects back without the platform Bearer header; the callback validates its one-time, expiring state.
		if r.URL.Path == "/healthz" || (r.URL.Path == "/api/v1/oauth/google/callback" && r.Method == http.MethodGet) {
			next.ServeHTTP(w, r)
			return
		}
		if configuredToken == "" {
			writeError(w, http.StatusServiceUnavailable, "API_AUTH_TOKEN belum dikonfigurasi")
			return
		}
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			writeError(w, http.StatusUnauthorized, "Bearer token wajib disertakan")
			return
		}
		provided := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(configuredToken)) != 1 {
			writeError(w, http.StatusUnauthorized, "token API tidak valid")
			return
		}
		next.ServeHTTP(w, r)
	})
}
