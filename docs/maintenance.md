# Супровід

## Стан

```bash
systemctl status alerthub
sudo alerthub check                               # збирач (ключ, API, публічна адреса webhook) і роздача
curl -s localhost:8792/health                     # 200 — дані свіжі (звірка з API нещодавно вдалась)
curl -s localhost:8792/stats                      # роздача: потоки, токени, джерело
curl -s localhost:8792/collector/stats            # збирач: webhook, звірки, API, база
curl -s localhost:8792/collector/state | head     # усі активні тривоги
```

| Поле `/collector/stats` | Що показує | Норма |
|---|---|---|
| `webhooks.accepted` | прийняті webhook | зростає |
| `webhooks.rejected` | відхилені (невірний підпис чи без нього) | поодинокі — сканери |
| `reconcileFixes` | зміни, які звірка застосувала раніше за webhook | зростає — знімок API часто випереджає webhook |
| `webhookMisses` | звірка знайшла зміну, а webhook про неї не прийшов і за 3 хв | 0 або поодинокі |
| `massEndHeld` | масовий «відбій» зі знімка відкладено до підтвердження | поодинокі |
| `db.dropped` | події, які не вдалося записати в базу | 0 |
| `apiCalls1m`, `apiPausedUntil` | запити до API за хвилину; пауза після `429` | 1; порожньо |
| `sourceLag` | затримка ukrainealarm → сервер | медіана — секунди |

Ззовні: сайт webhook (`https://hook.example.com/s`) починається з `ok`, коли все гаразд, —
зручно для UptimeRobot тощо. Детальніше й з графіками — в адмінці ([admin.md](admin.md)).

## Журнал

```bash
journalctl -u alerthub -f                          # наживо
journalctl -u alerthub --since today | grep event  # зміни тривог за сьогодні
journalctl -u alerthub -p warning --since -1d      # лише попередження й помилки
```

`LOG_EVENTS=0` вимикає запис кожної зміни (лишаються старт, звірки й помилки).

## Оновлення

```bash
sudo alerthub-update            # остання версія, якщо новіша за встановлену
sudo alerthub-update 1.0.0      # конкретна версія (зокрема відкат)
```

Завантажує реліз з GitHub, перевіряє SHA256 (і походження, якщо на сервері є авторизований
`gh`), встановлює й перезапускає службу. Налаштування й база не змінюються. Перезапуск триває
мить; пристрої перепідключаються й отримують свіжий знімок, а зміну, що прийде саме тоді,
підбере наступна звірка з API. Що змінилось — [CHANGELOG.md](../CHANGELOG.md).

## Налаштування

```bash
sudo nano /etc/alerthub/alerthub.env
sudo systemctl restart alerthub
sudo alerthub check
```

## Webhook

```bash
sudo alerthub subscribe       # підписати PUBLIC_HOOK_URL
sudo alerthub update          # змінити адресу (новий домен чи HOOK_SECRET)
sudo alerthub unsubscribe
```

Коли служба працює, команди йдуть через неї, у її черзі запитів до API: зупиняти службу
не треба, команда лише чекає свого місця (до хвилини). Новий домен у `PUBLIC_HOOK_URL`
підхоплюється без перезапуску; новий `HOOK_SECRET` — лише після
`sudo systemctl restart alerthub`, інакше команда відмовить. Якщо служба не запущена,
запит іде напряму.

## Діагностика

| Ознака | Що перевірити |
|---|---|
| `check`: публічна адреса ✗ | reverse proxy і DNS сайту webhook, Cloudflare WAF ([proxy.md](proxy.md#перевірка)) |
| `check`: API ✗ або `apiPausedUntil` | `UA_TOKEN`; вихід до `UA_API_BASE` (proxy, `IPAddressAllow`) |
| `/health` 503 | звірка з API давно не вдавалась — див. рядок вище й журнал |
| журнал: `public key: … Cloudflare challenge` | ukrainealarm не віддає ключ підпису програмам: завантажте `/webhook-public.pem` у браузері й вкажіть файл у `PUBKEY_FILE` |
| `webhooks.rejected` росте | хтось підбирає адресу або ключ ukrainealarm змінився (у журналі — «public key changed») |
| служба не стартує: `MariaDB (…)` | `systemctl status mariadb`, `DB_DSN`, права користувача ([database.md](database.md)) |
| `db.dropped` > 0 | місце на диску сервера БД, журнал MariaDB |
| пристрій отримує `401` | токен відкликано, прострочено чи чужа адреса — `sudo alerthub token show <id>`, журнал в адмінці |

## Резервна копія

```bash
sudo mariadb-dump --single-transaction alerthub | gzip > /root/alerthub-$(date +%F).sql.gz
sudo cp /etc/alerthub/alerthub.env /root/alerthub.env.$(date +%F)
```

## Видалення

```bash
sudo alerthub unsubscribe
sudo systemctl disable --now alerthub
sudo rm -f /etc/systemd/system/alerthub.service /usr/local/bin/alerthub /usr/local/sbin/alerthub-update
sudo rm -rf /etc/alerthub
sudo systemctl daemon-reload
sudo userdel alerthub
# база: sudo mariadb -e "DROP DATABASE alerthub; DROP USER 'alerthub'@'localhost'"
```
