package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireAPIToken(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	tests := []struct {
		name string
		token string
		path string
		method string
		auth string
		want int
	}{
		{name: "health bypass", path: "/healthz", want: http.StatusNoContent},
		{name: "OAuth GET callback bypasses bearer header and validates state in handler", path: "/api/v1/oauth/google/callback", method: http.MethodGet, want: http.StatusNoContent},
		{name: "OAuth callback POST is not exempt", token: "secret-token", path: "/api/v1/oauth/google/callback", method: http.MethodPost, want: http.StatusUnauthorized},
		{name: "missing configured token fails closed", path: "/api/v1/jobs", want: http.StatusServiceUnavailable},
		{name: "missing bearer header", token: "secret-token", path: "/api/v1/jobs", want: http.StatusUnauthorized},
		{name: "wrong bearer token", token: "secret-token", path: "/api/v1/jobs", auth: "Bearer wrong", want: http.StatusUnauthorized},
		{name: "valid bearer token", token: "secret-token", path: "/api/v1/jobs", auth: "Bearer secret-token", want: http.StatusNoContent},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := requireAPIToken(next, test.token)
			method := test.method
			if method == "" { method = http.MethodGet }
			req := httptest.NewRequest(method, test.path, nil)
			if test.auth != "" {
				req.Header.Set("Authorization", test.auth)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, test.want, rec.Body.String())
			}
		})
	}
}
