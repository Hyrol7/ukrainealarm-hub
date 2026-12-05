package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Hyrol7/ukrainealarm-hub/internal/cast"
	"github.com/Hyrol7/ukrainealarm-hub/internal/collector"
	"github.com/Hyrol7/ukrainealarm-hub/internal/db"
	"github.com/go-sql-driver/mysql"
	_ "github.com/ncruces/go-sqlite3/driver"
)

// rootSocketDSN: імпорт запускають через sudo, а типовий вхід у MariaDB через сокет
// (unix_socket) пускає лише системного користувача з тим самим ім'ям — alerthub. Тож від
// root через сокет без пароля підключаємося як MariaDB root: та сама база, вхід тим самим
// способом. DSN з паролем чи tcp не змінюється.
func rootSocketDSN(dsn string, euid int) string {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || euid != 0 || cfg.Net != "unix" || cfg.Passwd != "" || cfg.User == "root" {
		return dsn
	}
	cfg.User = "root"
	return cfg.FormatDSN()
}

// importTables — що переноситься з колишніх SQLite-баз alertd і alertcast, стовпці як у них.
var importTables = []struct {
	from, table string
	cols        []string
}{
	{"alertd", "meta", []string{"k", "v"}},
	{"alertd", "regions", []string{"id", "name", "type", "parent_id", "state_id", "depth", "updated_ms"}},
	{"alertd", "events", []string{"id", "seq", "received_ms", "created_ms", "region_id", "state_id", "alarm_type", "status",
		"alert_level", "reason", "active", "active_cnt", "change", "source", "body_hash"}},
	{"alertd", "active_state", []string{"region_id", "alarm_type", "state_id", "active", "max_level", "reasons", "since_ms", "updated_ms"}},
	{"alertd", "sessions", []string{"id", "region_id", "state_id", "alarm_type", "started_ms", "ended_ms", "max_level", "reasons",
		"start_source", "end_source"}},
	{"alertd", "level_sessions", []string{"id", "region_id", "state_id", "alarm_type", "level", "started_ms", "ended_ms",
		"start_source", "end_source"}},
	{"alertcast", "tokens", []string{"id", "name", "hash", "created_ms", "expires_ms", "rpm", "streams", "regions", "nets",
		"allow_query", "last_seen_ms", "last_ip", "requests", "denied"}},
	{"alertcast", "metrics", []string{"t", "data"}},
	{"alertcast", "token_metrics", []string{"t", "token", "data"}},
	{"alertcast", "journal", []string{"t_ms", "kind", "text", "ip"}},
	{"alertcast", "admin_auth", []string{"id", "pw", "totp", "last_step"}},
}

// importCmd переносить дані з SQLite-баз alertd і alertcast у MariaDB alerthub.
func importCmd(dsn string, args []string) int {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	alertd := fs.String("alertd", "/var/lib/alertd/alerts.db", "SQLite-БД alertd (журнал тривог)")
	alertcast := fs.String("alertcast", "/var/lib/alertcast/alertcast.db", "SQLite-БД alertcast (токени, адмінка, метрики)")
	fs.SetOutput(os.Stdout)
	fs.Usage = func() {
		fmt.Printf("alerthub import [--alertd ФАЙЛ] [--alertcast ФАЙЛ]\n\n"+
			"Переносить журнал тривог (alertd) і токени, адмінку, метрики (alertcast) у MariaDB (%s).\n"+
			"Служби alertd, alertcast і alerthub мають бути зупинені; база alerthub — порожня.\n"+
			"Порожній шлях (--alertcast '') — пропустити цю базу.\n\n", db.Redact(dsn))
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if err := importDBs(rootSocketDSN(dsn, os.Geteuid()), map[string]string{"alertd": *alertd, "alertcast": *alertcast}); err != nil {
		fmt.Fprintln(os.Stderr, "помилка:", err)
		return 1
	}
	return 0
}

func importDBs(dsn string, files map[string]string) error {
	srcs := map[string]*sql.DB{}
	for name, p := range files {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		s, err := sql.Open("sqlite3", "file:"+p+"?mode=ro&_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		defer s.Close()
		srcs[name] = s
	}
	if len(srcs) == 0 {
		return errors.New("немає звідки імпортувати")
	}
	if err := collector.InitSchema(dsn); err != nil {
		return err
	}
	if err := cast.InitSchema(dsn); err != nil {
		return err
	}
	dst, err := db.Open(dsn)
	if err != nil {
		return err
	}
	defer dst.Close()
	for _, t := range []string{"events", "sessions", "tokens"} {
		var n int
		if err := dst.QueryRow("SELECT COUNT(*) FROM " + t).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("у %s уже є дані (%s: %d): імпорт лише в порожню базу", db.Redact(dsn), t, n)
		}
	}
	tx, err := dst.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	counts := map[string]int{}
	for _, it := range importTables {
		src := srcs[it.from]
		if src == nil {
			continue
		}
		var exists int
		if err := src.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name=?`, it.table).Scan(&exists); err != nil {
			return fmt.Errorf("%s: %w", files[it.from], err)
		}
		if exists == 0 {
			continue
		}
		n, err := copyTable(src, tx, it.table, it.cols)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", it.from, it.table, err)
		}
		counts[it.table] = n
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, it := range importTables {
		if n, ok := counts[it.table]; ok {
			fmt.Printf("  %-15s %d\n", it.table, n)
		}
	}
	fmt.Println("готово; запустіть службу: sudo systemctl start alerthub")
	return nil
}

// copyTable переносить рядки пачками по 500 (одна інструкція INSERT на пачку).
func copyTable(src *sql.DB, tx *sql.Tx, table string, cols []string) (int, error) {
	rows, err := src.Query(`SELECT "` + strings.Join(cols, `","`) + `" FROM "` + table + `"`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	replace := "INSERT"
	if table == "meta" {
		replace = "REPLACE" // epoch з alertd замість щойно створеного: нумерація подій триває
	}
	head := replace + " INTO `" + table + "` (`" + strings.Join(cols, "`,`") + "`) VALUES "
	one := "(" + strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",") + ")"
	var batch []any
	nrows, total := 0, 0
	flush := func() error {
		if nrows == 0 {
			return nil
		}
		_, err := tx.Exec(head+strings.TrimSuffix(strings.Repeat(one+",", nrows), ","), batch...)
		batch, nrows = batch[:0], 0
		return err
	}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return total, err
		}
		batch = append(batch, vals...)
		nrows++
		total++
		if nrows == 500 {
			if err := flush(); err != nil {
				return total, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return total, err
	}
	return total, flush()
}
