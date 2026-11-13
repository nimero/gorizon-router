package store_test

import (
	"context"
	"database/sql"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestModelCRUDAndSync(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)

	modelID, err := store.CreateModel(ctx, conn, 1, store.ModelInput{
		ModelID: "gpt-4o", Alias: "chat", Modality: domain.ModalityChat,
		InputPrice: 2.5, OutputPrice: 10, Currency: "usd", ContextLength: 128000, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	var alias, currency string
	var enabled int
	var input float64
	if err := conn.QueryRow(`SELECT alias, currency, input_price, is_enabled FROM models WHERE id = ?`, modelID).
		Scan(&alias, &currency, &input, &enabled); err != nil {
		t.Fatalf("read model: %v", err)
	}
	if alias != "chat" || currency != "USD" || input != 2.5 || enabled != 1 {
		t.Errorf("model = %s %s %f %d", alias, currency, input, enabled)
	}

	updated, err := store.UpdateModel(ctx, conn, 1, modelID, store.ModelInput{
		ModelID: "gpt-4o-2026", Modality: domain.ModalityChat, Currency: "USD", Enabled: false,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateModel = %v, %v", updated, err)
	}
	var modelName, modality string
	var nullAlias sql.NullString
	if err := conn.QueryRow(`SELECT model_id, alias, modality, is_enabled FROM models WHERE id = ?`, modelID).
		Scan(&modelName, &nullAlias, &modality, &enabled); err != nil {
		t.Fatalf("read updated model: %v", err)
	}
	if modelName != "gpt-4o-2026" || nullAlias.Valid || modality != "chat" || enabled != 0 {
		t.Errorf("updated model = %s %v %s %d", modelName, nullAlias, modality, enabled)
	}

	added, err := store.UpsertSyncedModels(ctx, conn, 1, []string{"gpt-4o-2026", "gpt-4o-mini", ""})
	if err != nil || added != 1 {
		t.Errorf("sync added = %d, %v, want 1", added, err)
	}

	if deleted, err := store.DeleteModel(ctx, conn, 2, modelID); err != nil || deleted {
		t.Errorf("foreign delete = %v, %v", deleted, err)
	}
	if deleted, err := store.DeleteModel(ctx, conn, 1, modelID); err != nil || !deleted {
		t.Errorf("delete = %v, %v", deleted, err)
	}
}

func TestCreateModelRejectsInvalidModality(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'x', 'custom', 'https://x')`)
	_, err := store.CreateModel(context.Background(), conn, 1, store.ModelInput{
		ModelID: "bad", Modality: domain.Modality("audio"), Currency: "USD",
	})
	if err == nil {
		t.Fatal("CreateModel accepted an unknown modality")
	}
}
