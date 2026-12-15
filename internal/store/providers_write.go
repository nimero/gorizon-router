package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"gorizon-router/internal/domain"
)

// ErrKillSwitchRequiresPool prevents strict IP locking from silently turning
// into a direct connection.
var ErrKillSwitchRequiresPool = errors.New("kill switch requires a proxy pool")

// ErrPoolInUseByKillSwitch protects a pool that enforces strict IP locking.
var ErrPoolInUseByKillSwitch = errors.New("proxy pool is assigned to a kill-switch provider")

// ErrInvalidCurrency reports a currency code that is neither empty nor three
// Latin letters.
var ErrInvalidCurrency = errors.New("invalid currency")

// ErrInvalidBalanceProbe reports a malformed or unsafe balance probe.
var ErrInvalidBalanceProbe = errors.New("invalid balance probe")

// ProviderInput is a full provider row from the admin drawer.
type ProviderInput struct {
	Name              string
	Type              string
	BaseURL           string
	PriceCurrency     string
	BalanceProbe      domain.BalanceProbe
	ProxyPoolID       *int64
	KillSwitch        bool
	KeyRotation       domain.RotationStrategy
	AutoSyncModels    bool
	Enabled           bool
	AuthScheme        domain.AuthScheme
	APIProtocol       domain.APIProtocol
	SupportsResponses *bool
	Compat            domain.CompatConfig
	Priority          int
}

// ProviderPatch carries the inline toggles in the provider card.
type ProviderPatch struct {
	Enabled     *bool
	KillSwitch  *bool
	KeyRotation *domain.RotationStrategy
	ProxyPoolID *int64 // 0 clears the pool
	Compat      *domain.CompatConfig
}

func validateProviderInput(in *ProviderInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("provider name is required")
	}
	if in.Priority < 0 || in.Priority > 1000 {
		return fmt.Errorf("priority must be from 0 to 1000")
	}
	if strings.TrimSpace(in.Type) == "" {
		return fmt.Errorf("provider type is required")
	}
	if in.APIProtocol == "" {
		in.APIProtocol = domain.DefaultAPIProtocol(in.Type)
	}
	if !in.APIProtocol.Valid() {
		return fmt.Errorf("provider api protocol %q is not supported", in.APIProtocol)
	}
	if in.SupportsResponses == nil {
		enabled := in.Type == "openai"
		in.SupportsResponses = &enabled
	}
	parsed, err := url.Parse(strings.TrimSpace(in.BaseURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("base url must be an absolute http or https url")
	}
	if _, err := domain.ParseRotationStrategy(string(in.KeyRotation)); err != nil {
		return err
	}
	if in.AuthScheme != "" {
		if _, err := domain.ParseAuthScheme(string(in.AuthScheme)); err != nil {
			return err
		}
	}
	in.PriceCurrency = domain.NormalizeCurrency(in.PriceCurrency)
	if !domain.ValidCurrency(in.PriceCurrency) {
		return ErrInvalidCurrency
	}
	if err := in.BalanceProbe.Validate(in.BaseURL); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidBalanceProbe, err)
	}
	if err := in.Compat.Validate(); err != nil {
		return err
	}
	if in.KillSwitch && (in.ProxyPoolID == nil || *in.ProxyPoolID <= 0) {
		return ErrKillSwitchRequiresPool
	}
	return nil
}

func providerHeaders(in ProviderInput) (any, error) {
	if in.AuthScheme == "" {
		return nil, nil
	}
	raw, err := json.Marshal(map[string]string{"auth_scheme": string(in.AuthScheme)})
	if err != nil {
		return nil, fmt.Errorf("store: encode provider headers: %w", err)
	}
	sealed, err := sealSecret(string(raw))
	if err != nil {
		return nil, fmt.Errorf("store: encrypt provider headers: %w", err)
	}
	return sealed, nil
}

func providerCompatJSON(cfg domain.CompatConfig) (string, error) {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("store: encode provider compat: %w", err)
	}
	if len(raw) == 0 || string(raw) == "null" {
		return "{}", nil
	}
	return string(raw), nil
}

func providerBalanceProbeJSON(probe domain.BalanceProbe) (any, error) {
	if probe.Empty() {
		return nil, nil
	}
	raw, err := json.Marshal(probe)
	if err != nil {
		return nil, fmt.Errorf("store: encode balance probe: %w", err)
	}
	return string(raw), nil
}

func parseProviderAuthScheme(raw sql.NullString) (domain.AuthScheme, error) {
	if !raw.Valid || raw.String == "" {
		return "", nil
	}
	var options struct {
		AuthScheme string `json:"auth_scheme"`
	}
	if err := json.Unmarshal([]byte(raw.String), &options); err != nil {
		return "", fmt.Errorf("parse custom_headers_json: %w", err)
	}
	if options.AuthScheme == "" {
		return "", nil
	}
	return domain.ParseAuthScheme(options.AuthScheme)
}

