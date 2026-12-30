package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SachinD6/upzo/internal/model"
)

func TestRequireRoleMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	handler := requireRole(ok)

	cases := []struct {
		role   string
		method string
		path   string
		want   int
	}{
		// Viewer: read-only, except logout and own 2FA.
		{"viewer", http.MethodGet, "/api/v1/monitors", http.StatusOK},
		{"viewer", http.MethodGet, "/api/v1/overview", http.StatusOK},
		{"viewer", http.MethodPost, "/api/v1/monitors", http.StatusForbidden},
		{"viewer", http.MethodPut, "/api/v1/monitors/some-id", http.StatusForbidden},
		{"viewer", http.MethodDelete, "/api/v1/monitors/some-id", http.StatusForbidden},
		{"viewer", http.MethodPost, "/api/v1/auth/logout", http.StatusOK},
		{"viewer", http.MethodPost, "/api/v1/auth/2fa/setup", http.StatusOK},
		{"viewer", http.MethodPost, "/api/v1/auth/2fa/enable", http.StatusOK},
		{"viewer", http.MethodPost, "/api/v1/auth/2fa/disable", http.StatusOK},
		{"viewer", http.MethodPost, "/api/v1/auth/2fa/verify", http.StatusForbidden},
		{"viewer", http.MethodGet, "/api/v1/users", http.StatusForbidden},

		// Member: manages dashboard resources, but not users, API keys, or probe tokens.
		{"member", http.MethodGet, "/api/v1/monitors", http.StatusOK},
		{"member", http.MethodPost, "/api/v1/monitors", http.StatusOK},
		{"member", http.MethodDelete, "/api/v1/incidents/some-id", http.StatusOK},
		{"member", http.MethodGet, "/api/v1/users", http.StatusForbidden},
		{"member", http.MethodPost, "/api/v1/users", http.StatusForbidden},
		{"member", http.MethodDelete, "/api/v1/users/some-id", http.StatusForbidden},
		{"member", http.MethodGet, "/api/v1/api-keys", http.StatusOK},
		{"member", http.MethodPost, "/api/v1/api-keys", http.StatusForbidden},
		{"member", http.MethodDelete, "/api/v1/api-keys/some-id", http.StatusForbidden},
		{"member", http.MethodGet, "/api/v1/probes", http.StatusOK},
		{"member", http.MethodPost, "/api/v1/probes", http.StatusForbidden},
		{"member", http.MethodDelete, "/api/v1/probes/some-id", http.StatusForbidden},

		// Admin: everything.
		{"admin", http.MethodGet, "/api/v1/users", http.StatusOK},
		{"admin", http.MethodPost, "/api/v1/users", http.StatusOK},
		{"admin", http.MethodDelete, "/api/v1/users/some-id", http.StatusOK},
		{"admin", http.MethodPost, "/api/v1/api-keys", http.StatusOK},
		{"admin", http.MethodPost, "/api/v1/probes", http.StatusOK},

		// Unknown roles fall back to read-only.
		{"", http.MethodGet, "/api/v1/monitors", http.StatusOK},
		{"", http.MethodPost, "/api/v1/monitors", http.StatusForbidden},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		user := model.User{Role: tc.role}
		req = req.WithContext(context.WithValue(req.Context(), userContextKey, user))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s as role %q: got %d, want %d", tc.method, tc.path, tc.role, rec.Code, tc.want)
		}
	}
}

func TestRouterMountsUserAnd2FARoutes(t *testing.T) {
	srv := NewServer(Options{})
	for _, tc := range []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{http.MethodPost, "/api/v1/auth/2fa/setup", "", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/auth/2fa/verify", `{}`, http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/users", "", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/users", `{}`, http.StatusUnauthorized},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s without auth: got %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}
