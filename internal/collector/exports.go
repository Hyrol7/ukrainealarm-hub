package collector

import "github.com/Hyrol7/ukrainealarm-hub/internal/db"

// Точки входу для alerthub (cmd/alerthub): збирач тривог у складі однієї служби.

// LoadConfig — налаштування збирача зі змінних середовища.
func LoadConfig() Config { return loadConfig() }

// WebhookCmd — subscribe | update | unsubscribe.
func WebhookCmd(cfg Config, cmd string) { webhookCmd(cfg, cmd) }

// Check — перевірка ключа підпису, служби, API і публічної адреси; 0 — усе гаразд.
func Check(cfg Config) int { return checkCode(cfg) }

// SetVersion — версія для журналу, /stats і сторінок.
func SetVersion(v string) { version = v }

// InitSchema створює таблиці збирача в БД (для alerthub import).
func InitSchema(dsn string) error {
	d, err := db.Open(dsn)
	if err != nil {
		return err
	}
	defer d.Close()
	return dbSchema(d)
}
