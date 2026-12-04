package retention

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/requestlog"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func TestRunDeletesOldRowsKeepsNew(t *testing.T) {
	ctx := context.Background()
	db := store.OpenTest(t)
	u := &auth.User{Email: "o@example.com", Name: "O", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", u); err != nil {
		t.Fatal(err)
	}
	p := &project.Project{OwnerID: u.ID, Name: "p"}
	if err := project.NewProjectRepository(db).Create(ctx, u.ID, p); err != nil {
		t.Fatal(err)
	}
	repo := requestlog.NewRequestLogRepository(db)
	for _, at := range []time.Time{time.Now().Add(-25 * time.Hour), time.Now()} {
		l := &requestlog.RequestLog{ProjectID: p.ID, Method: "GET", Path: "/a", Status: 200, LoggedAt: at}
		if err := repo.Create(ctx, l); err != nil {
			t.Fatal(err)
		}
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := Start(runCtx, repo, 10*time.Millisecond, 24*time.Hour, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	deadline := time.Now().Add(2 * time.Second)
	for {
		got, err := repo.ListByProject(ctx, p.ID, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected 1 row left, got %d", len(got))
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("job did not stop after cancel")
	}
}

type failingRepo struct{ calls atomic.Int32 }

func (f *failingRepo) DeleteOlderThan(context.Context, time.Time) (int64, error) {
	f.calls.Add(1)
	return 0, errors.New("boom")
}

// syncBuffer is not needed: the buffer is read only after the job has stopped.
func TestRunLogsErrorAndKeepsRunning(t *testing.T) {
	repo := &failingRepo{}
	var buf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := Start(ctx, repo, 10*time.Millisecond, time.Hour, slog.New(slog.NewTextHandler(&buf, nil)))

	deadline := time.Now().Add(2 * time.Second)
	for repo.calls.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("job stopped after %d calls", repo.calls.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done

	if !strings.Contains(buf.String(), "boom") {
		t.Fatalf("error not logged: %q", buf.String())
	}
}

func TestRunReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := Start(ctx, &failingRepo{}, time.Hour, time.Hour, nil)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("job did not stop after cancel")
	}
}
