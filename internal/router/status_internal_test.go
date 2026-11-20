package router

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestClientCancelIsNotUpstreamFailure(t *testing.T) {
	if status := statusForError(fmt.Errorf("post: %w", context.Canceled)); status != 499 {
		t.Errorf("client cancel = %d, want 499", status)
	}
	if status := statusForError(errors.New("other")); status != 502 {
		t.Errorf("other error = %d, want 502", status)
	}
}
