// Package responsecache stores exact upstream responses for replay. Lookups
// are a primary-key read in SQLite, only on requests that opted into caching.
package responsecache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// Defaults keep one tenant's cache growth bounded even when no setting was
// written. Admins can override them with cache_max_bytes and cache_max_rows.
const (
	DefaultMaxBytes int64 = 512 << 20
	DefaultMaxRows  int   = 10000
)

// Limits is the aggregate cache budget enforced on every Store.
type Limits struct {
	MaxBytes int64
	MaxRows  int
}

// Entry is one cached response owned by a single client key.
type Entry struct {
	ClientKeyID      int64
	Hash             string
	Model            string
	Modality         string
	ContentType      string
	Body             []byte
	PromptTokens     int64
	CompletionTokens int64
	ExpiresAt        time.Time
}

// Cache is the SQLite-backed exact response cache.
type Cache struct {
	db       *sql.DB
	ttl      time.Duration
	now      func() time.Time
	maxBytes int64
	maxRows  int
	stores   sync.WaitGroup
}

// New returns a cache that keeps entries for ttl within an aggregate budget.
// Omit limits to use DefaultMaxBytes and DefaultMaxRows.
func New(db *sql.DB, ttl time.Duration, now func() time.Time, limits ...Limits) *Cache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if now == nil {
		now = time.Now
	}
	budget := Limits{MaxBytes: DefaultMaxBytes, MaxRows: DefaultMaxRows}
	if len(limits) > 0 {
		if limits[0].MaxBytes > 0 {
			budget.MaxBytes = limits[0].MaxBytes
		}
		if limits[0].MaxRows > 0 {
			budget.MaxRows = limits[0].MaxRows
		}
	}
	return &Cache{db: db, ttl: ttl, now: now, maxBytes: budget.MaxBytes, maxRows: budget.MaxRows}
}

// Hash builds the cache key from the endpoint path and the full normalized
// body: JSON is canonicalized recursively, so field order and whitespace do
// not matter, but every field that can affect the response stays in the key.
func Hash(path string, body []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var payload any
	if err := dec.Decode(&payload); err != nil {
		return "", fmt.Errorf("responsecache: normalize body: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return "", errors.New("responsecache: normalize body: trailing JSON value")
		}
		return "", fmt.Errorf("responsecache: normalize body: %w", err)
	}
	// stream only selects the replay framing; the cached body is the same
	// non-stream response either way.
	if object, ok := payload.(map[string]any); ok {
		delete(object, "stream")
	}
	canonical, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("responsecache: canonicalize body: %w", err)
	}
	sum := sha256.Sum256(append([]byte(path+"\n"), canonical...))
	return hex.EncodeToString(sum[:]), nil
}

// Lookup returns an unexpired entry owned by clientKeyID and counts the hit.
func (c *Cache) Lookup(ctx context.Context, clientKeyID int64, hash string) (Entry, bool, error) {
	var (
		entry     Entry
		expiresAt int64
	)
	err := c.db.QueryRowContext(ctx, `
		SELECT model, modality, content_type, response_blob, prompt_tokens, completion_tokens, expires_at
		FROM response_cache
		WHERE client_key_id = ? AND hash = ? AND expires_at > ?
	`, clientKeyID, hash, c.now().Unix()).Scan(&entry.Model, &entry.Modality, &entry.ContentType, &entry.Body, &entry.PromptTokens, &entry.CompletionTokens, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("responsecache: lookup: %w", err)
	}
	entry.ClientKeyID = clientKeyID
	entry.Hash = hash
	entry.ExpiresAt = time.Unix(expiresAt, 0).UTC()
	if _, err := c.db.ExecContext(ctx, `
		UPDATE response_cache SET hit_count = hit_count + 1
		WHERE client_key_id = ? AND hash = ?
	`, clientKeyID, hash); err != nil {
		// A hit is still a hit: the counter is observability, not correctness.
	}
	return entry, true, nil
}

