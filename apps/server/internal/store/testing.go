package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// OpenTest opens a migrated temp-file database that is closed when the test ends.
// A temp file is used (not :memory:) so all pooled connections share one database.
func OpenTest(tb testing.TB) *sql.DB {
	tb.Helper()
	db, err := Open(filepath.Join(tb.TempDir(), "test.db"))
	if err != nil {
		tb.Fatalf("open test db: %v", err)
	}
	tb.Cleanup(func() { _ = db.Close() })
	if err := Migrate(db); err != nil {
		tb.Fatalf("migrate test db: %v", err)
	}
	return db
}
