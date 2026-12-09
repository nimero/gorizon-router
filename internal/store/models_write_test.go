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
		Modalities: []domain.Modality{domain.ModalityChat, domain.ModalityImage},
		InputPrice: 2.5, OutputPrice: 10, Currency: "usd", ContextLength: 128000, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	var alias, currency, modality, modalities string
	var enabled int
	var input float64
	if err := conn.QueryRow(`SELECT alias, currency, input_price, is_enabled, modality, modalities_json FROM models WHERE id = ?`, modelID).
		Scan(&alias, &currency, &input, &enabled, &modality, &modalities); err != nil {
		t.Fatalf("read model: %v", err)
	}
	if alias != "chat" || currency != "USD" || input != 2.5 || enabled != 1 {
		t.Errorf("model = %s %s %f %d", alias, currency, input, enabled)
	}
	if modality != "chat" || modalities != `["chat","image"]` {
		t.Errorf("modalities = %s %s", modality, modalities)
	}

	updated, err := store.UpdateModel(ctx, conn, 1, modelID, store.ModelInput{
		ModelID: "gpt-4o-2026", Modality: domain.ModalityChat,
		Modalities: []domain.Modality{domain.ModalityEmbedding},
		InputPrice: 1, OutputPrice: 2, ContextLength: 64000,
		Currency: "USD", Enabled: false,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateModel = %v, %v", updated, err)
	}
	var modelName string
	var nullAlias sql.NullString
	if err := conn.QueryRow(`SELECT model_id, alias, modality, modalities_json, is_enabled FROM models WHERE id = ?`, modelID).
		Scan(&modelName, &nullAlias, &modality, &modalities, &enabled); err != nil {
		t.Fatalf("read updated model: %v", err)
	}
	if modelName != "gpt-4o-2026" || nullAlias.Valid || modality != "embedding" || modalities != `["embedding"]` || enabled != 0 {
		t.Errorf("updated model = %s %v %s %s %d", modelName, nullAlias, modality, modalities, enabled)
	}

	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, modalities_json) VALUES (42, 1, 'gpt-4.1', 'chat', '["chat"]')`)

	added, err := store.UpsertSyncedModels(ctx, conn, 1, []store.SyncedModel{
		{ModelID: "gpt-4o-2026"},
		{ModelID: "gpt-4o-mini", Modalities: []domain.Modality{domain.ModalityImage, domain.ModalityChat}},
		{ModelID: "gpt-4.1", Modalities: []domain.Modality{domain.ModalityChat, domain.ModalityImage},
			InputPrice: 0.3, OutputPrice: 2.5, ContextLength: 32000},
		{ModelID: ""},
	})
	if err != nil || added != 1 {
		t.Errorf("sync added = %d, %v, want 1", added, err)
	}
	if err := conn.QueryRow(`SELECT modalities_json FROM models WHERE provider_id = 1 AND model_id = 'gpt-4o-mini'`).
		Scan(&modalities); err != nil {
		t.Fatalf("read synced modalities: %v", err)
	}
	if modalities != `["chat","image"]` {
		t.Errorf("synced modalities = %s", modalities)
	}
	if err := conn.QueryRow(`SELECT modalities_json FROM models WHERE provider_id = 1 AND model_id = 'gpt-4.1'`).
		Scan(&modalities); err != nil {
		t.Fatalf("read refreshed modalities: %v", err)
	}
	if modalities != `["chat","image"]` {
		t.Errorf("refreshed modalities = %s", modalities)
	}
	if err := conn.QueryRow(`SELECT modalities_json FROM models WHERE provider_id = 1 AND model_id = 'gpt-4o-2026'`).
		Scan(&modalities); err != nil {
		t.Fatalf("read manual modalities: %v", err)
	}
	if modalities != `["embedding"]` {
		t.Errorf("manual modalities were overwritten: %s", modalities)
	}

	var syncedInput, syncedOutput float64
	var syncedContext sql.NullInt64
	if err := conn.QueryRow(`SELECT input_price, output_price, context_length FROM models WHERE provider_id = 1 AND model_id = 'gpt-4.1'`).
		Scan(&syncedInput, &syncedOutput, &syncedContext); err != nil {
		t.Fatalf("read refreshed price: %v", err)
	}
	if syncedInput != 0.3 || syncedOutput != 2.5 || !syncedContext.Valid || syncedContext.Int64 != 32000 {
		t.Errorf("refreshed price = %v %v %v", syncedInput, syncedOutput, syncedContext)
	}
	if err := conn.QueryRow(`SELECT input_price, output_price, context_length FROM models WHERE provider_id = 1 AND model_id = 'gpt-4o-2026'`).
		Scan(&syncedInput, &syncedOutput, &syncedContext); err != nil {
		t.Fatalf("read manual price: %v", err)
	}
	if syncedInput != 1 || syncedOutput != 2 || !syncedContext.Valid || syncedContext.Int64 != 64000 {
		t.Errorf("manual price was overwritten = %v %v %v", syncedInput, syncedOutput, syncedContext)
	}

	if deleted, err := store.DeleteModel(ctx, conn, 2, modelID); err != nil || deleted {
		t.Errorf("foreign delete = %v, %v", deleted, err)
	}
	if deleted, err := store.DeleteModel(ctx, conn, 1, modelID); err != nil || !deleted {
		t.Errorf("delete = %v, %v", deleted, err)
	}
}

func TestSyncKeepsManualPricesAndModalities(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)

	manualID, err := store.CreateModel(ctx, conn, 1, store.ModelInput{
		ModelID: "manual-model", Modality: domain.ModalityChat,
		Modalities: []domain.Modality{domain.ModalityChat}, Currency: "USD", Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, modalities_json) VALUES (2, 1, 'synced-model', 'chat', '["chat"]')`)

	if _, err := store.UpsertSyncedModels(ctx, conn, 1, []store.SyncedModel{
		{ModelID: "manual-model", Modalities: []domain.Modality{domain.ModalityChat, domain.ModalityImage},
			InputPrice: 3, OutputPrice: 9, ContextLength: 128000},
		{ModelID: "synced-model", Modalities: []domain.Modality{domain.ModalityChat, domain.ModalityImage},
			InputPrice: 1, OutputPrice: 2, ContextLength: 32000},
	}); err != nil {
		t.Fatalf("UpsertSyncedModels: %v", err)
	}

	var source, modalities string
	var input, output float64
	var context sql.NullInt64
	if err := conn.QueryRow(`SELECT price_source, modalities_json, input_price, output_price, context_length FROM models WHERE id = ?`, manualID).
		Scan(&source, &modalities, &input, &output, &context); err != nil {
		t.Fatalf("read manual model: %v", err)
	}
	if source != "manual" || modalities != `["chat"]` || input != 0 || output != 0 || context.Int64 != 0 {
		t.Errorf("manual model changed: source=%s modalities=%s price=%v/%v context=%v", source, modalities, input, output, context)
	}

	if err := conn.QueryRow(`SELECT price_source, modalities_json, input_price, output_price, context_length FROM models WHERE id = 2`).
		Scan(&source, &modalities, &input, &output, &context); err != nil {
		t.Fatalf("read synced model: %v", err)
	}
	if source != "sync" || modalities != `["chat","image"]` || input != 1 || output != 2 || !context.Valid || context.Int64 != 32000 {
		t.Errorf("synced model = source=%s modalities=%s price=%v/%v context=%v", source, modalities, input, output, context)
	}
}

