package auth

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=") {
		t.Fatalf("unexpected hash prefix: %s", hash)
	}

	ok, err := VerifyPassword("correct-horse-battery-staple", hash)
	if err != nil {
		t.Fatalf("VerifyPassword error: %v", err)
	}
	if !ok {
		t.Fatalf("expected valid password to verify true")
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil {
		t.Fatalf("VerifyPassword wrong password error: %v", err)
	}
	if ok {
		t.Fatalf("expected wrong password to verify false")
	}

	if _, err := HashPassword("short"); err != ErrWeakPassword {
		t.Fatalf("expected ErrWeakPassword, got %v", err)
	}
}

func TestVerifyPasswordInvalidHash(t *testing.T) {
	if _, err := VerifyPassword("anything", "not-a-valid-hash"); err != ErrInvalidHash {
		t.Fatalf("expected ErrInvalidHash, got %v", err)
	}
}

func TestTokenGenerationAndHashing(t *testing.T) {
	sessTok, sessHash, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("GenerateSessionToken: %v", err)
	}
	if !strings.HasPrefix(sessTok, "upz_sess_") {
		t.Fatalf("unexpected session token prefix: %s", sessTok)
	}
	if !bytes.Equal(sessHash, HashToken(sessTok)) {
		t.Fatalf("session hash mismatch")
	}

	apiKey, prefix, apiHash, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey: %v", err)
	}
	if !strings.HasPrefix(prefix, "upz_key_") || !strings.HasPrefix(apiKey, prefix+"_") {
		t.Fatalf("unexpected api key format: prefix=%s key=%s", prefix, apiKey)
	}
	if !bytes.Equal(apiHash, HashToken(apiKey)) {
		t.Fatalf("api key hash mismatch")
	}

	probeTok, probeHash, err := GenerateProbeToken()
	if err != nil {
		t.Fatalf("GenerateProbeToken: %v", err)
	}
	if !strings.HasPrefix(probeTok, "upz_probe_") {
		t.Fatalf("unexpected probe token prefix: %s", probeTok)
	}
	if !bytes.Equal(probeHash, HashToken(probeTok)) {
		t.Fatalf("probe token hash mismatch")
	}

	hbTok, err := GenerateHeartbeatToken()
	if err != nil {
		t.Fatalf("GenerateHeartbeatToken: %v", err)
	}
	if !strings.HasPrefix(hbTok, "upz_hb_") {
		t.Fatalf("unexpected heartbeat token prefix: %s", hbTok)
	}
}

func TestCookieAndBearerHelpers(t *testing.T) {
	rec := httptest.NewRecorder()
	exp := time.Now().Add(time.Hour)
	SetSessionCookie(rec, "upz_sess_abc", exp, true)
	res := rec.Result()
	cookies := res.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != SessionCookieName || c.Value != "upz_sess_abc" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", c)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	tok, ok := ExtractSessionToken(req)
	if !ok || tok != "upz_sess_abc" {
		t.Fatalf("ExtractSessionToken got (%q, %v)", tok, ok)
	}

	req.Header.Set("Authorization", "Bearer upz_key_1234_secret")
	btok, ok := ExtractBearerToken(req)
	if !ok || btok != "upz_key_1234_secret" {
		t.Fatalf("ExtractBearerToken got (%q, %v)", btok, ok)
	}

	clearRec := httptest.NewRecorder()
	ClearSessionCookie(clearRec, false)
	cleared := clearRec.Result().Cookies()[0]
	if cleared.MaxAge != -1 || cleared.Value != "" {
		t.Fatalf("expected cleared cookie, got %+v", cleared)
	}
}
