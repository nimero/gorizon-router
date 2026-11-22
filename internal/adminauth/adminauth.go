// Package adminauth verifies the admin password and issues short-lived JWT
// session tokens. Failed logins are rate-limited per client IP.
package adminauth

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	// CookieName is the HttpOnly cookie carrying the admin session.
	CookieName = "gorizon_admin"
	// DefaultTTL is how long an admin session lives.
	DefaultTTL = 24 * time.Hour

	bruteWindow = 5 * time.Minute
	bruteLimit  = 5

	globalWindow = time.Minute
	globalLimit  = 30
	maxFailures  = 10000
)

type attempts struct {
	count int
	until time.Time
}

// sessionClaims binds a token to one generation of admin sessions.
type sessionClaims struct {
	jwt.RegisteredClaims
	Version int64 `json:"ver"`
}

// Auth holds the bcrypt hash, the JWT signing key and login counters.
type Auth struct {
	hash []byte
	key  []byte
	ttl  time.Duration
	now  func() time.Time

	version atomic.Int64

	hashMu   sync.RWMutex
	mu       sync.Mutex
	failures map[string]*attempts
	global   []time.Time
}

// New builds the authenticator. The hash must be a bcrypt digest.
func New(passwordHash, jwtKey []byte, ttl time.Duration, now func() time.Time) *Auth {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if now == nil {
		now = time.Now
	}
	return &Auth{hash: passwordHash, key: jwtKey, ttl: ttl, now: now, failures: map[string]*attempts{}}
}

func (a *Auth) TTL() time.Duration { return a.ttl }

// Login checks the password and returns a signed token on success.
func (a *Auth) Login(password string) (string, bool) {
	a.hashMu.RLock()
	hash := a.hash
	a.hashMu.RUnlock()
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return "", false
	}
	claims := sessionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "admin",
			ExpiresAt: jwt.NewNumericDate(a.now().Add(a.ttl)),
			IssuedAt:  jwt.NewNumericDate(a.now()),
		},
		Version: a.version.Load(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.key)
	if err != nil {
		return "", false
	}
	return token, true
}

// CheckPassword reports whether the password matches the stored digest.
func (a *Auth) CheckPassword(password string) bool {
	a.hashMu.RLock()
	hash := a.hash
	a.hashMu.RUnlock()
	return bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
}

// SetPasswordHash replaces the bcrypt digest. Call InvalidateSessions too
// when the change must end existing sessions.
func (a *Auth) SetPasswordHash(hash []byte) {
	copied := append([]byte(nil), hash...)
	a.hashMu.Lock()
	a.hash = copied
	a.hashMu.Unlock()
}

// SessionVersion returns the generation stamped into new tokens.
func (a *Auth) SessionVersion() int64 { return a.version.Load() }

// SetSessionVersion restores a persisted generation at startup.
func (a *Auth) SetSessionVersion(version int64) { a.version.Store(version) }

// InvalidateSessions makes every token issued before now unusable.
func (a *Auth) InvalidateSessions() int64 { return a.version.Add(1) }

// Verify reports whether a cookie token is authentic, unexpired, and from the
// current session generation.
func (a *Auth) Verify(token string) bool {
	claims := &sessionClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return a.key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithTimeFunc(a.now))
	if err != nil || !parsed.Valid {
		return false
	}
	return claims.Subject == "admin" && claims.Version == a.version.Load()
}

// Allow reports whether the IP may try to log in right now.
func (a *Auth) Allow(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.pruneLocked(now)
	return a.allowsLocked(ip, now)
}

// Reserve atomically checks the limits and books one attempt before the
// password hash runs, so a parallel burst cannot slip past the window.
func (a *Auth) Reserve(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.pruneLocked(now)
	if !a.allowsLocked(ip, now) {
		return false
	}
	state := a.failures[ip]
	if state == nil || now.After(state.until) {
		state = &attempts{until: now.Add(bruteWindow)}
		a.failures[ip] = state
	}
	state.count++
	a.global = append(a.global, now)
	return true
}

// RecordFailure counts a failed attempt inside the current window.
func (a *Auth) RecordFailure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.pruneLocked(now)
	state := a.failures[ip]
	if state == nil || now.After(state.until) {
		a.evictLocked()
		state = &attempts{until: now.Add(bruteWindow)}
		a.failures[ip] = state
	}
	state.count++
	a.global = append(a.global, now)
}

// RecordSuccess clears the failure window for the IP and releases the global
// slot booked by Reserve.
func (a *Auth) RecordSuccess(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failures, ip)
	if n := len(a.global); n > 0 {
		a.global = a.global[:n-1]
	}
}

func (a *Auth) allowsLocked(ip string, now time.Time) bool {
	if len(a.global) >= globalLimit {
		return false
	}
	state := a.failures[ip]
	if state == nil || now.After(state.until) {
		return true
	}
	return state.count < bruteLimit
}

// pruneLocked drops expired per-IP windows and global attempts outside the
// minute window, keeping both bounded under a distributed attack.
func (a *Auth) pruneLocked(now time.Time) {
	for ip, state := range a.failures {
		if now.After(state.until) {
			delete(a.failures, ip)
		}
	}
	cutoff := now.Add(-globalWindow)
	kept := a.global[:0]
	for _, at := range a.global {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	a.global = kept
}

// evictLocked keeps the failure map bounded when every entry is still live.
func (a *Auth) evictLocked() {
	if len(a.failures) < maxFailures {
		return
	}
	var oldestIP string
	var oldest time.Time
	first := true
	for ip, state := range a.failures {
		if first || state.until.Before(oldest) {
			oldestIP, oldest, first = ip, state.until, false
		}
	}
	delete(a.failures, oldestIP)
}
