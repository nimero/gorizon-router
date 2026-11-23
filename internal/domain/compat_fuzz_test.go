package domain_test

import (
	"encoding/json"
	"testing"

	"gorizon-router/internal/domain"
)

func FuzzParseCompat(f *testing.F) {
	for _, seed := range []string{
		`{}`,
		`{"role_mapping":{"developer":"system"},"merge_consecutive_roles":true}`,
		`{"strip_fields":["store"],"rename_fields":{"max_completion_tokens":"max_tokens"}}`,
		`{"endpoint_overrides":{"/v1/chat/completions":"/v1/chat"}}`,
		`{"role_mapping":{"a":"b"}}`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		cfg, err := domain.ParseCompat(raw)
		if err != nil {
			return
		}
		if _, err := json.Marshal(cfg); err != nil {
			t.Fatalf("marshal parsed compat: %v", err)
		}
	})
}
