package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/netguard"
	"gorizon-router/internal/proxy"
)

// Probe reads one account's quota from a provider-specific endpoint.
type Probe interface {
	Probe(ctx context.Context, provider domain.Provider, key domain.ProviderKey) (Observation, error)
}

var defaultProbeClient = netguard.Client(10 * time.Second)

// OpenRouterProbe reads GET {base}/api/v1/auth/key. Balance is the remaining
// credit, limit minus usage; an unlimited key reports no balance.
type OpenRouterProbe struct {
	Client *http.Client
}

func (p OpenRouterProbe) Probe(ctx context.Context, provider domain.Provider, key domain.ProviderKey) (Observation, error) {
	ctx = proxy.WithRoute(ctx, probeRoute(provider, key))
	var body struct {
		Data struct {
			Usage float64  `json:"usage"`
			Limit *float64 `json:"limit"`
		} `json:"data"`
	}
	url := endpoint.Join(provider.BaseURL, "/api/v1/auth/key")
	if err := getJSON(ctx, p.Client, url, key, &body); err != nil {
		return Observation{}, err
	}

	obs := Observation{At: time.Now(), Currency: "USD"}
	if body.Data.Limit != nil {
		remaining := *body.Data.Limit - body.Data.Usage
		obs.Balance = &remaining
	}
	return obs, nil
}

// DeepSeekProbe reads GET {base}/user/balance.
type DeepSeekProbe struct {
	Client *http.Client
}

func (p DeepSeekProbe) Probe(ctx context.Context, provider domain.Provider, key domain.ProviderKey) (Observation, error) {
	ctx = proxy.WithRoute(ctx, probeRoute(provider, key))
	var body struct {
		BalanceInfos []struct {
			Currency     string `json:"currency"`
			TotalBalance string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	url := endpoint.Join(provider.BaseURL, "/user/balance")
	if err := getJSON(ctx, p.Client, url, key, &body); err != nil {
		return Observation{}, err
	}
	if len(body.BalanceInfos) == 0 {
		return Observation{}, errors.New("deepseek: response carries no balance info")
	}

	info := body.BalanceInfos[0]
	total, err := strconv.ParseFloat(info.TotalBalance, 64)
	if err != nil {
		return Observation{}, fmt.Errorf("deepseek: parse total_balance %q: %w", info.TotalBalance, err)
	}
	obs := Observation{At: time.Now(), Balance: &total, Currency: info.Currency}
	return obs, nil
}

func probeRoute(provider domain.Provider, key domain.ProviderKey) proxy.Route {
	route := proxy.Route{ProviderID: provider.ID}
	if provider.ProxyPoolID != nil {
		route.PoolID = *provider.ProxyPoolID
	}
	if key.StickyProxyID != nil {
		route.StickyProxyID = *key.StickyProxyID
	}
	return route
}

func getJSON(ctx context.Context, client *http.Client, rawURL string, key domain.ProviderKey, dst any) error {
	if client == nil {
		client = defaultProbeClient
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("quota probe: invalid provider URL: %w", err)
	}
	parsed.User = nil
	target := parsed.String()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("quota probe: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key.APIKey.Reveal())

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("quota probe: %s: %w", target, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("quota probe: %s returned %s", target, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(dst); err != nil {
		return fmt.Errorf("quota probe: decode %s: %w", target, err)
	}
	return nil
}
