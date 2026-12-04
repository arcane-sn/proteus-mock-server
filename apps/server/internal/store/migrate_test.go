package store

import (
	"testing"
)

func columnSet(t *testing.T, table string) map[string]bool {
	t.Helper()
	db := OpenTest(t)
	rows, err := db.Query("SELECT name FROM pragma_table_info('" + table + "')")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		cols[n] = true
	}
	return cols
}

func TestSchemaTablesAndAuditColumns(t *testing.T) {
	audit := []string{"created_at", "created_by", "updated_at", "updated_by", "deleted_at", "deleted_by"}

	for _, table := range []string{"users", "refresh_tokens", "projects", "project_members", "rules"} {
		cols := columnSet(t, table)
		if len(cols) == 0 {
			t.Fatalf("table %s missing", table)
		}
		for _, c := range audit {
			if !cols[c] {
				t.Errorf("%s missing audit column %s", table, c)
			}
		}
	}

	cols := columnSet(t, "request_logs")
	if len(cols) == 0 {
		t.Fatal("table request_logs missing")
	}
	for _, c := range audit {
		if cols[c] {
			t.Errorf("request_logs must not have audit column %s", c)
		}
	}
	if !cols["logged_at"] {
		t.Error("request_logs missing logged_at")
	}
}

func TestUsersEmailHasNoUniqueIndex(t *testing.T) {
	db := OpenTest(t)
	rows, err := db.Query("SELECT name, \"unique\" FROM pragma_index_list('users')")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var unique int
		if err := rows.Scan(&name, &unique); err != nil {
			t.Fatal(err)
		}
		if unique == 0 {
			continue
		}
		cr, err := db.Query("SELECT name FROM pragma_index_info('" + name + "')")
		if err != nil {
			t.Fatal(err)
		}
		for cr.Next() {
			var col string
			if err := cr.Scan(&col); err != nil {
				t.Fatal(err)
			}
			if col == "email" {
				t.Errorf("unique index %s covers users.email", name)
			}
		}
		cr.Close()
	}
}

func TestRequestLogsLoggedAtIndexed(t *testing.T) {
	db := OpenTest(t)
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_index_list('request_logs') l
		JOIN pragma_index_info(l.name) i WHERE i.name = 'logged_at'`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("request_logs.logged_at is not indexed")
	}
}
