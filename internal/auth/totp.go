package auth

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriod    = 30
	totpDigits    = 6
	totpSecretLen = 20
	TOTPIssuer    = "Upzo"

	// PendingLoginTTL bounds how long a password-verified login may wait for its second factor.
	PendingLoginTTL = 10 * time.Minute
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret returns a new random base32 secret for a TOTP authenticator.
func GenerateTOTPSecret() (string, error) {
	b, err := randomBytes(totpSecretLen)
	if err != nil {
		return "", err
	}
	return base32.StdEncoding.EncodeToString(b), nil
}

// OTPAuthURL builds the otpauth:// provisioning URI for the given secret.
func OTPAuthURL(account, secret string) string {
	issuer := TOTPIssuer
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(strings.TrimSpace(account)) + "?" + q.Encode()
}

// TOTPCode returns the 6-digit code for secret at time t.
func TOTPCode(secret string, t time.Time) (string, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}
	return hotpCode(key, uint64(t.Unix()/totpPeriod)), nil
}

// VerifyTOTP reports whether code matches secret at t, allowing one period of clock drift either way.
func VerifyTOTP(secret, code string, t time.Time) bool {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return false
	}
	code = strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code))
	if len(code) != totpDigits {
		return false
	}
	counter := t.Unix() / totpPeriod
	for _, c := range []int64{counter - 1, counter, counter + 1} {
		if c < 0 {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(hotpCode(key, uint64(c))), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

func hotpCode(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	binaryCode := (uint32(sum[offset])&0x7f)<<24 | (uint32(sum[offset+1])&0xff)<<16 | (uint32(sum[offset+2])&0xff)<<8 | (uint32(sum[offset+3]) & 0xff)
	return fmt.Sprintf("%06d", binaryCode%1_000_000)
}

func decodeTOTPSecret(secret string) ([]byte, error) {
	s := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	s = strings.TrimRight(s, "=")
	if s == "" {
		return nil, fmt.Errorf("empty totp secret")
	}
	if m := len(s) % 8; m != 0 {
		s += strings.Repeat("=", 8-m)
	}
	key, err := base32.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("decode totp secret: %w", err)
	}
	return key, nil
}

// GeneratePendingLoginToken returns a short-lived opaque token handed to a client
// that passed the password step and still owes its second factor.
func GeneratePendingLoginToken() (token string, hash []byte, err error) {
	b, err := randomBytes(32)
	if err != nil {
		return "", nil, err
	}
	token = "upz_2fa_" + base32NoPad.EncodeToString(b)
	return token, HashToken(token), nil
}
