package router

import (
	"context"
	"sync/atomic"
	"time"

	"gorizon-router/internal/store"
)

// routingOverrides are the timeouts and retry default saved in settings. Zero
// means no override, so the startup value applies.
type routingOverrides struct {
	firstByte atomic.Int64
	header    atomic.Int64
	idle      atomic.Int64
	retries   atomic.Int64
}

func (s *Server) firstByteTimeout() time.Duration {
	if v := s.routing.firstByte.Load(); v > 0 {
		return time.Duration(v)
	}
	return s.firstByte
}

func (s *Server) headerTimeoutValue() time.Duration {
	if v := s.routing.header.Load(); v > 0 {
		return time.Duration(v)
	}
	return s.headerTimeout
}

func (s *Server) streamIdleTimeout() time.Duration {
	if v := s.routing.idle.Load(); v > 0 {
		return time.Duration(v)
	}
	return s.streamIdle
}

func (s *Server) defaultRetries() int { return int(s.routing.retries.Load()) }

// applyRoutingSettings loads the saved overrides and applies them without a restart.
func (s *Server) applyRoutingSettings(ctx context.Context) error {
	if s.db == nil {
		return nil
	}
	cfg, err := store.LoadRoutingSettings(ctx, s.db)
	if err != nil {
		return err
	}
	s.routing.firstByte.Store(int64(cfg.FirstByte))
	s.routing.header.Store(int64(cfg.HeaderTimeout))
	s.routing.idle.Store(int64(cfg.StreamIdle))
	s.routing.retries.Store(int64(cfg.Retries))
	if s.breaker != nil {
		merged := s.breakerBase
		if cfg.BreakerFailures > 0 {
			merged.Failures = cfg.BreakerFailures
		}
		if cfg.BreakerWindow > 0 {
			merged.Window = cfg.BreakerWindow
		}
		if cfg.BreakerBase > 0 {
			merged.Base = cfg.BreakerBase
		}
		if cfg.BreakerMax > 0 {
			merged.Max = cfg.BreakerMax
		}
		s.breaker.Configure(merged)
	}
	return nil
}
