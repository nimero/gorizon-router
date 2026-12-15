package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// transferTable lists what an export carries. Column names come only from here,
// never from an imported file. Runtime state is left out.
type transferTable struct {
	name    string
	columns []string
	secret  string            // column sealed with the master key
	selects map[string]string // expression replacing a column on export
}

// Order matters: a row only references tables listed before it.
var transferTables = []transferTable{
	{name: "proxy_pools", columns: []string{"id", "name", "strategy", "health_check_url", "check_interval_sec"}},
	{name: "proxies", columns: []string{"id", "pool_id", "url", "protocol"}, secret: "url"},
	{name: "providers", columns: []string{"id", "name", "type", "base_url", "icon_svg", "proxy_pool_id", "kill_switch",
		"key_rotation_strategy", "auto_sync_models", "custom_headers_json", "is_enabled", "compat_json", "api_protocol",
		"supports_responses", "price_currency", "balance_probe_json", "priority"}, secret: "custom_headers_json"},
	{name: "provider_keys", columns: []string{"id", "provider_id", "name", "api_key_or_token", "sticky_proxy_id", "weight",
		"status", "quota_config_json"}, secret: "api_key_or_token",
		selects: map[string]string{"status": "CASE WHEN status = 'disabled' THEN 'disabled' ELSE 'active' END"}},
	{name: "models", columns: []string{"id", "provider_id", "model_id", "alias", "modality", "modalities_json", "input_price",
		"output_price", "currency", "context_length", "is_enabled", "price_source", "upstream_config_json"}},
	{name: "combos", columns: []string{"id", "name", "strategy", "targets_json", "config_json"}},
	{name: "client_keys", columns: []string{"id", "name", "key_hash", "key_prefix", "allowed_models_json", "allowed_ips_json",
		"rpm_limit", "rpd_limit", "tpm_limit", "budget_limit", "budget_used", "budget_window_start", "reset_period",
		"cache_enabled", "compression_config_json", "is_active", "expires_at"}},
}

// ErrImportNotEmpty reports a server that already has its own configuration.
var ErrImportNotEmpty = errors.New("store: import needs a server without providers, client keys, combos or proxy pools")

// ErrImportInvalid reports content the router would not have accepted itself.
var ErrImportInvalid = errors.New("store: invalid configuration")

// Configuration is the decrypted content of an export.
type Configuration struct {
	Tables   map[string][]map[string]any `json:"tables"`
	Settings map[string]string           `json:"settings"`
}

// transferableSetting keeps the admin login, the master key canary and runtime
// timestamps on the server they belong to.
func transferableSetting(key string) bool {
	switch key {
	case CanarySetting, ModelSyncAtSetting, "currency_sync_at":
		return false
	}
	return !ReservedSetting(key) && !strings.HasPrefix(key, "admin_")
}

// ExportConfiguration reads the configuration with secrets in plain text. The
// caller must encrypt the result.
func ExportConfiguration(ctx context.Context, conn *sql.DB) (Configuration, error) {
	out := Configuration{Tables: map[string][]map[string]any{}, Settings: map[string]string{}}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, fmt.Errorf("store: begin export: %w", err)
	}
	defer tx.Rollback()

	for _, table := range transferTables {
		rows, err := exportRows(ctx, tx, table)
		if err != nil {
			return out, fmt.Errorf("store: export %s: %w", table.name, err)
		}
		out.Tables[table.name] = rows
	}
	settings, err := tx.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return out, fmt.Errorf("store: export settings: %w", err)
	}
	defer settings.Close()
	for settings.Next() {
		var key, value string
		if err := settings.Scan(&key, &value); err != nil {
			return out, fmt.Errorf("store: export settings: %w", err)
		}
		if transferableSetting(key) {
			out.Settings[key] = value
		}
	}
	return out, settings.Err()
}

func exportRows(ctx context.Context, tx *sql.Tx, table transferTable) ([]map[string]any, error) {
	selected := make([]string, len(table.columns))
	for i, column := range table.columns {
		selected[i] = column
		if expression, ok := table.selects[column]; ok {
			selected[i] = expression
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+strings.Join(selected, ", ")+" FROM "+table.name+" ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		values := make([]any, len(table.columns))
		targets := make([]any, len(table.columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, column := range table.columns {
			if text, ok := values[i].(string); ok && column == table.secret && text != "" {
				plain, err := openSecret(text)
				if err != nil {
					return nil, err
				}
				values[i] = plain
			}
			row[column] = values[i]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// DecodeConfiguration parses decrypted content, keeping integers exact.
func DecodeConfiguration(raw []byte) (Configuration, error) {
	var config Configuration
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&config); err != nil {
		return config, fmt.Errorf("%w: %v", ErrImportInvalid, err)
	}
	return config, nil
}

// ImportConfiguration writes a configuration into an empty server in one
// transaction, sealing secrets with this server's master key.
func ImportConfiguration(ctx context.Context, conn *sql.DB, config Configuration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin import: %w", err)
	}
	defer tx.Rollback()

	var existing int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM providers) + (SELECT COUNT(*) FROM client_keys)
		+ (SELECT COUNT(*) FROM combos) + (SELECT COUNT(*) FROM proxy_pools)`).Scan(&existing); err != nil {
		return fmt.Errorf("store: check for an empty server: %w", err)
	}
	if existing > 0 {
		return ErrImportNotEmpty
	}
	for _, table := range transferTables {
		for _, row := range config.Tables[table.name] {
			if err := importRow(ctx, tx, table, row); err != nil {
				return fmt.Errorf("%w: %s: %v", ErrImportInvalid, table.name, err)
			}
		}
	}
	for key, value := range config.Settings {
		if !transferableSetting(key) {
			return fmt.Errorf("%w: setting %q does not belong in an export", ErrImportInvalid, key)
		}
		if err := ValidateSetting(key, value); err != nil {
			return fmt.Errorf("%w: %v", ErrImportInvalid, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
			return fmt.Errorf("store: import setting %q: %w", key, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit import: %w", err)
	}
	return nil
}

func importRow(ctx context.Context, tx *sql.Tx, table transferTable, row map[string]any) error {
	columns := make([]string, 0, len(table.columns))
	args := make([]any, 0, len(table.columns))
	for _, column := range table.columns {
		value, present := row[column]
		if !present {
			continue
		}
		switch typed := value.(type) {
		case nil, string:
		case json.Number:
			if whole, err := typed.Int64(); err == nil {
				value = whole
			} else if real, err := typed.Float64(); err == nil {
				value = real
			} else {
				return fmt.Errorf("column %s is not a number", column)
			}
		default:
			return fmt.Errorf("column %s has an unsupported type", column)
		}
		if text, ok := value.(string); ok {
			if column == "base_url" {
				parsed, err := url.Parse(text)
				if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
					return fmt.Errorf("base url must be an absolute http or https url")
				}
			}
			if column == table.secret && text != "" {
				sealed, err := sealSecret(text)
				if err != nil {
					return err
				}
				value = sealed
			}
		}
		columns = append(columns, column)
		args = append(args, value)
	}
	if len(columns) == 0 {
		return fmt.Errorf("an empty row")
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(columns)), ", ")
	_, err := tx.ExecContext(ctx, "INSERT INTO "+table.name+" ("+strings.Join(columns, ", ")+") VALUES ("+marks+")", args...)
	return err
}
