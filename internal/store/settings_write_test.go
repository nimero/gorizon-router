package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/store"
)

func TestSettingsCreateDeleteAndValidation(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	if err := store.CreateSetting(ctx, conn, "cache_ttl_seconds", "3600"); err != nil {
		t.Fatalf("CreateSetting: %v", err)
	}
	if err := store.CreateSetting(ctx, conn, "cache_ttl_seconds", "7200"); err == nil {
		t.Fatal("CreateSetting accepted a duplicate key")
	}
	if err := store.ValidateSetting("currency", `{"base":"EUR","rates":{"USD":0.9}}`); err != nil {
		t.Errorf("valid currency rejected: %v", err)
	}
	if err := store.ValidateSetting("currency", `{"base":"","rates":{}}`); err == nil {
		t.Error("empty currency base accepted")
	}
	if err := store.ValidateSetting("custom_routes", `{"routes":[{"prefix":"bad","provider_id":1}]}`); err == nil {
		t.Error("invalid custom route accepted")
	}
	if err := store.ValidateSetting("ui_language", "de"); err == nil {
		t.Error("invalid language accepted")
	}
	if err := store.ValidateSetting("currency_sync", `{"url":"https://www.cbr.ru/scripts/XML_daily.asp","format":"cbr"}`); err != nil {
		t.Errorf("valid currency source rejected: %v", err)
	}
	if err := store.ValidateSetting("currency_sync", `{"url":"https://example.com/rates.xml","format":"xml"}`); err == nil {
		t.Error("xml currency source without a mapping was accepted")
	}
	if deleted, err := store.DeleteSetting(ctx, conn, "cache_ttl_seconds"); err != nil || !deleted {
		t.Errorf("DeleteSetting = %v, %v", deleted, err)
	}
}
