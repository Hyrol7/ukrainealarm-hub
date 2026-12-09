# База даних (MariaDB)

alerthub зберігає все в одній базі MariaDB 10.6+ (або MySQL 8): журнал тривог, поточний стан,
сесії тривог, дерево регіонів, токени, метрики, журнал подій і вхід в адмінку. Таблиці й
представлення служба створює сама під час старту.

## Підготовка

Якщо MariaDB на тому самому сервері, `alerthub-install.sh` робить це сам. Вручну:

```sql
CREATE DATABASE alerthub CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
-- вхід через сокет за системним користувачем alerthub, без пароля:
CREATE USER 'alerthub'@'localhost' IDENTIFIED VIA unix_socket;
GRANT ALL PRIVILEGES ON alerthub.* TO 'alerthub'@'localhost';
```

```ini
# /etc/alerthub/alerthub.env
DB_DSN=alerthub@unix(/run/mysqld/mysqld.sock)/alerthub
```

Сервер БД на іншій машині — звичайний користувач з паролем:

```sql
CREATE USER 'alerthub'@'10.0.0.%' IDENTIFIED BY '…';
GRANT ALL PRIVILEGES ON alerthub.* TO 'alerthub'@'10.0.0.%';
```

```ini
DB_DSN=alerthub:ПАРОЛЬ@tcp(10.0.0.5:3306)/alerthub
```

Формат `DB_DSN` — як у [go-sql-driver/mysql](https://github.com/go-sql-driver/mysql#dsn-data-source-name)
(можна додати `?tls=true`). Пароль у журнал не потрапляє: служба пише DSN без нього.

## Таблиці

Час у таблицях — UTC у мілісекундах; представлення `v_*` показують його в часовому поясі
сервера БД (для київського часу: `sudo timedatectl set-timezone Europe/Kyiv` і перезапуск MariaDB).

| Таблиця / представлення | Зміст |
|---|---|
| `meta` | службові значення, зокрема `epoch` — ідентифікатор цієї БД (див. [collector-api.md](collector-api.md)) |
| `regions` | дерево: область → район → громада (`parent_id`, `state_id` — ID області, `depth`) |
| `events` | кожна подія: `seq`, час джерела й отримання, регіон, область, тип, `status`, рівень, причина, знімок `active`, `change`, `source` (`webhook`/`poll`/`startup`) |
| `active_state` | поточні тривоги: регіон + тип → рівні, найвищий рівень, причини, початок |
| `sessions` | тривога від початку до відбою: тривалість, найвищий рівень (`Red` вище `Yellow`) |
| `level_sessions` | окремо кожна загроза: коли почалась і скінчилась ракетна небезпека / загроза БпЛА |
| `tokens` | токени пристроїв: налаштування й лічильники; сам токен не зберігається — лише SHA-256 |
| `metrics`, `token_metrics` | похвилинна статистика роздачі за останню добу (графіки адмінки) |
| `journal` | журнал подій роздачі (токени, входи в адмінку, стан джерела) |
| `admin_auth` | хеш пароля й секрет 2FA адмінки |
| `v_active` | поточні тривоги з назвами й тривалістю в хвилинах |
| `v_events` | журнал із назвами й затримкою `lag_ms` |
| `v_sessions` | історія тривог із тривалістю |
| `v_threats` | історія загроз із назвою (`ракетна небезпека` / `загроза БпЛА`) і тривалістю |

`sessions` і `level_sessions` мають обчислюваний стовпець `open_flag` (1 — тривога триває):
унікальний ключ на ньому не дає відкрити дві однакові тривоги одночасно.

## Корисні запити

```sql
-- Активні тривоги в області
SELECT * FROM v_active WHERE oblast = 'Вінницька область';

-- Тривоги за тиждень по областях
SELECT oblast, COUNT(*) n, SUM(minutes) mins FROM v_sessions
WHERE started_local > NOW() - INTERVAL 7 DAY GROUP BY oblast ORDER BY mins DESC;

-- Години ракетної небезпеки / загрози БпЛА за тиждень по областях
SELECT oblast, threat, COUNT(*) n, ROUND(SUM(minutes)/60, 1) hours FROM v_threats
WHERE started_local > NOW() - INTERVAL 7 DAY GROUP BY 1, 2 ORDER BY hours DESC;

-- Наскільки швидко доходять webhook
SELECT AVG(lag_ms), MAX(lag_ms) FROM v_events WHERE source = 'webhook';

-- Скільки змін першою побачила звірка, а не webhook
SELECT COUNT(*) FROM events WHERE source = 'poll';
```

Для аналітики краще окремий користувач лише з `SELECT`:

```sql
CREATE USER 'analyst'@'localhost' IDENTIFIED BY '…';
GRANT SELECT ON alerthub.* TO 'analyst'@'localhost';
```

## Зберігання

Події старші за `RETENTION` (типово 180 днів) видаляються раз на 6 годин. Сесії, загрози й
поточний стан зберігаються завжди.

Резервна копія без зупинки служби — `mariadb-dump --single-transaction`; щоденна копія за
таймером і відновлення — [maintenance.md](maintenance.md#резервні-копії). У копії — хеші
токенів, хеш пароля й секрет 2FA адмінки: зберігайте її так само закрито.

Якщо базу очистити, alerthub створить таблиці заново (з новим `epoch`) і відновить поточний
стан першою ж звіркою з API; історія й токени почнуться заново.

## Збої бази

Webhook приймаються й стан у пам'яті оновлюється навіть тоді, коли база недоступна: пристрої
отримують зміни як завжди. Запис повторюється кілька разів; втрачені події видно в
`/collector/stats` (`dropped`) і в `alerthub check`. Після перезапуску служби поточний стан
відновлюється з бази й одразу звіряється з API ukrainealarm.

## Перенесення з alertd і alertcast

Колишні служби зберігали дані в SQLite. `alerthub import` переносить їх у порожню базу alerthub
(журнал, сесії, `epoch` — нумерація подій триває; токени, метрики, журнал, адмінка):

```bash
sudo systemctl stop alertd alertcast alerthub
sudo alerthub import --alertd /var/lib/alertd/alerts.db --alertcast /var/lib/alertcast/alertcast.db
sudo systemctl start alerthub
```

Файли можна скопіювати з іншого сервера; `--alertcast ''` — пропустити цю базу.
