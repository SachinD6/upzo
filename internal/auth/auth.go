package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	// SessionCookieName is the HttpOnly cookie carrying the opaque session token.
	SessionCookieName = "upzo_session"

	// DefaultSessionTTL is how long a dashboard login session remains valid.
	DefaultSessionTTL = 30 * 24 * time.Hour

	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024 // 64 MiB
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16
)

var (
	ErrInvalidHash  = errors.New("invalid password hash format")
	ErrWeakPassword = errors.New("password must be at least 8 characters")
	ErrInvalidToken = errors.New("invalid token")
)

// HashPassword hashes a plaintext password with Argon2id and a random 16-byte salt.
func HashPassword(password string) (string, error) {
	if len(password) < 8 {
		return "", ErrWeakPassword
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	encoded := fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonTime,
		argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	)
	return encoded, nil
}

// VerifyPassword compares a plaintext password against an Argon2id encoded hash
// in constant time.
func VerifyPassword(password, encodedHash string) (bool, error) {
	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, ErrInvalidHash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidHash
	}

	var mem, iter uint32
	var threads uint8
	params := strings.Split(parts[3], ",")
	if len(params) != 3 {
		return false, ErrInvalidHash
	}
	for _, p := range params {
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			return false, ErrInvalidHash
		}
		switch kv[0] {
		case "m":
			v, err := strconv.ParseUint(kv[1], 10, 32)
			if err != nil {
				return false, ErrInvalidHash
			}
			mem = uint32(v)
		case "t":
			v, err := strconv.ParseUint(kv[1], 10, 32)
			if err != nil {
				return false, ErrInvalidHash
			}
			iter = uint32(v)
		case "p":
			v, err := strconv.ParseUint(kv[1], 10, 8)
			if err != nil {
				return false, ErrInvalidHash
			}
			threads = uint8(v)
		default:
			return false, ErrInvalidHash
		}
	}

	if mem == 0 || iter == 0 || threads == 0 {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrInvalidHash
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, ErrInvalidHash
	}

	computed := argon2.IDKey([]byte(password), salt, iter, mem, threads, uint32(len(expectedHash)))
	if subtle.ConstantTimeCompare(expectedHash, computed) == 1 {
		return true, nil
	}
	return false, nil
}

// HashToken returns the SHA-256 digest of an opaque token for database storage.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// GenerateSessionToken returns a cryptographically random opaque session token
// and its SHA-256 hash.
func GenerateSessionToken() (token string, hash []byte, err error) {
	b, err := randomBytes(32)
	if err != nil {
		return "", nil, err
	}
	token = "upz_sess_" + base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token), nil
}

// GenerateAPIKey returns a formatted API key (upz_key_<short>_<secret>),
// its display prefix, and its SHA-256 hash for DB storage.
func GenerateAPIKey() (token, prefix string, hash []byte, err error) {
	shortBytes, err := randomBytes(4)
	if err != nil {
		return "", "", nil, err
	}
	secretBytes, err := randomBytes(24)
	if err != nil {
		return "", "", nil, err
	}
	short := hex.EncodeToString(shortBytes)
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	prefix = "upz_key_" + short
	token = prefix + "_" + secret
	return token, prefix, HashToken(token), nil
}

// GenerateProbeToken returns a formatted probe agent token (upz_probe_<short>_<secret>)
// and its SHA-256 hash.
func GenerateProbeToken() (token string, hash []byte, err error) {
	shortBytes, err := randomBytes(4)
	if err != nil {
		return "", nil, err
	}
	secretBytes, err := randomBytes(24)
	if err != nil {
		return "", nil, err
	}
	short := hex.EncodeToString(shortBytes)
	secret := base64.RawURLEncoding.EncodeToString(secretBytes)
	token = "upz_probe_" + short + "_" + secret
	return token, HashToken(token), nil
}

// GenerateHeartbeatToken returns a URL-safe heartbeat token (upz_hb_<hex>).
func GenerateHeartbeatToken() (string, error) {
	b, err := randomBytes(16)
	if err != nil {
		return "", err
	}
	return "upz_hb_" + hex.EncodeToString(b), nil
}

// SetSessionCookie writes the HttpOnly session cookie to the HTTP response.
func SetSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearSessionCookie expires and removes the session cookie.
func ClearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ExtractSessionToken reads the session token from the upzo_session cookie.
func ExtractSessionToken(r *http.Request) (string, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return "", false
	}
	return strings.TrimSpace(c.Value), true
}

// ExtractBearerToken extracts a Bearer token from the Authorization header.
func ExtractBearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", false
	}
	parts := strings.SplitN(h, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	tok := strings.TrimSpace(parts[1])
	if tok == "" {
		return "", false
	}
	return tok, true
}

func randomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("crypto/rand: %w", err)
	}
	return b, nil
}
