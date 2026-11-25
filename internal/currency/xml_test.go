package currency_test

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorizon-router/internal/currency"
)

const cbrFixture = `<?xml version="1.0" encoding="windows-1251"?>
<ValCurs Date="25.11.2026" name="Foreign Currency Market">
  <Valute ID="R01235">
    <NumCode>840</NumCode>
    <CharCode>USD</CharCode>
    <Nominal>1</Nominal>
    <Name>Доллар США</Name>
    <Value>90,00</Value>
  </Valute>
  <Valute ID="R01375">
    <NumCode>156</NumCode>
    <CharCode>CNY</CharCode>
    <Nominal>100</Nominal>
    <Name>Юань</Name>
    <Value>1250,00</Value>
  </Valute>
</ValCurs>`

const ecbFixture = `<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
  <Cube><Cube time="2026-11-25">
    <Cube currency="USD" rate="0.9"/>
    <Cube currency="RUB" rate="100"/>
  </Cube></Cube>
</gesmes:Envelope>`

func xmlConfig(format string, baseURL string) currency.SyncConfig {
	cfg := currency.SyncConfig{URL: baseURL, Format: format}
	if err := cfg.Validate(); err != nil {
		panic(err)
	}
	return cfg
}

func TestParseCBRXMLRates(t *testing.T) {
	base, rates, err := currency.ParseXMLRates([]byte(cbrFixture), xmlConfig("cbr", "https://www.cbr.ru/scripts/XML_daily.asp"))
	if err != nil {
		t.Fatalf("ParseXMLRates: %v", err)
	}
	if base != "RUB" {
		t.Errorf("base = %q, want RUB", base)
	}
	if rates["USD"] != 90 {
		t.Errorf("USD = %v, want 90 RUB per USD", rates["USD"])
	}
	if rates["CNY"] != 12.5 {
		t.Errorf("CNY = %v, want 12.5 RUB per CNY after Nominal 100", rates["CNY"])
	}
}

func TestParseECBXMLRates(t *testing.T) {
	base, rates, err := currency.ParseXMLRates([]byte(ecbFixture), xmlConfig("ecb", "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"))
	if err != nil {
		t.Fatalf("ParseXMLRates: %v", err)
	}
	if base != "EUR" {
		t.Errorf("base = %q, want EUR", base)
	}
	if math.Abs(rates["USD"]-1.0/0.9) > 1e-9 {
		t.Errorf("USD = %v, want the inverse ECB quote", rates["USD"])
	}
	if math.Abs(rates["RUB"]-0.01) > 1e-9 {
		t.Errorf("RUB = %v, want 0.01 EUR per RUB", rates["RUB"])
	}
}

func TestRebaseToAnotherBase(t *testing.T) {
	rates, err := currency.Rebase("EUR", map[string]float64{"USD": 0.9, "RUB": 0.01}, "USD")
	if err != nil {
		t.Fatalf("Rebase: %v", err)
	}
	if rates["USD"] != 1 {
		t.Errorf("USD = %v, want 1", rates["USD"])
	}
	if math.Abs(rates["EUR"]-1.0/0.9) > 1e-9 {
		t.Errorf("EUR = %v, want 1/0.9", rates["EUR"])
	}
	if math.Abs(rates["RUB"]-0.01/0.9) > 1e-9 {
		t.Errorf("RUB = %v, want 0.01/0.9", rates["RUB"])
	}
}

func TestSyncOnceAppliesCBRRates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=windows-1251")
		_, _ = w.Write([]byte(cbrFixture))
	}))
	defer srv.Close()

	var applied *currency.Converter
	var appliedAt time.Time
	syncer := currency.NewSyncer(srv.Client(), func(context.Context) (currency.SyncConfig, error) {
		return xmlConfig("cbr", srv.URL), nil
	}, time.Hour, func() string { return "USD" }, func(_ context.Context, converter *currency.Converter, at time.Time) error {
		applied, appliedAt = converter, at
		return nil
	})
	if err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce: %v", err)
	}
	if applied == nil || applied.Base() != "USD" || appliedAt.IsZero() {
		t.Fatalf("applied = %v at %v", applied, appliedAt)
	}
	if got := applied.Convert(90, "RUB"); math.Abs(got-1) > 1e-9 {
		t.Errorf("90 RUB = %v USD, want 1", got)
	}
}

func TestSyncOnceRejectsGarbageXML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<broken>`))
	}))
	defer srv.Close()

	applied := false
	syncer := currency.NewSyncer(srv.Client(), func(context.Context) (currency.SyncConfig, error) {
		return xmlConfig("cbr", srv.URL), nil
	}, time.Hour, nil, func(context.Context, *currency.Converter, time.Time) error {
		applied = true
		return nil
	})
	if err := syncer.SyncOnce(context.Background()); err == nil {
		t.Fatal("garbage XML was accepted")
	}
	if applied {
		t.Fatal("garbage rates were applied")
	}
}
