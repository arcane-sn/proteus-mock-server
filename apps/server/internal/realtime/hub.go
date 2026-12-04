// Package realtime serves mock realtime notification channels over SSE and
// WebSocket. Events are pushed by the admin API; clients only listen.
package realtime

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// Transport names a way a client is connected.
type Transport string

const (
	SSE       Transport = "sse"
	WebSocket Transport = "websocket"
)

const (
	historySize = 50
	subBuffer   = 32
)

// Event is one published notification. ID increases per channel.
type Event struct {
	ID        int64           `json:"id"`
	Event     string          `json:"event"`
	Data      json.RawMessage `json:"data"`
	Timestamp time.Time       `json:"ts"`
	Delivered int             `json:"delivered"`
}

// Counts is the number of live clients per transport.
type Counts struct {
	SSE       int `json:"sse"`
	WebSocket int `json:"websocket"`
}

// Sub is one connected client. Events arrive on C; Done is closed when the hub
// shuts down or the channel is removed.
type Sub struct {
	C    chan Event
	Done <-chan struct{}
	tr   Transport
}

type room struct {
	subs    map[*Sub]struct{}
	history []Event // oldest first, at most historySize
	seq     int64
	ctx     context.Context // cancelled when the channel is removed or the hub closes
	cancel  context.CancelFunc
	done    chan struct{}
}

// Hub fans events out to the clients of each channel. Publishing never blocks:
// a client whose buffer is full misses the event.
type Hub struct {
	mu     sync.Mutex
	rooms  map[string]*room
	root   context.Context
	cancel context.CancelFunc
	closed bool
}

// NewHub returns an empty Hub.
func NewHub() *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	return &Hub{rooms: map[string]*room{}, root: ctx, cancel: cancel}
}

// room returns the room of channelID, creating it. Caller holds h.mu.
func (h *Hub) room(channelID string) *room {
	rm := h.rooms[channelID]
	if rm == nil {
		ctx, cancel := context.WithCancel(h.root)
		rm = &room{subs: map[*Sub]struct{}{}, ctx: ctx, cancel: cancel, done: make(chan struct{})}
		h.rooms[channelID] = rm
	}
	return rm
}

// Subscribe adds a client to channelID. When after is non-nil, buffered events
// with an id greater than *after are returned (oldest first) with no gap
// between them and the live events. It returns the unsubscribe func.
func (h *Hub) Subscribe(channelID string, tr Transport, after *int64) (*Sub, []Event, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		// A closed hub hands out clients that are already finished.
		done := make(chan struct{})
		close(done)
		return &Sub{C: make(chan Event), Done: done, tr: tr}, nil, func() {}
	}
	rm := h.room(channelID)
	s := &Sub{C: make(chan Event, subBuffer), Done: rm.done, tr: tr}
	rm.subs[s] = struct{}{}
	var replay []Event
	if after != nil {
		for _, e := range rm.history {
			if e.ID > *after {
				replay = append(replay, e)
			}
		}
	}
	return s, replay, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if cur := h.rooms[channelID]; cur != nil {
			delete(cur.subs, s)
		}
	}
}

// Publish records an event and delivers it to every client of channelID.
func (h *Hub) Publish(channelID, event string, data json.RawMessage) Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return Event{Event: event, Data: data, Timestamp: time.Now().UTC()}
	}
	rm := h.room(channelID)
	rm.seq++
	e := Event{ID: rm.seq, Event: event, Data: data, Timestamp: time.Now().UTC()}
	for s := range rm.subs {
		select {
		case s.C <- e:
			e.Delivered++
		default:
		}
	}
	rm.history = append(rm.history, e)
	if len(rm.history) > historySize {
		rm.history = append([]Event(nil), rm.history[len(rm.history)-historySize:]...)
	}
	return e
}

// History returns the buffered events of channelID, newest first.
func (h *Hub) History(channelID string) []Event {
	h.mu.Lock()
	defer h.mu.Unlock()
	rm := h.rooms[channelID]
	out := []Event{}
	if rm == nil {
		return out
	}
	for i := len(rm.history) - 1; i >= 0; i-- {
		out = append(out, rm.history[i])
	}
	return out
}

// Counts returns the live clients of channelID per transport.
func (h *Hub) Counts(channelID string) Counts {
	h.mu.Lock()
	defer h.mu.Unlock()
	var c Counts
	if rm := h.rooms[channelID]; rm != nil {
		for s := range rm.subs {
			if s.tr == SSE {
				c.SSE++
			} else {
				c.WebSocket++
			}
		}
	}
	return c
}

// Context returns a context that ends when channelID is removed or the hub
// closes. Running sequences use it.
func (h *Hub) Context(channelID string) context.Context {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return h.root
	}
	return h.room(channelID).ctx
}

// Remove disconnects every client of channelID, stops its sequences and drops
// its history.
func (h *Hub) Remove(channelID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if rm := h.rooms[channelID]; rm != nil {
		rm.cancel()
		close(rm.done)
		delete(h.rooms, channelID)
	}
}

// Close disconnects all clients and stops all sequences. The hub stays unusable afterwards.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	h.cancel()
	for id, rm := range h.rooms {
		close(rm.done)
		delete(h.rooms, id)
	}
}
