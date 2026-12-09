# Налаштування

Файл `/etc/alerthub/alerthub.env` (права `600`, власник root); зразок із поясненнями —
[deploy/alerthub.env.example](../deploy/alerthub.env.example). Після змін —
`sudo systemctl restart alerthub`. Некоректні значення не дадуть службі стартувати; причина —
у `journalctl -u alerthub`.

## База даних

| Змінна | Типово | Що |
|---|---|---|
| `DB_DSN` | `alerthub@unix(/run/mysqld/mysqld.sock)/alerthub` | MariaDB/MySQL, див. [database.md](database.md) |

## Прийом: webhook і API ukrainealarm

| Змінна | Типово | Що |
|---|---|---|
| `UA_TOKEN` | — | токен API ukrainealarm (обов'язково) |
| `HOOK_SECRET` | генерує `alerthub-install.sh` | секрет у шляху webhook: 24–128 символів `[A-Za-z0-9_-]` |
| `PUBLIC_HOOK_URL` | — | публічна адреса webhook, `https://<домен>/hook/<HOOK_SECRET>`; для `subscribe`, `update` і `check` |
| `HOOK_LISTEN` | `127.0.0.1:8787` | де приймати запити від reverse proxy |
| `POLL_INTERVAL` | `61s` (найменше можливе) | **частота опитування API**: як часто брати повний знімок `/alerts` і звіряти з ним стан (виправлення пропущених webhook). Менше за `API_MIN_GAP` не буває: тоді опитування раз на `API_MIN_GAP` |
| `API_MIN_GAP` | `61s` | мінімальний проміжок між будь-якими запитами до API (ліміт ~1/хв) |
| `MAX_SKEW` | `5m` | допустимий вік підпису webhook |
| `RETENTION` | `4320h` | скільки зберігати журнал подій (180 днів) |
| `LOG_EVENTS` | `1` | `1` — писати кожну зміну стану в журнал |
| `PUBKEY_FILE` | `/etc/alerthub/webhook-public.pem` (у шаблоні) | закріплений ключ підпису; порожньо — брати ключ з API ukrainealarm |
| `UA_API_BASE` | `https://api.ukrainealarm.com` | адреса API (лише https) |
| `ENV_FILE` | `/etc/alerthub/alerthub.env` | звідки ручні команди беруть налаштування |

## Роздача: API для пристроїв і адмінка

| Змінна | Типово | Що |
|---|---|---|
| `PUBLIC_LISTEN` | `127.0.0.1:8790` | публічний вхід (за reverse proxy) |
| `PUBLIC_IP_SOURCE` | `cf` | звідки адреса клієнта: `cf`, `xff`, `remote` (див. [proxy.md](proxy.md)) |
| `VPN_LISTEN` | вимкнено | окремий вхід лише для VPN, напр. `127.0.0.1:8791` |
| `VPN_IP_SOURCE` | `xff` | звідки адреса клієнта на VPN-вході |
| `VPN_ALLOW_QUERY` | `0` | `1` — приймати `?token=` і на VPN-вході |
| `ADMIN_LISTEN` | `127.0.0.1:8793` | адмінка: loopback, або адреса в тунелі разом із `TRUSTED_PROXIES`; `off` — вимкнено (див. [admin.md](admin.md)) |
| `ADMIN_IP_SOURCE` | `xff` | звідки адреса адміна (для журналу й блокувань) |
| `LOCAL_LISTEN` | `127.0.0.1:8792` | `/health`, `/stats`, локальний API збирача під `/collector/`; лише loopback |
| `PUBLIC_URL` | — | публічна адреса для `alerthub check` і QR-коду нового токена |
| `STALE_AFTER` | `5m` | через скільки без підтвердження з API ukrainealarm дані позначаються `stale` |
| `DEFAULT_RPM` | `60` | типовий ліміт запитів на хвилину для нового токена |
| `DEFAULT_STREAMS` | `2` | типова кількість одночасних потоків для нового токена |
| `MAX_STREAMS` | `2000` | потоків загалом |
| `MAX_STREAMS_PER_IP` | `20` | потоків з однієї адреси |
| `IP_RPM` | `300` | запитів на хвилину з однієї адреси (до перевірки токена) |
| `AUTH_FAIL_LIMIT` | `10` | невдалих спроб автентифікації до блокування адреси |
| `AUTH_FAIL_WINDOW` | `10m` | за який час рахуються спроби |
| `AUTH_BAN` | `15m` | на скільки блокується адреса |
| `MAX_REGIONS` | `64` | регіонів в одному запиті |
| `SITE_TITLE` | порожньо | назва вкладки на публічних сторінках |
| `TRUSTED_PROXIES` | порожньо | reverse proxy на **іншому** сервері, чиїм заголовкам вірити, як локальному: адреси чи мережі через кому, напр. `10.77.0.1` (IPv4 від /16, IPv6 від /48). Див. [proxy.md](proxy.md#сервер-без-публічної-адреси) |
| `CF_RANGES` | вбудовані | мережі Cloudflare через кому (якщо Cloudflare їх змінить) |
| `ADMIN_SOCKET` | `/run/alerthub/admin.sock` | сокет керування |
| `ENV_FILE` | `/etc/alerthub/alerthub.env` | звідки ручні команди беруть налаштування |

Тривалості — у форматі Go (`90s`, `5m`, `1h`) або числом секунд.

Якщо служба має з'єднуватися лише з відомими адресами, увімкніть обмеження ядром:
`sudo systemctl edit alerthub` →
```ini
[Service]
IPAddressDeny=any
IPAddressAllow=localhost 10.77.0.1 10.77.0.50
```
(`localhost` — reverse proxy й MariaDB на цьому сервері; `10.77.0.1` — proxy в тунелі чи
сервер БД; `10.77.0.50` — власна адреса в тунелі, якщо до alerthub за нею звертаються
програми на цьому ж сервері). Обмеження діє в обидва боки — і на вихідні, і на вхідні
з'єднання.
Без власного виходу в інтернет API ukrainealarm доступний через proxy — див.
[proxy.md](proxy.md#сервер-без-публічної-адреси).
