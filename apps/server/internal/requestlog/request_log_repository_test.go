package requestlog

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/proteus/proteus-mock-server/apps/server/internal/auth"
	"github.com/proteus/proteus-mock-server/apps/server/internal/project"
	"github.com/proteus/proteus-mock-server/apps/server/internal/store"
)

func setup(t *testing.T) (*RequestLogRepository, *auth.User, *project.Project, *project.ProjectRepository) {
	t.Helper()
	ctx := context.Background()
	db := store.OpenTest(t)
	u := &auth.User{Email: "o@example.com", Name: "O", PasswordHash: "h"}
	if err := auth.NewUserRepository(db).Create(ctx, "", u); err != nil {
		t.Fatal(err)
	}
	pr := project.NewProjectRepository(db)
	p := &project.Project{OwnerID: u.ID, Name: "p"}
	if err := pr.Create(ctx, u.ID, p); err != nil {
		t.Fatal(err)
	}
	return NewRequestLogRepository(db), u, p, pr
}

func TestRequestLogRoundTrip(t *testing.T) {
	ctx := context.Background()
	repo, _, p, _ := setup(t)
	for _, matched := range []bool{true, false} {
		l := &RequestLog{ProjectID: p.ID, Method: "POST", Path: "/a", Status: 201,
			Headers: map[string]string{"X-A": "b"}, Body: "hello", DurationMs: 42, RuleMatched: matched}
		if err := repo.Create(ctx, l); err != nil {
			t.Fatal(err)
		}
		if l.ID == "" {
			t.Fatal("id not generated")
		}
	}
	got, err := repo.ListByProject(ctx, p.ID, 10, 0)
	if err != nil || len(got) != 2 {
		t.Fatalf("list = %d, %v", len(got), err)
	}
	l := got[0]
	if l.Method != "POST" || l.Path != "/a" || l.Status != 201 || l.Body != "hello" || l.DurationMs != 42 ||
		!reflect.DeepEqual(l.Headers, map[string]string{"X-A": "b"}) {
		t.Fatalf("unexpected log: %+v", l)
	}
	if got[0].RuleMatched == got[1].RuleMatched {
		t.Fatalf("rule_matched flag not round-tripped: %v %v", got[0].RuleMatched, got[1].RuleMatched)
	}
}

func TestRequestLogListNewestFirstAndPaging(t *testing.T) {
	ctx := context.Background()
	repo, _, p, _ := setup(t)
	base := time.Now().Add(-time.Hour)
	for i, path := range []string{"/1", "/2", "/3"} {
		l := &RequestLog{ProjectID: p.ID, Method: "GET", Path: path, Status: 200, LoggedAt: base.Add(time.Duration(i) * time.Minute)}
		if err := repo.Create(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := repo.ListByProject(ctx, p.ID, 2, 0)
	if len(got) != 2 || got[0].Path != "/3" || got[1].Path != "/2" {
		t.Fatalf("order wrong: %+v", got)
	}
	got, _ = repo.ListByProject(ctx, p.ID, 2, 2)
	if len(got) != 1 || got[0].Path != "/1" {
		t.Fatalf("offset wrong: %+v", got)
	}
}

func TestRequestLogDeleteOlderThan(t *testing.T) {
	ctx := context.Background()
	repo, _, p, _ := setup(t)
	now := time.Now()
	for path, at := range map[string]time.Time{"/old": now.Add(-25 * time.Hour), "/new": now.Add(-time.Hour)} {
		if err := repo.Create(ctx, &RequestLog{ProjectID: p.ID, Method: "GET", Path: path, Status: 200, LoggedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := repo.DeleteOlderThan(ctx, now.Add(-24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("deleted = %d, %v", n, err)
	}
	got, _ := repo.ListByProject(ctx, p.ID, 10, 0)
	if len(got) != 1 || got[0].Path != "/new" {
		t.Fatalf("wrong rows kept: %+v", got)
	}
	n, err = repo.DeleteOlderThan(ctx, now.Add(-24*time.Hour))
	if err != nil || n != 0 {
		t.Fatalf("second run = %d, %v", n, err)
	}
}

func TestRequestLogsSurviveProjectSoftDelete(t *testing.T) {
	ctx := context.Background()
	repo, u, p, pr := setup(t)
	if err := repo.Create(ctx, &RequestLog{ProjectID: p.ID, Method: "GET", Path: "/a", Status: 200}); err != nil {
		t.Fatal(err)
	}
	if err := pr.SoftDelete(ctx, u.ID, u.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ListByProject(ctx, p.ID, 10, 0); err != nil || len(got) != 1 {
		t.Fatalf("logs = %d, %v", len(got), err)
	}
}
