# Розробка

```
cmd/alerthub/          одна програма: запуск обох частин, CLI, імпорт із SQLite
internal/collector/    збирач: webhook, звірка з API ukrainealarm, стан, журнал у БД
internal/cast/         роздача: API для пристроїв, токени, потоки, адмінка
internal/db/           підключення до MariaDB
internal/dbtest/       окрема база MariaDB для кожного тесту
internal/testbin/alertd  збирач окремою програмою — лише для наскрізних тестів збирача
deploy/                служба systemd, інсталятор, оновлення, зразок налаштувань
```

Роздача читає збирача через слухач у пам'яті (без мережі й порту) тим самим протоколом, що
описано в [collector-api.md](collector-api.md); обидві частини пишуть в одну базу, таблиці не
перетинаються.

## Збірка

```bash
go build -o alerthub ./cmd/alerthub      # Go 1.26+, без cgo
scripts/package.sh 1.0.0                 # реліз: dist/alerthub-1.0.0.tar.gz і SHA256SUMS
```

## Тести

Потрібна MariaDB: кожен тест створює й видаляє власну базу. Типово — root через локальний
сокет; інакше `HUB_TEST_DSN` (без імені бази). Без доступної MariaDB тести бази пропускаються.

```bash
docker run -d --name hubdb -e MARIADB_ROOT_PASSWORD=test -p 3306:3306 mariadb:11.8   # або локальна
export HUB_TEST_DSN='root:test@tcp(127.0.0.1:3306)/'

go build -o /tmp/alerthub ./cmd/alerthub
go build -o /tmp/alertd ./internal/testbin/alertd
ALERTCAST_BIN=/tmp/alerthub ALERTD_BIN=/tmp/alertd go test ./...
go test -race ./...
go test -run '^$' -fuzz FuzzAPIRequest -fuzztime 30s ./internal/cast
go test -run '^$' -fuzz FuzzWebhookBody -fuzztime 30s ./internal/collector
```

`ALERTD_BIN` і `ALERTCAST_BIN` вмикають наскрізні тести бінарників (без них ці тести
пропускаються). CI робить усе це на кожен PR, плюс `govulncheck` і `systemd-analyze security`.

## Реліз

1. У `CHANGELOG.md` — розділ `## X.Y.Z` (саме з номером версії: без нього реліз зупиниться).
2. Actions → **release** → Run workflow → версія. Або тег: `git tag vX.Y.Z && git push --tags`.

Робочий процес тестує, збирає архів для amd64/arm64, додає атестацію походження й публікує
GitHub Release з текстом розділу CHANGELOG.
