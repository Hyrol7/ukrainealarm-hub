// Package dbtest — окрема чиста база MariaDB для кожного тесту.
//
// HUB_TEST_DSN — DSN користувача, що може створювати й видаляти бази (без імені бази),
// типово root через локальний сокет. Якщо сервер недоступний, а HUB_TEST_DSN не задано,
// тести, яким потрібна БД, пропускаються.
package dbtest

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
)

var (
	mu      sync.Mutex
	created = map[string]string{}
	prefix  = func() string { var b [3]byte; rand.Read(b[:]); return "hubt_" + hex.EncodeToString(b[:]) + "_" }()
)

func admin(t testing.TB) (*mysql.Config, *sql.DB) {
	t.Helper()
	dsn, set := os.LookupEnv("HUB_TEST_DSN")
	if !set {
		dsn = "root@unix(/run/mysqld/mysqld.sock)/"
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("HUB_TEST_DSN: %v", err)
	}
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err == nil {
		err = db.Ping()
	}
	if err != nil {
		if !set {
			t.Skipf("MariaDB недоступна (%v); задайте HUB_TEST_DSN", err)
		}
		t.Fatalf("HUB_TEST_DSN: %v", err)
	}
	return cfg, db
}

// DSN повертає DSN окремої бази для ключа key (зазвичай шлях у t.TempDir()): той самий
// ключ — та сама база (як повторне відкриття файлу), інший — нова порожня. База
// видаляється після тесту, що її створив.
func DSN(t testing.TB, key string) string {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	if dsn, ok := created[key]; ok {
		return dsn
	}
	cfg, db := admin(t)
	defer db.Close()
	h := sha256.Sum256([]byte(key))
	name := prefix + hex.EncodeToString(h[:8])
	if _, err := db.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	cfg.DBName = name
	dsn := cfg.FormatDSN()
	created[key] = dsn
	t.Cleanup(func() {
		mu.Lock()
		delete(created, key)
		mu.Unlock()
		_, db := admin(t)
		defer db.Close()
		db.Exec("DROP DATABASE IF EXISTS `" + name + "`")
	})
	return dsn
}

// Open — пряме з'єднання з базою тесту (для перевірок у тестах).
func Open(t testing.TB, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
