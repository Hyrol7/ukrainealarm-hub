// Package db — підключення до MariaDB (або MySQL 8) для обох частин alerthub.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// DefaultDSN — локальна MariaDB через сокет, вхід за системним користувачем служби
// (unix_socket): пароль не потрібен і ніде не зберігається.
const DefaultDSN = "alerthub@unix(/run/mysqld/mysqld.sock)/alerthub"

// Table — спільні параметри таблиць: InnoDB, utf8mb4 з двійковим порівнянням
// (ідентифікатори й хеші порівнюються точно, з урахуванням регістру).
const Table = " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

// Open відкриває пул з'єднань і перевіряє, що сервер відповідає.
func Open(dsn string) (*sql.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("DB_DSN: %w", err)
	}
	if cfg.DBName == "" {
		return nil, fmt.Errorf("DB_DSN: не вказано базу даних (…/alerthub)")
	}
	cfg.Collation = "utf8mb4_bin"
	cfg.Loc = time.UTC
	cfg.MultiStatements = false
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.ReadTimeout == 0 {
		cfg.ReadTimeout = 30 * time.Second
	}
	if cfg.WriteTimeout == 0 {
		cfg.WriteTimeout = 30 * time.Second
	}
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	// суворий режим: обрізання чи неправильне значення — помилка, а не тихе спотворення даних
	if _, ok := cfg.Params["sql_mode"]; !ok {
		cfg.Params["sql_mode"] = "'STRICT_ALL_TABLES,NO_ZERO_DATE,ERROR_FOR_DIVISION_BY_ZERO,NO_ENGINE_SUBSTITUTION'"
	}
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(conn)
	db.SetConnMaxLifetime(10 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("MariaDB (%s): %w", Redact(dsn), err)
	}
	return db, nil
}

// Schema виконує інструкції, розділені рядком ";" у кінці, по одній.
func Schema(db *sql.DB, schema string) error {
	for _, st := range strings.Split(schema, ";\n") {
		if strings.TrimSpace(st) == "" {
			continue
		}
		if _, err := db.Exec(st); err != nil {
			return fmt.Errorf("%w\n%s", err, strings.TrimSpace(st))
		}
	}
	return nil
}

// Redact — DSN без пароля, для журналу й повідомлень.
func Redact(dsn string) string {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return "(некоректний DB_DSN)"
	}
	if cfg.Passwd != "" {
		cfg.Passwd = "***"
	}
	return cfg.FormatDSN()
}
