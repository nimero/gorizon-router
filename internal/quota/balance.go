package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/netguard"
	"gorizon-router/internal/proxy"
)

var defaultProbeClient = netguard.Client(10 * time.Second)

// ProbeError describes a balance probe failure without carrying the response
// body or the provider secret.
type ProbeError struct {
	Code   string
	Detail string
	Keys   []string
}

func (e *ProbeError) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// ProbeBalance runs one configured balance probe for a provider key.
func ProbeBalance(ctx context.Context, client *http.Client, provider domain.Provider, key domain.ProviderKey) (Observation, error) {
	probe := provider.BalanceProbe
	if probe.Empty() {
		return Observation{}, errors.New("quota: balance probe is not configured")
	}
	if client == nil {
		client = defaultProbeClient
	}
	target := probe.Path
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		origin := endpoint.Origin(provider.BaseURL)
		if origin == "" {
			return Observation{}, fmt.Errorf("quota: balance probe needs an absolute base url")
		}
		target = origin + "/" + strings.TrimLeft(strings.TrimSpace(probe.Path), "/")
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return Observation{}, fmt.Errorf("quota: invalid balance probe url")
	}
	parsed.User = nil
	target = parsed.String()

	method := probe.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, probeRoute(provider, key)), method, target, nil)
	if err != nil {
		return Observation{}, fmt.Errorf("quota: build balance probe: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	applyBalanceAuth(req.Header, provider, key, probe)

	resp, err := client.Do(req)
	if err != nil {
		return Observation{}, fmt.Errorf("quota: balance probe: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Observation{}, fmt.Errorf("quota: read balance response: %w", err)
	}

	root, decodeErr := decodeBalanceBody(body)
	keys := topLevelKeys(root)
	if resp.StatusCode != http.StatusOK {
		return Observation{}, &ProbeError{Code: "http_status", Detail: strconv.Itoa(resp.StatusCode), Keys: keys}
	}
	if decodeErr != nil {
		return Observation{}, &ProbeError{Code: "invalid_json", Keys: keys}
	}

	currency, err := probeCurrency(root, probe, provider)
	if err != nil {
		return Observation{}, err
	}
	obs := Observation{At: time.Now()}
	balance, present, err := probeBalanceValue(root, probe)
	if err != nil {
		return Observation{}, err
	}
	if present {
		divisor := probe.Divisor
		if divisor <= 0 {
			divisor = 1
		}
		balance /= divisor
		obs.Balance = &balance
	}
	obs.Currency = currency
	return obs, nil
}

func decodeBalanceBody(body []byte) (any, error) {
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	return root, nil
}

func topLevelKeys(root any) []string {
	object, ok := root.(map[string]any)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func probeBalanceValue(root any, probe domain.BalanceProbe) (float64, bool, error) {
	if probe.Fields.Balance != "" {
		value, found := domain.LookupBalancePath(root, probe.Fields.Balance)
		if !found {
			return 0, false, &ProbeError{Code: "path_not_found", Detail: probe.Fields.Balance, Keys: topLevelKeys(root)}
		}
		if value == nil {
			return 0, false, nil
		}
		number, err := balanceNumber(value)
		if err != nil {
			return 0, false, &ProbeError{Code: "not_a_number", Detail: probe.Fields.Balance, Keys: topLevelKeys(root)}
		}
		return number, true, nil
	}
	totalValue, found := domain.LookupBalancePath(root, probe.Fields.Total)
	if !found {
		return 0, false, &ProbeError{Code: "path_not_found", Detail: probe.Fields.Total, Keys: topLevelKeys(root)}
	}
	usedValue, found := domain.LookupBalancePath(root, probe.Fields.Used)
	if !found {
		return 0, false, &ProbeError{Code: "path_not_found", Detail: probe.Fields.Used, Keys: topLevelKeys(root)}
	}
	if totalValue == nil || usedValue == nil {
		return 0, false, nil
	}
	total, err := balanceNumber(totalValue)
	if err != nil {
		return 0, false, &ProbeError{Code: "not_a_number", Detail: probe.Fields.Total, Keys: topLevelKeys(root)}
	}
	used, err := balanceNumber(usedValue)
	if err != nil {
		return 0, false, &ProbeError{Code: "not_a_number", Detail: probe.Fields.Used, Keys: topLevelKeys(root)}
	}
	return total - used, true, nil
}

func probeCurrency(root any, probe domain.BalanceProbe, provider domain.Provider) (string, error) {
	if probe.Fields.Currency != "" {
		if value, found := domain.LookupBalancePath(root, probe.Fields.Currency); found {
			if text, ok := value.(string); ok {
				code := domain.NormalizeCurrency(text)
				if code != "" {
					return code, nil
				}
			}
		}
	}
	if probe.Currency != "" {
		return probe.Currency, nil
	}
	return provider.PriceCurrency, nil
}

func balanceNumber(value any) (float64, error) {
	var (
		number float64
		err    error
	)
	switch typed := value.(type) {
	case json.Number:
		number, err = typed.Float64()
	case string:
		number, err = parseBalanceNumber(typed)
	case float64:
		number = typed
	default:
		return 0, fmt.Errorf("not a number")
	}
	if err != nil {
		return 0, err
	}
	// ParseFloat accepts "NaN" and "Inf"; neither is a balance, and a NaN
	// reaches json.Encode after the response headers are already written.
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, fmt.Errorf("not a finite number")
	}
	return number, nil
}

func parseBalanceNumber(raw string) (float64, error) {
	text := strings.ReplaceAll(strings.TrimSpace(raw), " ", "")
	if strings.Contains(text, ",") && !strings.Contains(text, ".") {
		text = strings.Replace(text, ",", ".", 1)
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, err
	}
	return number, nil
}

func applyBalanceAuth(header http.Header, provider domain.Provider, key domain.ProviderKey, probe domain.BalanceProbe) {
	for name, value := range provider.Compat.ExtraHeaders {
		header.Set(name, value)
	}
	for name, value := range probe.ExtraHeaders {
		header.Set(name, value)
	}
	secret := key.APIKey.Reveal()
	if probe.AuthHeader != "" || probe.AuthPrefix != nil {
		name := probe.AuthHeader
		if name == "" {
			name = "Authorization"
		}
		prefix := "Bearer "
		if probe.AuthPrefix != nil {
			prefix = *probe.AuthPrefix
		}
		header.Set(name, prefix+secret)
		return
	}
	if name, value, ok := provider.Compat.Auth(secret); ok {
		header.Set(name, value)
		return
	}
	scheme := provider.AuthScheme
	if scheme == "" {
		scheme = domain.DefaultAuthSchemeForProtocol(provider.Type, provider.APIProtocol)
	}
	switch scheme {
	case domain.AuthNone:
		return
	case domain.AuthXAPIKey:
		header.Set("x-api-key", secret)
	case domain.AuthXGoogAPIKey:
		header.Set("x-goog-api-key", secret)
	default:
		header.Set("Authorization", "Bearer "+secret)
	}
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