// StoreAsync persists an entry after the response has gone to the client.
// Wait blocks until every queued store finishes.
func (c *Cache) StoreAsync(entry Entry) {
	c.stores.Add(1)
	go func() {
		defer c.stores.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.Store(ctx, entry); err != nil {
			slog.Warn("responsecache: background store failed", "model", entry.Model, "error", err)
		}
	}()
}

// Wait blocks until the background stores queued so far finish.
func (c *Cache) Wait() { c.stores.Wait() }

// Store writes or refreshes an entry. The TTL starts now. A body larger than
// the whole cache budget is not stored, and the oldest rows are evicted until
// the aggregate budget fits.
func (c *Cache) Store(ctx context.Context, entry Entry) error {
	if entry.ClientKeyID <= 0 {
		return errors.New("responsecache: store: client key id is required")
	}
	if int64(len(entry.Body)) > c.maxBytes {
		return nil
	}
	if entry.ExpiresAt.IsZero() {
		entry.ExpiresAt = c.now().Add(c.ttl)
	}
	if entry.ContentType == "" {
		entry.ContentType = "application/json"
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("responsecache: store: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO response_cache (
			client_key_id, hash, model, modality, content_type, response_blob, prompt_tokens, completion_tokens,
			created_at, expires_at, hit_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (client_key_id, hash) DO UPDATE SET
			model = excluded.model,
			modality = excluded.modality,
			content_type = excluded.content_type,
			response_blob = excluded.response_blob,
			prompt_tokens = excluded.prompt_tokens,
			completion_tokens = excluded.completion_tokens,
			created_at = excluded.created_at,
			expires_at = excluded.expires_at
	`, entry.ClientKeyID, entry.Hash, entry.Model, entry.Modality, entry.ContentType, entry.Body, entry.PromptTokens, entry.CompletionTokens,
		c.now().Unix(), entry.ExpiresAt.Unix()); err != nil {
		return fmt.Errorf("responsecache: store: %w", err)
	}
	if err := c.evict(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("responsecache: commit store: %w", err)
	}
	return nil
}

// evict deletes the oldest rows until both the row and byte budgets fit. The
// stats row is trigger-maintained, so this does not scan every blob.
func (c *Cache) evict(ctx context.Context, tx *sql.Tx) error {
	var rows, bytes int64
	if err := tx.QueryRowContext(ctx,
		`SELECT total_rows, total_bytes FROM response_cache_stats WHERE id = 1`).Scan(&rows, &bytes); err != nil {
		return fmt.Errorf("responsecache: read cache budget: %w", err)
	}
	if rows <= int64(c.maxRows) && bytes <= c.maxBytes {
		return nil
	}

	candidates, err := tx.QueryContext(ctx, `
		SELECT rowid, LENGTH(response_blob)
		FROM response_cache
		ORDER BY created_at ASC, hit_count ASC, rowid ASC
	`)
	if err != nil {
		return fmt.Errorf("responsecache: list eviction candidates: %w", err)
	}
	var ids []int64
	for candidates.Next() {
		var id, size int64
		if err := candidates.Scan(&id, &size); err != nil {
			candidates.Close()
			return fmt.Errorf("responsecache: scan eviction candidate: %w", err)
		}
		ids = append(ids, id)
		rows--
		bytes -= size
		if rows <= int64(c.maxRows) && bytes <= c.maxBytes {
			break
		}
	}
	if err := candidates.Err(); err != nil {
		candidates.Close()
		return fmt.Errorf("responsecache: iterate eviction candidates: %w", err)
	}
	if err := candidates.Close(); err != nil {
		return fmt.Errorf("responsecache: close eviction candidates: %w", err)
	}
	if len(ids) == 0 {
		return nil
	}

	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM response_cache WHERE rowid IN (`+placeholders+`)`, args...); err != nil {
		return fmt.Errorf("responsecache: evict cache rows: %w", err)
	}
	return nil
}
