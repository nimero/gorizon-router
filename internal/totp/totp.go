// Package totp implements RFC 6238 one-time passwords as authenticator apps
// expect them, plus the single-use recovery codes for a lost device.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	// Digits is the length of a generated code.
	Digits = 6
	// Period is how long one code stays current.
	Period = 30 * time.Second

	secretBytes   = 20
	recoveryBytes = 7
	recoveryChars = 10
	// skew accepts one step on each side, which covers a phone clock that is
	// slightly off and a code typed as it expired.
	skew = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random shared secret in base32.
func NewSecret() (string, error) {
	buf := make([]byte, secretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("totp: read random secret: %w", err)
	}
	return encoding.EncodeToString(buf), nil
}

// Code returns the code for one time step.
func Code(secret string, step int64) (string, error) {
	key, err := encoding.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", fmt.Errorf("totp: decode secret: %w", err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	// HMAC-SHA1 is the algorithm authenticator apps implement; the weakness of
	// SHA-1 collisions does not apply to HMAC.
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", Digits, value%1_000_000), nil
}

// Step returns the time step that contains the moment.
func Step(at time.Time) int64 { return at.Unix() / int64(Period/time.Second) }

// Match finds the step near now whose code equals the input. Only steps after
// lastStep count, so a code observed once cannot be replayed.
func Match(secret, code string, now time.Time, lastStep int64) (int64, bool) {
	if !IsCode(code) {
		return 0, false
	}
	current := Step(now)
	for step := current - skew; step <= current+skew; step++ {
		if step <= lastStep {
			continue
		}
		want, err := Code(secret, step)
		if err != nil {
			return 0, false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// IsCode reports whether the input has the shape of a generated code.
func IsCode(input string) bool {
	if len(input) != Digits {
		return false
	}
	for _, r := range input {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// URI builds the otpauth link that authenticator apps read from a QR code.
func URI(secret, issuer, account string) string {
	query := url.Values{}
	query.Set("secret", secret)
	query.Set("issuer", issuer)
	return "otpauth://totp/" + url.PathEscape(issuer) + ":" + url.PathEscape(account) + "?" + query.Encode()
}

// NewRecoveryCodes returns count codes to show once and their hashes to store.
func NewRecoveryCodes(count int) (codes, hashes []string, err error) {
	for range count {
		buf := make([]byte, recoveryBytes)
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, fmt.Errorf("totp: read random recovery code: %w", err)
		}
		raw := strings.ToLower(encoding.EncodeToString(buf))[:recoveryChars]
		codes = append(codes, raw[:recoveryChars/2]+"-"+raw[recoveryChars/2:])
		hashes = append(hashes, hashRecovery(raw))
	}
	return codes, hashes, nil
}

// MatchRecovery returns the index of the stored hash the input satisfies. The
// separator, spaces and letter case are ignored.
func MatchRecovery(hashes []string, input string) (int, bool) {
	raw := strings.ToLower(strings.NewReplacer("-", "", " ", "").Replace(input))
	if len(raw) != recoveryChars {
		return 0, false
	}
	want := []byte(hashRecovery(raw))
	found := -1
	for index, hash := range hashes {
		if subtle.ConstantTimeCompare(want, []byte(hash)) == 1 {
			found = index
		}
	}
	return found, found >= 0
}

func hashRecovery(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
