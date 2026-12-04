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
	"sync/atomic"
	"time"
)

// Defaults keep one tenant's cache growth bounded even when no setting was
// written. Admins can override them with cache_max_bytes and cache_max_rows.
const (
	DefaultMaxBytes int64 = 512 << 20
	DefaultMaxRows  int   = 10000

	asyncStoreSlots  = 64
	asyncStoreBytes  = 64 << 20
	hitFlushInterval = 2 * time.Second
	hitFlushMax      = 512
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
	ttl      atomic.Int64
	now      func() time.Time
	maxBytes atomic.Int64
	maxRows  atomic.Int64

	stores        sync.WaitGroup
	storeSlots    chan struct{}
	storeBytes    atomic.Int64
	droppedStores atomic.Int64
	asyncMaxBytes int64

	lifecycleMu sync.RWMutex
	closed      bool

	hitMu      sync.Mutex
	hits       map[hitKey]int64
	lastFlush  time.Time
	flushing   atomic.Bool
	hitFlushes sync.WaitGroup
}

type hitKey struct {
	clientKeyID int64
	hash        string
}

// New returns a cache that keeps entries for ttl within an aggregate budget.
// Omit limits to use DefaultMaxBytes and DefaultMaxRows.
func New(db *sql.DB, ttl time.Duration, now func() time.Time, limits ...Limits) *Cache {
	if now == nil {
		now = time.Now
	}
	c := &Cache{
		db:            db,
		now:           now,
		storeSlots:    make(chan struct{}, asyncStoreSlots),
		asyncMaxBytes: asyncStoreBytes,
		hits:          map[hitKey]int64{},
		lastFlush:     time.Now(),
	}
	var budget Limits
	if len(limits) > 0 {
		budget = limits[0]
	}
	c.Configure(ttl, budget)
	return c
}

// Configure changes the lifetime and budget of a running cache. Zero values mean
// the defaults. Stored entries keep the expiry they were written with.
func (c *Cache) Configure(ttl time.Duration, limits Limits) {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if limits.MaxBytes <= 0 {
		limits.MaxBytes = DefaultMaxBytes
	}
	if limits.MaxRows <= 0 {
		limits.MaxRows = DefaultMaxRows
	}
	c.ttl.Store(int64(ttl))
	c.maxBytes.Store(limits.MaxBytes)
	c.maxRows.Store(int64(limits.MaxRows))
}

// Hash canonicalizes the path and JSON body into the cache key: field order
// and whitespace do not matter.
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
	// Stream requests never reach the cache, but a body that spells out the
	// flag must not address a second entry for the same completion.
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
	c.recordHit(clientKeyID, hash)
	return entry, true, nil
}

func (c *Cache) recordHit(clientKeyID int64, hash string) {
	c.lifecycleMu.RLock()
	if c.closed {
		c.lifecycleMu.RUnlock()
		return
	}
	c.hitMu.Lock()
	c.hits[hitKey{clientKeyID: clientKeyID, hash: hash}]++
	due := time.Since(c.lastFlush) >= hitFlushInterval || len(c.hits) >= hitFlushMax
	c.hitMu.Unlock()
	if !due {
		c.lifecycleMu.RUnlock()
		return
	}
	if !c.flushing.CompareAndSwap(false, true) {
		c.lifecycleMu.RUnlock()
		return
	}
	c.hitFlushes.Add(1)
	c.lifecycleMu.RUnlock()
	go func() {
		defer c.hitFlushes.Done()
		defer c.flushing.Store(false)
		c.flushHits()
	}()
}

func (c *Cache) flushHits() {
	c.hitMu.Lock()
	if len(c.hits) == 0 {
		c.lastFlush = time.Now()
		c.hitMu.Unlock()
		return
	}
	batch := c.hits
	c.hits = map[hitKey]int64{}
	c.lastFlush = time.Now()
	c.hitMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for key, count := range batch {
		if _, err := c.db.ExecContext(ctx, `
			UPDATE response_cache SET hit_count = hit_count + ?
			WHERE client_key_id = ? AND hash = ?
		`, count, key.clientKeyID, key.hash); err != nil {
			slog.Warn("responsecache: hit counter flush failed", "error", err)
		}
	}
}

// StoreAsync persists after the response is sent. The queue is bounded by slots
// and bytes; an overflowing store is dropped and counted.
func (c *Cache) StoreAsync(entry Entry) {
	// Holding the lifecycle read lock until the WaitGroup Add makes Wait
	// either see this store or observe closed before it launches.
	c.lifecycleMu.RLock()
	defer c.lifecycleMu.RUnlock()
	if c.closed {
		c.droppedStores.Add(1)
		return
	}
	size := int64(len(entry.Body))
	if size > c.asyncMaxBytes {
		c.droppedStores.Add(1)
		return
	}
	if c.storeBytes.Add(size) > c.asyncMaxBytes {
		c.storeBytes.Add(-size)
		c.droppedStores.Add(1)
		return
	}
	select {
	case c.storeSlots <- struct{}{}:
	default:
		c.storeBytes.Add(-size)
		c.droppedStores.Add(1)
		return
	}
	c.stores.Add(1)
	go func() {
		defer c.stores.Done()
		defer func() { <-c.storeSlots }()
		defer c.storeBytes.Add(-size)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.Store(ctx, entry); err != nil {
			slog.Warn("responsecache: background store failed", "model", entry.Model, "error", err)
		}
	}()
}

// DroppedStores reports background stores rejected by the async budget.
func (c *Cache) DroppedStores() int64 { return c.droppedStores.Load() }

// Wait drains queued stores and hit counts and rejects later ones, so call it
// before closing the database.
func (c *Cache) Wait() {
	c.lifecycleMu.Lock()
	c.closed = true
	c.lifecycleMu.Unlock()
	c.stores.Wait()
	c.hitFlushes.Wait()
	c.flushHits()
}

// Store writes or refreshes an entry with a fresh TTL. Bodies above the budget
// are skipped; the oldest rows are evicted to fit.
func (c *Cache) Store(ctx context.Context, entry Entry) error {
	if entry.ClientKeyID <= 0 {
		return errors.New("responsecache: store: client key id is required")
	}
	if int64(len(entry.Body)) > c.maxBytes.Load() {
		return nil
	}
	if entry.ExpiresAt.IsZero() {
		entry.ExpiresAt = c.now().Add(time.Duration(c.ttl.Load()))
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
	maxRows, maxBytes := c.maxRows.Load(), c.maxBytes.Load()
	if rows <= maxRows && bytes <= maxBytes {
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
		if rows <= maxRows && bytes <= maxBytes {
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
