// Package retention runs the periodic cleanup that enforces the request log retention.
package retention

import (
	"context"
	"log/slog"
	"time"
)

const (
	// DefaultInterval is how often the cleanup runs.
	DefaultInterval = time.Hour
	// DefaultMaxAge is how long request logs are kept.
	DefaultMaxAge = 24 * time.Hour
)

// LogDeleter is the part of the request log repository the job needs.
type LogDeleter interface {
	DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error)
}

// Run deletes request logs older than maxAge every interval until ctx is cancelled.
// A failed run is logged and the job continues with the next tick. Run blocks until
// ctx is done; use Start to run it in a goroutine with a done channel.
func Run(ctx context.Context, repo LogDeleter, interval, maxAge time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = DefaultInterval
	}
	if maxAge <= 0 {
		maxAge = DefaultMaxAge
	}
	if logger == nil {
		logger = slog.Default()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := repo.DeleteOlderThan(ctx, time.Now().Add(-maxAge))
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				logger.Error("request log retention failed", "error", err)
				continue
			}
			logger.Debug("request log retention done", "deleted", n)
		}
	}
}

// Start runs Run in a goroutine and returns a channel that closes when it has returned.
func Start(ctx context.Context, repo LogDeleter, interval, maxAge time.Duration, logger *slog.Logger) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, repo, interval, maxAge, logger)
	}()
	return done
}
