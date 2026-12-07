package collector

import (
	"context"

	"github.com/Hyrol7/ukrainealarm-hub/internal/db"
)

// Точки входу для alerthub (cmd/alerthub): збирач тривог у складі однієї служби.

// LoadConfig — налаштування збирача зі змінних середовища.
func LoadConfig() Config { return loadConfig() }

// WebhookCmd — subscribe | update | unsubscribe.
func WebhookCmd(cfg Config, cmd string) { webhookCmd(cfg, cmd) }

// Check — перевірка ключа підпису, служби, API і публічної адреси; 0 — усе гаразд.
func Check(cfg Config) int { return checkCode(cfg) }

// WebhookFunc — subscribe | update | unsubscribe для адреси url через запущену службу.
type WebhookFunc func(ctx context.Context, cmd, url string) (string, error)

// CheckHookURL — чи підходить PUBLIC_HOOK_URL для підписки (https, /hook/$HOOK_SECRET).
func CheckHookURL(cfg Config) error { return checkHookURL(cfg.PublicURL, cfg.HookSecret) }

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
