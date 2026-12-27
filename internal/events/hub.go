package events

import (
	"encoding/json"
	"sync"
	"time"
)

const defaultSubscriberBuffer = 64

// Event is a single Server-Sent Event payload fanned out by the Hub.
type Event struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
	At   time.Time       `json:"at"`
}

// Hub is a thread-safe in-memory pub/sub hub for live SSE updates.
// Fan-out is strictly non-blocking: slow subscribers drop events instead of
// stalling producers or other clients.
type Hub struct {
	mu      sync.RWMutex
	subs    map[chan Event]struct{}
	bufSize int
}

// NewHub returns a new SSE event hub.
func NewHub() *Hub {
	return &Hub{
		subs:    make(map[chan Event]struct{}),
		bufSize: defaultSubscriberBuffer,
	}
}

// Subscribe registers a new event consumer and returns a receive-only channel
// alongside an idempotent unsubscribe function.
func (h *Hub) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, h.bufSize)

	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if _, ok := h.subs[ch]; ok {
				delete(h.subs, ch)
				close(ch)
			}
			h.mu.Unlock()
		})
	}
	return ch, cancel
}

// Publish marshals data once and performs a non-blocking broadcast to all subscribers.
func (h *Hub) Publish(eventType string, data any) {
	var raw json.RawMessage
	switch v := data.(type) {
	case json.RawMessage:
		raw = v
	case []byte:
		raw = json.RawMessage(v)
	case nil:
		raw = json.RawMessage("{}")
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		raw = b
	}

	ev := Event{
		Type: eventType,
		Data: raw,
		At:   time.Now().UTC(),
	}

	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs {
		select {
		case ch <- ev:
		default:
			// Drop event for slow subscriber to prevent head-of-line blocking.
		}
	}
}

// Subscribers returns the current count of connected subscribers.
func (h *Hub) Subscribers() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs)
}

// Close disconnects and closes all subscriber channels.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		delete(h.subs, ch)
		close(ch)
	}
}