func TestFullSyncUpdatesExistingManualMetadata(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)

	oldID, err := store.CreateModel(ctx, conn, 1, store.ModelInput{
		ModelID: "old-model", Alias: "keep-alias", Modality: domain.ModalityChat,
		Modalities: []domain.Modality{domain.ModalityChat}, Currency: "USD", Enabled: false,
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	manualID, err := store.CreateModel(ctx, conn, 1, store.ModelInput{
		ModelID: "manual-modalities", Modality: domain.ModalityEmbedding,
		Modalities: []domain.Modality{domain.ModalityEmbedding},
		InputPrice: 5, OutputPrice: 5, ContextLength: 1000, Currency: "USD", Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateModel manual: %v", err)
	}

	result, err := store.SyncModels(ctx, conn, 1, []store.SyncedModel{
		{ModelID: "old-model", Modalities: []domain.Modality{domain.ModalityChat, domain.ModalityImage},
			InputPrice: 1.5, OutputPrice: 6, ContextLength: 200000},
		{ModelID: "manual-modalities", Modalities: []domain.Modality{domain.ModalityChat},
			InputPrice: 2, OutputPrice: 3, ContextLength: 32000},
	}, true)
	if err != nil {
		t.Fatalf("SyncModels full: %v", err)
	}
	if result.Added != 0 || result.Updated != 2 {
		t.Errorf("result = %+v, want 0 added and 2 updated", result)
	}

	var alias, currency, source, modalities string
	var input, output float64
	var context sql.NullInt64
	var enabled int
	if err := conn.QueryRow(`
		SELECT alias, currency, price_source, modalities_json, input_price, output_price, context_length, is_enabled
		FROM models WHERE id = ?
	`, oldID).Scan(&alias, &currency, &source, &modalities, &input, &output, &context, &enabled); err != nil {
		t.Fatalf("read old model: %v", err)
	}
	if alias != "keep-alias" || enabled != 0 {
		t.Errorf("full sync changed alias or enabled: %s %d", alias, enabled)
	}
	if source != "manual" || modalities != `["chat","image"]` || input != 0 || output != 0 || currency != "USD" ||
		!context.Valid || context.Int64 != 200000 {
		t.Errorf("old model = source=%s modalities=%s price=%v/%v %s context=%v",
			source, modalities, input, output, currency, context)
	}

	if err := conn.QueryRow(`
		SELECT price_source, modalities_json, input_price, output_price, context_length
		FROM models WHERE id = ?
	`, manualID).Scan(&source, &modalities, &input, &output, &context); err != nil {
		t.Fatalf("read manual model: %v", err)
	}
	if source != "manual" || modalities != `["embedding"]` || input != 5 || output != 5 ||
		!context.Valid || context.Int64 != 32000 {
		t.Errorf("full sync touched a hand-set price: source=%s modalities=%s price=%v/%v context=%v",
			source, modalities, input, output, context)
	}
}

// A model priced by hand keeps its price through a full sync: only an explicit
// edit in the UI may change it.
func TestFullSyncKeepsHandSetPrices(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, modalities_json, input_price, output_price, price_source)
		VALUES (1, 1, 'priced-by-hand', 'chat', '["chat"]', 7.5, 11, 'manual')`)

	if _, err := store.SyncModels(ctx, conn, 1, []store.SyncedModel{
		{ModelID: "priced-by-hand", Modalities: []domain.Modality{domain.ModalityChat},
			InputPrice: 0.1, OutputPrice: 0.2, ContextLength: 8000},
	}, true); err != nil {
		t.Fatalf("SyncModels full: %v", err)
	}

	var source string
	var input, output float64
	if err := conn.QueryRow(`SELECT price_source, input_price, output_price FROM models WHERE id = 1`).
		Scan(&source, &input, &output); err != nil {
		t.Fatalf("read model: %v", err)
	}
	if source != "manual" || input != 7.5 || output != 11 {
		t.Errorf("model = %s %v/%v, want the hand-set price and source", source, input, output)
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

func TestSyncFlagsModelsTheUpstreamDropped(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality, modalities_json) VALUES (1, 'old', 'chat', '["chat"]'), (1, 'kept', 'chat', '["chat"]')`)

	result, err := store.SyncModels(ctx, conn, 1, []store.SyncedModel{
		{ModelID: "kept", Input: []string{"text", "image"}, Output: []string{"text"}},
		{ModelID: "fresh"},
	}, false)
	if err != nil {
		t.Fatalf("SyncModels: %v", err)
	}
	if len(result.Missing) != 1 || result.Missing[0] != "old" {
		t.Fatalf("missing = %v, want [old]", result.Missing)
	}
	var missing int
	var io sql.NullString
	if err := conn.QueryRow(`SELECT upstream_missing FROM models WHERE model_id = 'old'`).Scan(&missing); err != nil || missing != 1 {
		t.Fatalf("old flag = %d, %v", missing, err)
	}
	if err := conn.QueryRow(`SELECT upstream_io_json FROM models WHERE model_id = 'kept'`).Scan(&io); err != nil || io.String != `{"in":["text","image"],"out":["text"]}` {
		t.Fatalf("kept io = %q, %v", io.String, err)
	}

	if _, err := store.SyncModels(ctx, conn, 1, []store.SyncedModel{{ModelID: "old"}}, false); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if err := conn.QueryRow(`SELECT upstream_missing FROM models WHERE model_id = 'old'`).Scan(&missing); err != nil || missing != 0 {
		t.Fatalf("old flag after it returned = %d, %v", missing, err)
	}

	var before, after int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM models WHERE upstream_missing = 1`).Scan(&before); err != nil {
		t.Fatalf("count flags: %v", err)
	}
	if _, err := store.SyncModels(ctx, conn, 1, nil, false); err != nil {
		t.Fatalf("empty sync: %v", err)
	}
	if err := conn.QueryRow(`SELECT COUNT(*) FROM models WHERE upstream_missing = 1`).Scan(&after); err != nil || after != before {
		t.Fatalf("an empty upstream answer changed the flags from %d to %d", before, after)
	}
}

func TestDeleteProviderModelsScopes(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'a', 'openai', 'https://a.test'), (2, 'b', 'openai', 'https://b.test')`)
	exec(t, conn, `INSERT INTO models (provider_id, model_id, modality, upstream_missing) VALUES (1, 'gone', 'chat', 1), (1, 'live', 'chat', 0), (2, 'other', 'chat', 0)`)

	deleted, err := store.DeleteProviderModels(ctx, conn, 1, true)
	if err != nil || deleted != 1 {
		t.Fatalf("delete missing = %d, %v, want 1", deleted, err)
	}
	deleted, err = store.DeleteProviderModels(ctx, conn, 1, false)
	if err != nil || deleted != 1 {
		t.Fatalf("delete all = %d, %v, want 1", deleted, err)
	}
	var left int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM models`).Scan(&left); err != nil || left != 1 {
		t.Fatalf("models left = %d, %v, want the other provider's one", left, err)
	}
}
