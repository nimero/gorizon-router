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
	"time"
)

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
	db  *sql.DB
	ttl time.Duration
	now func() time.Time
}

// New returns a cache that keeps entries for ttl.
func New(db *sql.DB, ttl time.Duration, now func() time.Time) *Cache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if now == nil {
		now = time.Now
	}
	return &Cache{db: db, ttl: ttl, now: now}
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
		return Entry{}, false, fmt.Errorf("responsecache: count hit: %w", err)
	}
	return entry, true, nil
}

// Store writes or refreshes an entry. The TTL starts now.
func (c *Cache) Store(ctx context.Context, entry Entry) error {
	if entry.ClientKeyID <= 0 {
		return errors.New("responsecache: store: client key id is required")
	}
	if entry.ExpiresAt.IsZero() {
		entry.ExpiresAt = c.now().Add(c.ttl)
	}
	if entry.ContentType == "" {
		entry.ContentType = "application/json"
	}
	_, err := c.db.ExecContext(ctx, `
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
		c.now().Unix(), entry.ExpiresAt.Unix())
	if err != nil {
		return fmt.Errorf("responsecache: store: %w", err)
	}
	return nil
}
