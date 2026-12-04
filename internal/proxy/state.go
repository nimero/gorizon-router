// Package proxy is the network boundary. A pooled route never falls back to
// direct, and a dead sticky proxy blocks: a changed IP can ban an account.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"golang.org/x/net/proxy"

	"gorizon-router/internal/netguard"
)

// ErrKillSwitchTriggered means a route's pool has no healthy proxy. Nothing was dialed; map it to 503.
var ErrKillSwitchTriggered = errors.New("proxy: kill switch triggered: no healthy proxy in pool")

// ErrNoRoute reports a request that reached the transport without routing
// metadata in its context.
var ErrNoRoute = errors.New("proxy: request carries no route")

// Protocol is the proxy wire protocol.
type Protocol string

const (
	ProtocolHTTP   Protocol = "http"
	ProtocolHTTPS  Protocol = "https"
	ProtocolSOCKS5 Protocol = "socks5"
)

// ParseProtocol converts stored text into a Protocol.
func ParseProtocol(s string) (Protocol, error) {
	p := Protocol(s)
	switch p {
	case ProtocolHTTP, ProtocolHTTPS, ProtocolSOCKS5:
		return p, nil
	default:
		return "", fmt.Errorf("proxy: unknown protocol %q", s)
	}
}

// Config is one proxy row joined with its pool's strategy.
type Config struct {
	ID             int64
	PoolID         int64
	URL            string
	Protocol       Protocol
	Strategy       string        // pool strategy: round_robin, random
	HealthCheckURL string        // pool probe target; empty falls back to a TCP dial
	CheckInterval  time.Duration // zero checks on every pass of Run
}

// Route tells the transport how to reach a provider: which pool, and which
// specific proxy when the provider key is sticky-bound.
type Route struct {
	ProviderID    int64
	PoolID        int64 // 0 = direct connection, no proxy
	StickyProxyID int64 // 0 = no sticky binding
}

type routeCtxKey struct{}

// WithRoute attaches routing metadata to a request context.
func WithRoute(ctx context.Context, route Route) context.Context {
	return context.WithValue(ctx, routeCtxKey{}, route)
}

// RouteFrom reads the routing metadata attached with WithRoute.
func RouteFrom(ctx context.Context) (Route, bool) {
	route, ok := ctx.Value(routeCtxKey{}).(Route)
	return route, ok
}

// entry is one proxy. alive starts false, so an unchecked proxy is never used.
type entry struct {
	id             int64
	poolID         int64
	url            *url.URL
	proto          Protocol
	healthCheckURL string
	interval       time.Duration
	dialer         proxy.Dialer // set for socks5
	alive          atomic.Bool
	latency        atomic.Int64 // last health check RTT, milliseconds
	checkedAt      atomic.Int64 // last health check, unix seconds
	reason         atomic.Pointer[string]
	rt             atomic.Pointer[http.Transport]
}

func (e *entry) transport() *http.Transport {
	if t := e.rt.Load(); t != nil {
		return t
	}
	t := buildTransport(e)
	if e.rt.CompareAndSwap(nil, t) {
		return t
	}
	return e.rt.Load()
}

type poolState struct {
	strategy string
	entries  []*entry
	counter  atomic.Uint64
}

type index struct {
	pools map[int64]*poolState
	byID  map[int64]*entry
}

// State is the in-memory proxy topology and the http.RoundTripper that
// dials through it.
type State struct {
	idx    atomic.Pointer[index]
	direct *http.Transport
}

// NewState builds the topology. Invalid configs are logged and skipped.
func NewState(configs []Config) *State {
	s := &State{direct: &http.Transport{
		DialContext:           netguard.Dialer().DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          512,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
	}}
	s.Replace(configs)
	return s
}

