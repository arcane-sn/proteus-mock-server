package requestlog

import (
	"context"
	"log/slog"
)

// Recorder stores a log and publishes it to live subscribers.
type Recorder struct {
	repo *RequestLogRepository
	hub  *Hub
}

// NewRecorder returns a Recorder.
func NewRecorder(repo *RequestLogRepository, hub *Hub) *Recorder {
	return &Recorder{repo: repo, hub: hub}
}

// Record persists l and publishes it; failures are logged, never returned,
// so a logging problem cannot break a mock response.
func (rc *Recorder) Record(ctx context.Context, l *RequestLog) {
	if err := rc.repo.Create(ctx, l); err != nil {
		slog.Error("record request log", "err", err)
		return
	}
	rc.hub.Publish(l)
}