// CreateProvider inserts one provider and returns its id.
func CreateProvider(ctx context.Context, conn *sql.DB, in ProviderInput) (int64, error) {
	if in.KeyRotation == "" {
		in.KeyRotation = domain.RotationRoundRobin
	}
	if err := validateProviderInput(&in); err != nil {
		return 0, fmt.Errorf("store: create provider: %w", err)
	}
	headers, err := providerHeaders(in)
	if err != nil {
		return 0, err
	}
	compat, err := providerCompatJSON(in.Compat)
	if err != nil {
		return 0, err
	}
	balanceProbe, err := providerBalanceProbeJSON(in.BalanceProbe)
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO providers (
			name, type, base_url, price_currency, proxy_pool_id, kill_switch, key_rotation_strategy,
			auto_sync_models, custom_headers_json, compat_json, balance_probe_json, api_protocol, supports_responses, is_enabled, priority
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, in.Name, in.Type, strings.TrimRight(in.BaseURL, "/"), in.PriceCurrency, nullableID(in.ProxyPoolID),
		boolInt(in.KillSwitch), string(in.KeyRotation), boolInt(in.AutoSyncModels), headers, compat, balanceProbe,
		string(in.APIProtocol), boolInt(*in.SupportsResponses), boolInt(in.Enabled), in.Priority)
	if err != nil {
		return 0, fmt.Errorf("store: insert provider: %w", err)
	}
	return result.LastInsertId()
}

func UpdateProvider(ctx context.Context, conn *sql.DB, id int64, in ProviderInput) (bool, error) {
	if in.KeyRotation == "" {
		in.KeyRotation = domain.RotationRoundRobin
	}
	if err := validateProviderInput(&in); err != nil {
		return false, fmt.Errorf("store: update provider: %w", err)
	}
	headers, err := providerHeaders(in)
	if err != nil {
		return false, err
	}
	compat, err := providerCompatJSON(in.Compat)
	if err != nil {
		return false, err
	}
	balanceProbe, err := providerBalanceProbeJSON(in.BalanceProbe)
	if err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE providers SET
			name = ?, type = ?, base_url = ?, price_currency = ?, proxy_pool_id = ?, kill_switch = ?,
			key_rotation_strategy = ?, auto_sync_models = ?, custom_headers_json = ?,
			compat_json = ?, balance_probe_json = ?, api_protocol = ?, supports_responses = ?, is_enabled = ?, priority = ?
		WHERE id = ?
	`, in.Name, in.Type, strings.TrimRight(in.BaseURL, "/"), in.PriceCurrency, nullableID(in.ProxyPoolID),
		boolInt(in.KillSwitch), string(in.KeyRotation), boolInt(in.AutoSyncModels), headers, compat, balanceProbe,
		string(in.APIProtocol), boolInt(*in.SupportsResponses), boolInt(in.Enabled), in.Priority, id)
	if err != nil {
		return false, fmt.Errorf("store: update provider: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update provider rows: %w", err)
	}
	return affected > 0, nil
}

func checkKillSwitchPatch(ctx context.Context, conn *sql.DB, id int64, patch ProviderPatch) error {
	if patch.KillSwitch == nil && (patch.ProxyPoolID == nil || *patch.ProxyPoolID > 0) {
		return nil
	}
	var currentKill int
	var currentPool sql.NullInt64
	err := conn.QueryRowContext(ctx, `SELECT kill_switch, proxy_pool_id FROM providers WHERE id = ?`, id).
		Scan(&currentKill, &currentPool)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: patch provider guard: %w", err)
	}
	kill := currentKill == 1
	if patch.KillSwitch != nil {
		kill = *patch.KillSwitch
	}
	pool := currentPool.Int64
	if patch.ProxyPoolID != nil {
		pool = *patch.ProxyPoolID
	}
	if kill && pool <= 0 {
		return ErrKillSwitchRequiresPool
	}
	return nil
}

// PatchProvider applies only the inline fields present in the patch.
func PatchProvider(ctx context.Context, conn *sql.DB, id int64, patch ProviderPatch) (bool, error) {
	if err := checkKillSwitchPatch(ctx, conn, id, patch); err != nil {
		return false, err
	}
	var sets []string
	var args []any
	if patch.Enabled != nil {
		sets = append(sets, "is_enabled = ?")
		args = append(args, boolInt(*patch.Enabled))
	}
	if patch.KillSwitch != nil {
		sets = append(sets, "kill_switch = ?")
		args = append(args, boolInt(*patch.KillSwitch))
	}
	if patch.KeyRotation != nil {
		if _, err := domain.ParseRotationStrategy(string(*patch.KeyRotation)); err != nil {
			return false, err
		}
		sets = append(sets, "key_rotation_strategy = ?")
		args = append(args, string(*patch.KeyRotation))
	}
	if patch.ProxyPoolID != nil {
		sets = append(sets, "proxy_pool_id = ?")
		args = append(args, nullableID(patch.ProxyPoolID))
	}
	if patch.Compat != nil {
		if err := patch.Compat.Validate(); err != nil {
			return false, err
		}
		raw, err := providerCompatJSON(*patch.Compat)
		if err != nil {
			return false, err
		}
		sets = append(sets, "compat_json = ?")
		args = append(args, raw)
	}
	if len(sets) == 0 {
		return false, nil
	}
	args = append(args, id)
	result, err := conn.ExecContext(ctx, "UPDATE providers SET "+strings.Join(sets, ", ")+" WHERE id = ?", args...)
	if err != nil {
		return false, fmt.Errorf("store: patch provider: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: patch provider rows: %w", err)
	}
	return affected > 0, nil
}

// DeleteProvider removes a provider and cascades its keys and models.
func DeleteProvider(ctx context.Context, conn *sql.DB, id int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("store: delete provider: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete provider rows: %w", err)
	}
	return affected > 0, nil
}
