package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorizon-router/internal/customroute"
)

// LoadCustomRoutes reads settings["custom_routes"]:
// {"routes":[{"prefix":"/custom/x","provider_id":1}]}.
func LoadCustomRoutes(ctx context.Context, conn *sql.DB) ([]customroute.Route, error) {
	var raw string
	err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'custom_routes'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: read custom routes: %w", err)
	}
	return ParseCustomRoutes(raw)
}

// ParseCustomRoutes decodes and validates a custom_routes JSON value.
func ParseCustomRoutes(raw string) ([]customroute.Route, error) {
	var cfg struct {
		Routes []customroute.Route `json:"routes"`
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, fmt.Errorf("store: parse custom routes: %w", err)
	}
	for _, route := range cfg.Routes {
		if route.ProviderID <= 0 {
			return nil, fmt.Errorf("store: custom route %q has no provider", route.Prefix)
		}
		if !strings.HasPrefix(route.Prefix, "/") || route.Prefix == "/" || strings.HasSuffix(route.Prefix, "/") {
			return nil, fmt.Errorf("store: custom route prefix %q must look like /custom/name", route.Prefix)
		}
	}
	return cfg.Routes, nil
}
