package currency_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/currency"
)

func jsonSource(url string) currency.Source {
	return func(context.Context) (currency.SyncConfig, error) {
		return currency.SyncConfig{URL: url, Format: "json"}, nil
	}
}

func TestSyncOnceFetchesAndAppliesRates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"base":"EUR","rates":{"USD":0.9,"RUB":0.01}}`))
	}))
	defer srv.Close()

	var applied *currency.Converter
	syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), time.Hour, nil, func(_ context.Context, c *currency.Converter, _ time.Time) error {
		applied = c
		return nil
	})
	if err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce: %v", err)
	}
	if applied == nil || applied.Base() != "EUR" {
		t.Fatalf("applied = %v, want an EUR converter", applied)
	}
	if got := applied.Convert(10, "USD"); got != 9 {
		t.Errorf("10 USD = %v EUR, want 9", got)
	}
}

func TestSyncOnceRejectsBrokenResponses(t *testing.T) {
	tests := []struct {
		name string
		code int
		body string
	}{
		{"non-200", http.StatusInternalServerError, `{}`},
		{"malformed json", http.StatusOK, `{`},
		{"missing base", http.StatusOK, `{"rates":{"USD":1}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			applied := false
			syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), time.Hour, nil, func(context.Context, *currency.Converter, time.Time) error {
				applied = true
				return nil
			})
			if err := syncer.SyncOnce(context.Background()); err == nil {
				t.Fatal("SyncOnce succeeded on a broken response")
			}
			if applied {
				t.Fatal("broken rates were applied")
			}
		})
	}
}

func TestRunTicksAndStops(t *testing.T) {
	var calls atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"base":"USD","rates":{"EUR":1.1}}`))
	}))
	defer srv.Close()

	syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), 10*time.Millisecond, nil, func(context.Context, *currency.Converter, time.Time) error {
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		syncer.Run(ctx)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() < 2 {
		if time.Now().After(deadline) {
			t.Fatal("syncer did not tick")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("syncer did not stop")
	}
}

// A sync URL often carries an API key in its query string; the error a log
// records must not repeat it.
func TestSyncErrorsKeepOnlyTheHost(t *testing.T) {
	syncer := currency.NewSyncer(http.DefaultClient,
		jsonSource("http://127.0.0.1:1/rates?app_id=top-secret"), time.Hour, nil,
		func(context.Context, *currency.Converter, time.Time) error { return nil })

	err := syncer.SyncOnce(context.Background())
	if err == nil {
		t.Fatal("SyncOnce reached a closed port and returned no error")
	}
	if strings.Contains(err.Error(), "top-secret") {
		t.Fatalf("error %q leaks the query string", err)
	}
	if !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("error %q no longer names the endpoint host", err)
	}
}

// The CBR endpoint answers 403 to the default Go user agent, so the sync must
// introduce itself. A server that rejects anonymous clients proves it.
func TestSyncIdentifiesItsUserAgent(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.UserAgent()
		if !strings.Contains(seen, "gorizon-router") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Write([]byte(`{"base":"USD","rates":{"EUR":1.1}}`))
	}))
	defer srv.Close()

	syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), time.Hour, nil,
		func(context.Context, *currency.Converter, time.Time) error { return nil })
	if err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce: %v (user agent %q)", err, seen)
	}
	if !strings.Contains(seen, "gorizon-router") {
		t.Errorf("user agent = %q", seen)
	}
}

// A server-side hiccup is worth another attempt: the operator should not have
// to press the button twice.
func TestSyncRetriesServerErrors(t *testing.T) {
	var attempts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Write([]byte(`{"base":"USD","rates":{"EUR":1.1}}`))
	}))
	defer srv.Close()

	syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), time.Hour, nil,
		func(context.Context, *currency.Converter, time.Time) error { return nil })
	if err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
}

// A 4xx answer is a configuration problem: retrying it only hides the reason.
func TestSyncDoesNotRetryClientErrors(t *testing.T) {
	var attempts atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	syncer := currency.NewSyncer(srv.Client(), jsonSource(srv.URL), time.Hour, nil,
		func(context.Context, *currency.Converter, time.Time) error { return nil })
	err := syncer.SyncOnce(context.Background())
	if err == nil {
		t.Fatal("SyncOnce accepted a 403")
	}
	if got := attempts.Load(); got != 1 {
		t.Errorf("attempts = %d, want a single try", got)
	}
	if !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("error %q should name the status and the host", err)
	}
}
