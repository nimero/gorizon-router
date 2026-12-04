// Package adminauth verifies the admin password and issues short-lived JWT
// session tokens. Failed logins are rate-limited per client IP.
package adminauth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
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

	setupTTL = 30 * time.Minute

	// Wrong codes also count across all addresses, so rotating source IPs does
	// not make six digits guessable. Only a password holder can reach this.
	codeWindow = 15 * time.Minute
	codeLimit  = 10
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
	// globalCount is a fixed-window counter, so a success never has to find
	// and remove a timestamp that another request booked.
	globalCount int
	globalReset time.Time
	lastPrune   time.Time
	codeCount   int
	codeReset   time.Time

	setupMu    sync.Mutex
	setupToken string
	setupUntil time.Time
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
	if !a.CheckPassword(password) {
		return "", false
	}
	return a.IssueSession()
}

// IssueSession signs a token for a caller whose credentials were verified.
func (a *Auth) IssueSession() (string, bool) {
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
	if len(hash) == 0 {
		return false
	}
	return bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil
}

// Configured reports whether an admin password has been stored.
func (a *Auth) Configured() bool {
	a.hashMu.RLock()
	defer a.hashMu.RUnlock()
	return len(a.hash) > 0
}

// SetupToken returns the single-use setup token, replacing an expired one. fresh
// reports a new token, so the caller can print the link again.
func (a *Auth) SetupToken() (token string, fresh bool) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	if a.setupToken != "" && a.now().Before(a.setupUntil) {
		return a.setupToken, false
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", false
	}
	a.setupToken = base64.RawURLEncoding.EncodeToString(buf)
	a.setupUntil = a.now().Add(setupTTL)
	return a.setupToken, true
}

// ConsumeSetupToken verifies and invalidates the setup token. Comparison is
// constant time and an expired token never matches.
func (a *Auth) ConsumeSetupToken(raw string) bool {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	if a.setupToken == "" || !a.now().Before(a.setupUntil) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(a.setupToken), []byte(raw)) != 1 {
		return false
	}
	a.setupToken = ""
	a.setupUntil = time.Time{}
	return true
}

// SetupRequired reports that the setup wizard must run before a login.
func (a *Auth) SetupRequired() bool {
	return !a.Configured()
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
		a.evictLocked()
		state = &attempts{until: now.Add(bruteWindow)}
		a.failures[ip] = state
	}
	state.count++
	a.globalCount++
	return true
}

// RecordSuccess clears the failure window for the IP and releases the global
// slot booked by Reserve.
func (a *Auth) RecordSuccess(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.failures, ip)
	if a.globalCount > 0 && a.now().Before(a.globalReset) {
		a.globalCount--
	}
}

// Release returns the attempt booked by Reserve without clearing earlier
// failures. A login that still owes its second factor is not a failure.
func (a *Auth) Release(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if state := a.failures[ip]; state != nil && state.count > 0 {
		state.count--
	}
	if a.globalCount > 0 && a.now().Before(a.globalReset) {
		a.globalCount--
	}
}

// ReserveCode books one second-factor guess before it is checked, so a parallel
// burst cannot pass the limit. A correct code must call ReleaseCode.
func (a *Auth) ReserveCode() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if !now.Before(a.codeReset) {
		a.codeCount = 0
		a.codeReset = now.Add(codeWindow)
	}
	if a.codeCount >= codeLimit {
		return false
	}
	a.codeCount++
	return true
}

// ReleaseCode returns the booking of a correct code.
func (a *Auth) ReleaseCode() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.codeCount > 0 {
		a.codeCount--
	}
}

func (a *Auth) allowsLocked(ip string, now time.Time) bool {
	if !now.Before(a.globalReset) {
		a.globalCount = 0
		a.globalReset = now.Add(globalWindow)
	}
	if a.globalCount >= globalLimit {
		return false
	}
	state := a.failures[ip]
	if state == nil || now.After(state.until) {
		return true
	}
	return state.count < bruteLimit
}

// pruneLocked drops expired windows at most once a second. This is memory
// hygiene only: an expired entry never grants access.
func (a *Auth) pruneLocked(now time.Time) {
	if now.Sub(a.lastPrune) < time.Second {
		return
	}
	a.lastPrune = now
	for ip, state := range a.failures {
		if now.After(state.until) {
			delete(a.failures, ip)
		}
	}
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
