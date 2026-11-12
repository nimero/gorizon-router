package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/store"
)

func TestLoadCustomRoutes(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('custom_routes', '{"routes":[{"prefix":"/custom/my-service","provider_id":2}]}')`)

	routes, err := store.LoadCustomRoutes(ctx, conn)
	if err != nil {
		t.Fatalf("LoadCustomRoutes: %v", err)
	}
	if len(routes) != 1 || routes[0].Prefix != "/custom/my-service" || routes[0].ProviderID != 2 {
		t.Errorf("routes = %+v", routes)
	}
}

func TestLoadCustomRoutesRejectsBadPrefixes(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('custom_routes', '{"routes":[{"prefix":"custom","provider_id":1}]}')`)

	if _, err := store.LoadCustomRoutes(ctx, conn); err == nil {
		t.Fatal("accepted a prefix without a leading slash")
	}
}
