package responsecache

import (
	"context"
	"fmt"
)

// Usage returns the number of stored responses and the bytes of their bodies.
func (c *Cache) Usage(ctx context.Context) (entries, size int64, err error) {
	if err := c.db.QueryRowContext(ctx,
		`SELECT total_rows, total_bytes FROM response_cache_stats WHERE id = 1`).Scan(&entries, &size); err != nil {
		return 0, 0, fmt.Errorf("responsecache: usage: %w", err)
	}
	return entries, size, nil
}

// Clear removes every stored response and reports how many there were.
func (c *Cache) Clear(ctx context.Context) (int64, error) {
	result, err := c.db.ExecContext(ctx, `DELETE FROM response_cache`)
	if err != nil {
		return 0, fmt.Errorf("responsecache: clear: %w", err)
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("responsecache: clear rows: %w", err)
	}
	return removed, nil
}
