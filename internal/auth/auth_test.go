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

func TestTOTPCodeAndVerifyKnownSecret(t *testing.T) {
	// Base32 of the ASCII bytes "12345678901234567890"; at t=59s the 30s counter is 1.
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	at := time.Date(1970, 1, 1, 0, 0, 59, 0, time.UTC)

	code, err := TOTPCode(secret, at)
	if err != nil {
		t.Fatalf("TOTPCode: %v", err)
	}
	if code != "287082" {
		t.Fatalf("expected code 287082 for known secret at t=59, got %q", code)
	}
	if !VerifyTOTP(secret, code, at) {
		t.Fatalf("expected code to verify at its own timestamp")
	}
	// One period of drift either way still verifies.
	if !VerifyTOTP(secret, code, at.Add(-30*time.Second)) {
		t.Fatalf("expected code to verify one period early")
	}
	if !VerifyTOTP(secret, code, at.Add(30*time.Second)) {
		t.Fatalf("expected code to verify one period late")
	}
	if VerifyTOTP(secret, "000000", at) {
		t.Fatalf("expected wrong code to be rejected")
	}
	if VerifyTOTP(secret, code, at.Add(90*time.Second)) {
		t.Fatalf("expected code to be rejected three periods later")
	}
	if VerifyTOTP("not-base32!", code, at) {
		t.Fatalf("expected undecodable secret to be rejected")
	}
}

func TestTOTPSecretAndURL(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	if len(secret) != 32 {
		t.Fatalf("expected 32-char secret, got %q", secret)
	}
	link := OTPAuthURL("ops@example.com", secret)
	if !strings.HasPrefix(link, "otpauth://totp/Upzo:ops@example.com?") || !strings.Contains(link, "secret="+secret) {
		t.Fatalf("unexpected otpauth URL: %s", link)
	}
	now := time.Now()
	code, err := TOTPCode(secret, now)
	if err != nil || !VerifyTOTP(secret, code, now) {
		t.Fatalf("generated secret did not round-trip: code=%q err=%v", code, err)
	}
	tok, hash, err := GeneratePendingLoginToken()
	if err != nil || !strings.HasPrefix(tok, "upz_2fa_") || !bytes.Equal(hash, HashToken(tok)) {
		t.Fatalf("unexpected pending token: %q err=%v", tok, err)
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

func TestVerifyTOTPStepAndSecretEncryption(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	at := time.Date(1970, 1, 1, 0, 0, 59, 0, time.UTC)
	step, ok := VerifyTOTPStep(secret, "287 082", at)
	if !ok || step != 1 {
		t.Fatalf("expected step=1 ok=true, got step=%d ok=%v", step, ok)
	}

	// Without key: plaintext passthrough.
	t.Setenv(totpEncEnvVar, "")
	plain, err := EncryptTOTPSecret(secret)
	if err != nil || plain != secret {
		t.Fatalf("expected plaintext without key, got %q err=%v", plain, err)
	}

	// With key: AES-256-GCM envelope with prefix.
	t.Setenv(totpEncEnvVar, "super-secret-test-key-material")
	enc, err := EncryptTOTPSecret(secret)
	if err != nil {
		t.Fatalf("EncryptTOTPSecret: %v", err)
	}
	if !strings.HasPrefix(enc, totpEncPrefix) || enc == secret {
		t.Fatalf("expected encrypted envelope, got %q", enc)
	}
	dec, err := DecryptTOTPSecret(enc)
	if err != nil || dec != secret {
		t.Fatalf("DecryptTOTPSecret got %q err=%v", dec, err)
	}
	// Wrong key must fail decryption.
	t.Setenv(totpEncEnvVar, "wrong-key-material")
	if _, err := DecryptTOTPSecret(enc); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}
}
