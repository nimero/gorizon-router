package resethint_test

import (
	"testing"
	"time"

	"gorizon-router/internal/resethint"
)

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"120", "2m30s", "Wed, 21 Oct 2026 07:28:00 GMT", "2026-11-23T12:00:00Z", "0", "-5", "1e9"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		wait, ok := resethint.Parse(value, time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC))
		if ok && wait <= 0 {
			t.Fatalf("Parse(%q) returned a non-positive wait %v", value, wait)
		}
	})
}