// Replace atomically swaps the topology. Unchanged proxies keep their health;
// new or edited addresses start unchecked, so run a health pass after it.
func (s *State) Replace(configs []Config) {
	prev := s.idx.Load()
	idx := &index{pools: make(map[int64]*poolState), byID: make(map[int64]*entry)}
	for _, c := range configs {
		u, err := url.Parse(c.URL)
		if err != nil || u.Host == "" {
			errorType := "missing_host"
			if err != nil {
				errorType = fmt.Sprintf("%T", err)
			}
			slog.Warn("proxy: skipping config with unusable URL", "id", c.ID, "error_type", errorType)
			continue
		}
		e := &entry{id: c.ID, poolID: c.PoolID, url: u, proto: c.Protocol, healthCheckURL: c.HealthCheckURL, interval: c.CheckInterval}
		if c.Protocol == ProtocolSOCKS5 {
			dialer, err := proxy.SOCKS5("tcp", u.Host, socksAuth(u), netguard.Dialer())
			if err != nil {
				slog.Warn("proxy: skipping socks5 config", "id", c.ID, "error_type", fmt.Sprintf("%T", err))
				continue
			}
			e.dialer = dialer
		}
		if prev != nil {
			if old := prev.byID[c.ID]; old != nil &&
				old.poolID == c.PoolID &&
				old.url.String() == u.String() &&
				old.proto == c.Protocol &&
				old.healthCheckURL == c.HealthCheckURL {
				e.alive.Store(old.alive.Load())
				e.latency.Store(old.latency.Load())
				e.checkedAt.Store(old.checkedAt.Load())
				e.reason.Store(old.reason.Load())
				if transport := old.rt.Load(); transport != nil {
					e.rt.Store(transport)
				}
			}
		}
		pool := idx.pools[c.PoolID]
		if pool == nil {
			pool = &poolState{strategy: c.Strategy}
			idx.pools[c.PoolID] = pool
		}
		pool.entries = append(pool.entries, e)
		idx.byID[c.ID] = e
	}
	s.idx.Store(idx)
	if prev != nil {
		for id, old := range prev.byID {
			next := idx.byID[id]
			if next != nil && next.rt.Load() == old.rt.Load() {
				continue
			}
			if transport := old.rt.Load(); transport != nil {
				transport.CloseIdleConnections()
			}
		}
	}
}

func socksAuth(u *url.URL) *proxy.Auth {
	if u.User == nil {
		return nil
	}
	password, _ := u.User.Password()
	return &proxy.Auth{User: u.User.Username(), Password: password}
}

// RoundTrip dials through the route in the request context.
func (s *State) RoundTrip(req *http.Request) (*http.Response, error) {
	route, ok := RouteFrom(req.Context())
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoRoute, req.URL)
	}
	if route.PoolID == 0 {
		return s.direct.RoundTrip(req)
	}
	e, err := s.pick(route)
	if err != nil {
		return nil, err
	}
	return e.transport().RoundTrip(req)
}

func (s *State) pick(route Route) (*entry, error) {
	idx := s.idx.Load()
	pool := idx.pools[route.PoolID]
	if pool == nil || len(pool.entries) == 0 {
		return nil, fmt.Errorf("%w: pool %d has no proxies", ErrKillSwitchTriggered, route.PoolID)
	}
	if route.StickyProxyID != 0 {
		e := idx.byID[route.StickyProxyID]
		if e == nil || e.poolID != route.PoolID || !e.alive.Load() {
			return nil, fmt.Errorf("%w: sticky proxy %d unavailable", ErrKillSwitchTriggered, route.StickyProxyID)
		}
		return e, nil
	}
	return pickFromPool(pool)
}

func pickFromPool(pool *poolState) (*entry, error) {
	alive := make([]*entry, 0, len(pool.entries))
	for _, e := range pool.entries {
		if e.alive.Load() {
			alive = append(alive, e)
		}
	}
	if len(alive) == 0 {
		return nil, fmt.Errorf("%w: all proxies in the pool are down", ErrKillSwitchTriggered)
	}
	switch pool.strategy {
	case "random":
		return alive[rand.IntN(len(alive))], nil
	default:
		return alive[pool.counter.Add(1)%uint64(len(alive))], nil
	}
}

// ProxyAlive reports the live health state of one proxy: (alive, exists).
// Tests and the UI read it; only the health checker writes it.
func (s *State) ProxyAlive(id int64) (bool, bool) {
	e := s.idx.Load().byID[id]
	if e == nil {
		return false, false
	}
	return e.alive.Load(), true
}

// Stats counts configured proxies and live ones across all pools.
func (s *State) Stats() (alive, total int) {
	for _, e := range s.idx.Load().byID {
		total++
		if e.alive.Load() {
			alive++
		}
	}
	return alive, total
}

// ProxyHealth is the live health view of one proxy.
type ProxyHealth struct {
	Alive     bool
	Latency   time.Duration
	CheckedAt time.Time
	Reason    string // why the last probe failed, empty when it passed
}

// ProxyStatus reports the live health of one proxy: (status, exists).
func (s *State) ProxyStatus(id int64) (ProxyHealth, bool) {
	e := s.idx.Load().byID[id]
	if e == nil {
		return ProxyHealth{}, false
	}
	checked := time.Time{}
	if unix := e.checkedAt.Load(); unix > 0 {
		checked = time.Unix(unix, 0).UTC()
	}
	reason := ""
	if stored := e.reason.Load(); stored != nil {
		reason = *stored
	}
	return ProxyHealth{
		Reason:    reason,
		Alive:     e.alive.Load(),
		Latency:   time.Duration(e.latency.Load()) * time.Millisecond,
		CheckedAt: checked,
	}, true
}
