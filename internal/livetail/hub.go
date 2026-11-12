// Package livetail fans request events out to admin SSE subscribers.
package livetail

import (
	"sync"

	"gorizon-router/internal/requestlog"
)

// Hub broadcasts events to every current subscriber. A slow subscriber
// loses events instead of blocking the request path.
type Hub struct {
	mu   sync.RWMutex
	subs map[chan requestlog.Event]struct{}
}

// NewHub returns an empty hub.
func NewHub() *Hub {
	return &Hub{subs: map[chan requestlog.Event]struct{}{}}
}

// Publish never blocks: a full subscriber channel drops the event.
func (h *Hub) Publish(event requestlog.Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

// Subscribe returns a channel and an unsubscribe function. The channel is
// closed on unsubscribe, after all publishers have released the hub lock.
func (h *Hub) Subscribe() (<-chan requestlog.Event, func()) {
	ch := make(chan requestlog.Event, 64)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		close(ch)
		h.mu.Unlock()
	}
}
