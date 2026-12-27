package api

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/SachinD6/upzo/internal/config"
)

func TestStatusAccessCookieSigning(t *testing.T) {
	s := &Server{cfg: config.Config{}}
	rec := httptest.NewRecorder()
	s.setStatusAccessCookie(rec, "acme", "hash-a")
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %d", len(cookies))
	}
	req := httptest.NewRequest("GET", "/api/v1/public/status/acme", nil)
	req.AddCookie(cookies[0])
	if !s.hasStatusAccess(req, "acme", "hash-a") {
		t.Fatal("expected valid cookie for matching slug and password hash")
	}
	if s.hasStatusAccess(req, "other", "hash-a") {
		t.Fatal("cookie must not unlock a different status page")
	}
	if s.hasStatusAccess(req, "acme", "hash-b") {
		t.Fatal("cookie must become invalid when the password changes")
	}
	req2 := httptest.NewRequest("GET", "/", nil)
	req2.Header.Set("Cookie", statusCookieName("acme")+"="+cookies[0].Value+"tampered")
	if s.hasStatusAccess(req2, "acme", "hash-a") {
		t.Fatal("tampered cookie must be rejected")
	}
}

func TestStatusAccessCookieExpires(t *testing.T) {
	expired := time.Now().Add(-time.Hour).Unix()
	value := "1." + statusAccessSignature("acme", "hash", expired)
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Cookie", statusCookieName("acme")+"="+value)
	s := &Server{cfg: config.Config{}}
	if s.hasStatusAccess(req, "acme", "hash") {
		t.Fatal("expired access cookie must be rejected")
	}
}
