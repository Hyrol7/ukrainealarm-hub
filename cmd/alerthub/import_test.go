package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Hyrol7/ukrainealarm-hub/internal/dbtest"
)

// SQLite-бази, як у alertd і alertcast: по рядку в кожній таблиці (крім пропущеної level_sessions).
func TestImportFromSQLite(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"alertd": filepath.Join(dir, "alerts.db"), "alertcast": filepath.Join(dir, "alertcast.db")}
	rows := map[string][]any{
		"meta":          {"epoch", "0123456789abcdef"},
		"regions":       {"3", "Область 3", "State", nil, "3", 0, 1},
		"events":        {1, 7, 1000, 900, "3", "3", "AIR", "Activate", "Red", "Missile", `[{"alertLevel":"Red"}]`, 1, "start", "webhook", "h1"},
		"active_state":  {"3", "AIR", "3", `[]`, "Red", "Missile", 900, 1000},
		"sessions":      {1, "3", "3", "AIR", 900, nil, "Red", "Missile", "webhook", nil},
		"tokens":        {"abcd1234", "лампа", strings.Repeat("a", 64), 1, 0, 60, 1, `["3"]`, `[]`, 0, 0, "", 5, 0},
		"metrics":       {60, `{}`},
		"token_metrics": {60, "abcd1234", `{}`},
		"journal":       {1, "token", "додано", ""},
		"admin_auth":    {1, "pw", "totp", 0},
	}
	for _, it := range importTables {
		v, ok := rows[it.table]
		if !ok {
			continue
		}
		s, err := sql.Open("sqlite3", "file:"+files[it.from])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Exec(`CREATE TABLE "` + it.table + `" ("` + strings.Join(it.cols, `","`) + `")`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Exec(`INSERT INTO "`+it.table+`" VALUES (`+strings.TrimSuffix(strings.Repeat("?,", len(v)), ",")+`)`, v...); err != nil {
			t.Fatal(it.table, err)
		}
		s.Close()
	}
	dsn := dbtest.DSN(t, filepath.Join(dir, "hub"))
	if err := importDBs(dsn, files); err != nil {
		t.Fatal(err)
	}
	db := dbtest.Open(t, dsn)
	for tbl := range rows {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + tbl).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%s: %d %v", tbl, n, err)
		}
	}
	var epoch, name string
	db.QueryRow(`SELECT v FROM meta WHERE k='epoch'`).Scan(&epoch)
	db.QueryRow(`SELECT name FROM tokens`).Scan(&name)
	if epoch != "0123456789abcdef" || name != "лампа" {
		t.Fatalf("epoch %q name %q", epoch, name)
	}
	// відкрита сесія лишається відкритою (open_flag обчислюється)
	var open int
	db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE open_flag = 1`).Scan(&open)
	if open != 1 {
		t.Fatalf("open sessions: %d", open)
	}
	if err := importDBs(dsn, files); err == nil || !strings.Contains(err.Error(), "порожню") {
		t.Fatalf("second import: %v", err)
	}
}

func TestRootSocketDSN(t *testing.T) {
	sock := "alerthub@unix(/run/mysqld/mysqld.sock)/alerthub"
	if got := rootSocketDSN(sock, 0); !strings.HasPrefix(got, "root@unix(/run/mysqld/mysqld.sock)/alerthub") {
		t.Fatalf("root via socket: %s", got)
	}
	for _, tc := range []struct {
		dsn  string
		euid int
	}{
		{sock, 1000},
		{"alerthub:pw@unix(/run/mysqld/mysqld.sock)/alerthub", 0},
		{"alerthub@tcp(10.0.0.5:3306)/alerthub", 0},
	} {
		if got := rootSocketDSN(tc.dsn, tc.euid); got != tc.dsn {
			t.Fatalf("%s (euid %d) changed to %s", tc.dsn, tc.euid, got)
		}
	}
}
