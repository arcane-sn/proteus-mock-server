package requestlog

import "sync"

// Hub fans new request logs out to live subscribers, per project. A slow
// subscriber drops events instead of blocking the mock handler.
type Hub struct {
	mu   sync.Mutex
	subs map[string]map[chan *RequestLog]struct{}
}

// NewHub returns an empty Hub.
func NewHub() *Hub {
	return &Hub{subs: map[string]map[chan *RequestLog]struct{}{}}
}

// Subscribe returns a channel of logs for projectID and a func that unsubscribes.
func (h *Hub) Subscribe(projectID string) (<-chan *RequestLog, func()) {
	ch := make(chan *RequestLog, 64)
	h.mu.Lock()
	if h.subs[projectID] == nil {
		h.subs[projectID] = map[chan *RequestLog]struct{}{}
	}
	h.subs[projectID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs[projectID], ch)
		if len(h.subs[projectID]) == 0 {
			delete(h.subs, projectID)
		}
		h.mu.Unlock()
	}
}

// Publish sends l to every subscriber of its project without blocking.
func (h *Hub) Publish(l *RequestLog) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[l.ProjectID] {
		select {
		case ch <- l:
		default:
		}
	}
}
