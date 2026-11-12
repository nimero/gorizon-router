// Package videotask maps public video task ids to the provider and key that
// created them, so a later GET can poll the right account.
package videotask

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Task is one asynchronous video job.
type Task struct {
	ID             string
	ClientKeyID    int64
	ProviderID     int64
	ProviderKeyID  int64
	UpstreamTaskID string
	CreatedAt      time.Time
}

// Store persists tasks in video_tasks.
type Store struct {
	db *sql.DB
}

// NewStore returns a store over the migrated database.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Save inserts or refreshes a task.
func (s *Store) Save(ctx context.Context, task Task) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO video_tasks (task_id, client_key_id, provider_id, provider_key_id, upstream_task_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (task_id) DO UPDATE SET
			client_key_id = excluded.client_key_id,
			provider_id = excluded.provider_id,
			provider_key_id = excluded.provider_key_id,
			upstream_task_id = excluded.upstream_task_id,
			created_at = excluded.created_at
	`, task.ID, task.ClientKeyID, task.ProviderID, task.ProviderKeyID, task.UpstreamTaskID, task.CreatedAt.Unix())
	if err != nil {
		return fmt.Errorf("videotask: save %q: %w", task.ID, err)
	}
	return nil
}

// Get returns a task by public id.
func (s *Store) Get(ctx context.Context, id string) (Task, bool, error) {
	var (
		task      Task
		createdAt int64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT task_id, client_key_id, provider_id, provider_key_id, upstream_task_id, created_at
		FROM video_tasks WHERE task_id = ?
	`, id).Scan(&task.ID, &task.ClientKeyID, &task.ProviderID, &task.ProviderKeyID, &task.UpstreamTaskID, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, false, nil
	}
	if err != nil {
		return Task{}, false, fmt.Errorf("videotask: get %q: %w", id, err)
	}
	task.CreatedAt = time.Unix(createdAt, 0).UTC()
	return task, true, nil
}

// ExtractID pulls the upstream task id out of a provider response. Different
// providers name it differently, so the known keys are tried in order.
func ExtractID(body []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	for _, key := range []string{"id", "task_id", "taskId", "request_id"} {
		if id, ok := payload[key].(string); ok && id != "" {
			return id
		}
	}
	if data, ok := payload["data"].(map[string]any); ok {
		for _, key := range []string{"id", "task_id", "taskId", "request_id"} {
			if id, ok := data[key].(string); ok && id != "" {
				return id
			}
		}
	}
	return ""
}
