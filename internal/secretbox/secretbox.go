// Package secretbox encrypts credentials at rest with AES-256-GCM.
//
// The key comes from GORIZON_MASTER_KEY: 64 hex characters are decoded to 32
// bytes; a longer passphrase is hashed with SHA-256. Nothing is ever written
// to disk, so a missing key is a startup error, not a silent fallback.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// Prefix marks an encrypted value. Stored values without it are legacy
// plaintext and are re-encrypted on the next startup.
const Prefix = "enc:v1:"

// MinKeyLength is the shortest accepted master key in characters.
const MinKeyLength = 32

var (
	// ErrMissing means GORIZON_MASTER_KEY is not set.
	ErrMissing = errors.New("GORIZON_MASTER_KEY is not set")
	// ErrShort means the key is shorter than MinKeyLength characters.
	ErrShort = fmt.Errorf("GORIZON_MASTER_KEY must be at least %d characters", MinKeyLength)
	// ErrWrongKey means the key cannot open an existing ciphertext.
	ErrWrongKey = errors.New("GORIZON_MASTER_KEY does not match this database")
)

// Box seals and opens secrets with one AES-256-GCM key.
type Box struct {
	aead cipher.AEAD
}

// New builds a Box from the raw environment value.
func New(raw string) (*Box, error) {
	key, err := parseKey(raw)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secretbox: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox: gcm: %w", err)
	}
	return &Box{aead: aead}, nil
}

func parseKey(raw string) ([]byte, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, ErrMissing
	}
	if len(value) == 64 {
		if decoded, err := hex.DecodeString(value); err == nil {
			return decoded, nil
		}
	}
	if len(value) < MinKeyLength {
		return nil, ErrShort
	}
	sum := sha256.Sum256([]byte(value))
	return sum[:], nil
}

// Seal encrypts one value and returns the stored representation.
func (b *Box) Seal(plain string) (string, error) {
	if b == nil || b.aead == nil {
		return "", errors.New("secretbox: box is not configured")
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("secretbox: nonce: %w", err)
	}
	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)
	return Prefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

// Open decrypts a stored value. A value without the prefix is returned
// unchanged so a database written before encryption keeps working until the
// startup migration rewrites it.
func (b *Box) Open(stored string) (string, error) {
	if !IsSealed(stored) {
		return stored, nil
	}
	if b == nil || b.aead == nil {
		return "", errors.New("secretbox: encrypted value found but no master key is configured")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(stored, Prefix))
	if err != nil {
		return "", fmt.Errorf("secretbox: decode: %w", err)
	}
	nonceSize := b.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("secretbox: ciphertext is truncated")
	}
	plain, err := b.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", ErrWrongKey
	}
	return string(plain), nil
}

// IsSealed reports whether a stored value carries the encryption prefix.
func IsSealed(value string) bool {
	return strings.HasPrefix(value, Prefix)
}
