package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestProviderCompatRoundTrip(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	emptyPrefix := ""
	compat := domain.CompatConfig{
		StripFields:       []string{"store"},
		RoleMapping:       map[string]string{"developer": "system"},
		AuthHeader:        "x-api-key",
		AuthPrefix:        &emptyPrefix,
		ExtraHeaders:      map[string]string{"X-Compat": "yes"},
		EndpointOverrides: map[string]string{"/v1/chat/completions": "/chat/completions"},
	}
	id, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "compat", Type: "custom", BaseURL: "https://example.com",
		KeyRotation: domain.RotationRoundRobin, Enabled: true, Compat: compat,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}

	providers, err := store.ListProviders(ctx, conn)
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	found := false
	for _, provider := range providers {
		if provider.ID != id {
			continue
		}
		found = true
		if len(provider.Compat.StripFields) != 1 || provider.Compat.AuthHeader != "x-api-key" {
			t.Errorf("admin compat = %+v", provider.Compat)
		}
		if provider.Compat.AuthPrefix == nil || *provider.Compat.AuthPrefix != "" {
			t.Errorf("admin auth prefix = %v", provider.Compat.AuthPrefix)
		}
	}
	if !found {
		t.Fatal("provider is missing from the admin list")
	}

	hot, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	found = false
	for _, provider := range hot.Providers {
		if provider.ID != id {
			continue
		}
		found = true
		if provider.Compat.EndpointOverrides["/v1/chat/completions"] != "/chat/completions" {
			t.Errorf("hot compat = %+v", provider.Compat)
		}
	}
	if !found {
		t.Fatal("provider is missing from the hot config")
	}

	patched := domain.CompatConfig{RoleMapping: map[string]string{"user": "assistant"}}
	if updated, err := store.PatchProvider(ctx, conn, id, store.ProviderPatch{Compat: &patched}); err != nil || !updated {
		t.Fatalf("PatchProvider = %v, %v", updated, err)
	}
	hot, err = store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig after patch: %v", err)
	}
	for _, provider := range hot.Providers {
		if provider.ID == id && provider.Compat.RoleMapping["user"] != "assistant" {
			t.Errorf("patched compat = %+v", provider.Compat)
		}
	}
}

func TestCreateProviderRejectsUnsafeCompat(t *testing.T) {
	conn := logDB(t)
	_, err := store.CreateProvider(context.Background(), conn, store.ProviderInput{
		Name: "unsafe-compat", Type: "custom", BaseURL: "https://example.com",
		KeyRotation: domain.RotationRoundRobin,
		Compat:      domain.CompatConfig{ExtraHeaders: map[string]string{"Host": "example.com"}},
	})
	if err == nil {
		t.Fatal("CreateProvider accepted an unsafe compat header")
	}
}
