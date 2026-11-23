package retention

import (
	"path/filepath"
	"strings"
	"testing"

	"gorizon-router/internal/db"
)

func TestFoldChunkQueryUsesTheCreatedAtIndex(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "plan.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(t.Context(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	rows, err := conn.Query(`EXPLAIN QUERY PLAN `+foldChunkQuery, 0, 1, retentionChunk)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, notUsed int
		var detail string
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan.WriteString(detail)
		plan.WriteByte('\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate plan: %v", err)
	}
	if !strings.Contains(plan.String(), "idx_request_logs_created_at") {
		t.Errorf("query plan does not use the created_at index:\n%s", plan.String())
	}
}
