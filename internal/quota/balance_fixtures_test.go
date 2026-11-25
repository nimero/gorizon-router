package quota_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBalanceFixturesAreValidJSON(t *testing.T) {
	dir := filepath.Join("testdata", "balance")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		t.Skip("testdata/balance is not present")
	}
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	checked := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatalf("%s: %v", entry.Name(), err)
		}
		var root any
		if err := json.Unmarshal(body, &root); err != nil {
			t.Errorf("%s: %v", entry.Name(), err)
			continue
		}
		if _, ok := root.(map[string]any); !ok {
			t.Errorf("%s: top-level JSON is not an object", entry.Name())
		}
		checked++
	}
	if checked == 0 {
		t.Skip("no balance fixtures")
	}
}
