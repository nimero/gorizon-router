// Package requestid resolves or generates a per-request correlation id. The
// generated value is ULID-like: a millisecond timestamp and 80 random bits in
// Crockford base32.
package requestid

import (
	"context"
	"crypto/rand"
	"sync/atomic"
	"time"
)

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

type contextKey struct{}

var fallback atomic.Uint64

// New returns a 26-character ULID-like identifier.
func New() string {
	var random [10]byte
	if _, err := rand.Read(random[:]); err != nil {
		value := fallback.Add(1)
		for i := 0; i < 8; i++ {
			random[9-i] = byte(value >> (8 * i))
		}
	}
	var out [26]byte
	encodeTimestamp(uint64(time.Now().UnixMilli()), out[:10])
	encodeRandom(random[:], out[10:])
	return string(out[:])
}

func encodeTimestamp(value uint64, dst []byte) {
	for i := len(dst) - 1; i >= 0; i-- {
		dst[i] = alphabet[value&31]
		value >>= 5
	}
}

// encodeRandom maps 80 bits to exactly 16 base32 characters.
func encodeRandom(raw []byte, dst []byte) {
	var buffer uint64
	bits := 0
	index := 0
	for _, value := range raw {
		buffer = buffer<<8 | uint64(value)
		bits += 8
		for bits >= 5 {
			bits -= 5
			dst[index] = alphabet[(buffer>>bits)&31]
			index++
		}
	}
}

// Valid reports whether a client-provided id matches the accepted alphabet.
func Valid(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			continue
		}
		if c != '.' && c != '_' && c != '-' {
			return false
		}
	}
	return true
}

// Resolve keeps a valid client id and generates one otherwise.
func Resolve(value string) string {
	if Valid(value) {
		return value
	}
	return New()
}

// With stores the id in a request context.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, contextKey{}, id)
}

// From returns the stored id or an empty string.
func From(ctx context.Context) string {
	id, _ := ctx.Value(contextKey{}).(string)
	return id
}
