package router

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

const modelSyncCheck = time.Minute

// RunModelSync runs the scheduled model sync until ctx ends. The schedule is
// read on every check, so a changed period applies without a restart.
func (s *Server) RunModelSync(ctx context.Context) {
	ticker := time.NewTicker(modelSyncCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.SyncDueModels(ctx); err != nil {
				slog.Warn("model sync: scheduled run failed", "error", err)
			}
		}
	}
}

// SyncDueModels syncs every auto-sync provider when the period has passed. One
// failing provider does not stop the others. It adds models and fills empty
// metadata, exactly as the manual sync button does.
func (s *Server) SyncDueModels(ctx context.Context) error {
	if s.db == nil {
		return nil
	}
	period, last, err := store.LoadModelSyncSchedule(ctx, s.db)
	if err != nil {
		return err
	}
	now := s.now()
	if period <= 0 || (!last.IsZero() && now.Sub(last) < period) {
		return nil
	}
	ids, err := store.AutoSyncProviderIDs(ctx, s.db)
	if err != nil {
		return fmt.Errorf("model sync: list providers: %w", err)
	}
	// The run is recorded first, so a failing provider is retried next period
	// and not every minute.
	if err := store.SetSetting(ctx, s.writeDB(), store.ModelSyncAtSetting, strconv.FormatInt(now.Unix(), 10)); err != nil {
		return err
	}
	changed := false
	for _, id := range ids {
		provider, ok := s.cache.Provider(id)
		if !ok {
			continue
		}
		key, ok := activeKey(s.cache.ProviderKeys(id))
		if !ok {
			continue
		}
		models, err := s.fetchUpstreamModels(ctx, provider, key)
		if err != nil {
			// The upstream body may echo part of the key, so only the status is logged.
			var status *modelListError
			if errors.As(err, &status) {
				slog.Warn("model sync: provider refused the model list", "provider", provider.Name, "status", status.status)
			} else {
				slog.Warn("model sync: could not read the model list", "provider", provider.Name)
			}
			continue
		}
		result, err := store.SyncModels(ctx, s.writeDB(), id, models, false)
		if err != nil {
			slog.Warn("model sync: could not save models", "provider", provider.Name, "error", err)
			continue
		}
		if result.Added > 0 || result.Updated > 0 {
			changed = true
			slog.Info("model sync: models updated", "provider", provider.Name, "added", result.Added, "updated", result.Updated)
		}
	}
	if changed {
		return s.reload(ctx)
	}
	return nil
}

func activeKey(keys []domain.ProviderKey) (domain.ProviderKey, bool) {
	for _, key := range keys {
		if key.Status == domain.KeyActive {
			return key, true
		}
	}
	return domain.ProviderKey{}, false
}
