package cast

import "io"

// Точки входу для alerthub (cmd/alerthub): роздача тривог у складі однієї служби.

// LoadConfig — налаштування роздачі зі змінних середовища.
func LoadConfig() Config { return loadConfig() }

// Validate — перевірка налаштувань.
func Validate(c Config) error { return validateConfig(c) }

func TokenCmd(cfg Config, args []string) int      { return tokenCmd(cfg, args) }
func TestRegionCmd(cfg Config, args []string) int { return testRegionCmd(cfg, args) }
func AdminCmd(cfg Config, args []string, in io.Reader, out io.Writer) int {
	return adminCmd(cfg, args, in, out)
}
func Check(cfg Config) int  { return checkCmd(cfg) }
func Verify(cfg Config) int { return verifyCmd(cfg) }

// SetVersion — версія для журналу, /stats і сторінок.
func SetVersion(v string) { version = v }

// LoadEnvFile — KEY=VALUE як EnvironmentFile у systemd; задає лише відсутні змінні.
func LoadEnvFile(path string) error { return loadEnvFile(path) }

// InitSchema створює таблиці роздачі в БД (для alerthub import).
func InitSchema(dsn string) error {
	t, err := OpenTokens(dsn)
	if err != nil {
		return err
	}
	defer t.db.Close()
	if _, err := NewMetrics(t.db); err != nil {
		return err
	}
	if _, err := NewJournal(t.db); err != nil {
		return err
	}
	_, err = NewAdminAuth(t.db)
	return err
}
