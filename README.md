# ukrainealarm-hub — власний сервер повітряних тривог України

Одна служба, яка збирає тривоги з [ukrainealarm](https://api.ukrainealarm.com), зберігає їх у
MariaDB і віддає вашим пристроям через власний API: ESP8266/ESP32, телефонам, ботам, сайтам.

```
ukrainealarm ──підписаний webhook (за наявності змін)──►┐
ukrainealarm ◄──звірка: повний знімок раз на хвилину────┤ alerthub ──► MariaDB
                                                         │    │
               reverse proxy (TLS) ◄─────────────────────┘    └─ sudo alerthub token / admin
                 ├─ https://hook.example.com           лише ukrainealarm
                 ├─ https://alerts.example.com         API для пристроїв, /docs, таблиця тривог
                 └─ https://alerts-admin.example.com   лише VPN: адмінка (пароль + 2FA)
```

- **Два джерела.** Webhook приносить зміну за секунди; щохвилинна звірка з повним знімком
  API виправляє все, що webhook пропустив. Збій API (порожня відповідь, обрізаний JSON) ніколи
  не стає хибним «відбоєм».
- **Одна база.** Журнал подій, тривоги від початку до відбою, окремо ракетна небезпека й загроза
  БпЛА, дерево регіонів, токени — в MariaDB, з готовими представленнями для аналітики.
- **Миттєва роздача.** Зміна доходить до тисячі відкритих потоків (SSE) за ~15 мс; запит стану —
  мікросекунди. Після обриву пристрій отримує свіжий знімок — зміну неможливо загубити; коли
  джерело недоступне, віддається останній стан з позначкою `stale`.
- **Безпечно.** Підпис кожного webhook (RSA), токени пристроїв (у БД лише хеш) з лімітами,
  терміном дії, дозволеними регіонами й адресами; блокування підбору; справжня адреса клієнта,
  яку не підробити заголовком; вебадмінка лише через VPN з 2FA; служба під жорсткою ізоляцією
  systemd (`systemd-analyze security`: 1.1). Деталі — [docs/security.md](docs/security.md).
- **Сумісно.** Окрім власного компактного формату — ті самі `/api/v3/alerts…`, що в ukrainealarm:
  готові прошивки працюють, якщо змінити лише адресу й токен.
- **Сервер без публічної адреси.** Служба може жити вдома чи у внутрішній мережі, а HTTPS і
  вихід в інтернет — на сервері з публічною адресою через тунель
  ([docs/proxy.md](docs/proxy.md#сервер-без-публічної-адреси)).

## Швидкий старт

Потрібні Linux із systemd, MariaDB, домен з reverse proxy і токен API ukrainealarm.

```bash
# остання версія (без API GitHub і його лімітів)
V=$(curl -fsSIL -o /dev/null -w '%{url_effective}' https://github.com/Hyrol7/ukrainealarm-hub/releases/latest); V=${V##*/v}
cd "$(mktemp -d)"
curl -fLO https://github.com/Hyrol7/ukrainealarm-hub/releases/download/v$V/alerthub-$V.tar.gz
curl -fLO https://github.com/Hyrol7/ukrainealarm-hub/releases/download/v$V/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar xzf alerthub-$V.tar.gz && sudo ./alerthub/alerthub-install.sh   # база в локальній MariaDB — автоматично

sudo nano /etc/alerthub/alerthub.env      # UA_TOKEN, PUBLIC_HOOK_URL, PUBLIC_URL
# reverse proxy з HTTPS: webhook → 127.0.0.1:8787, API → 127.0.0.1:8790 — docs/proxy.md
sudo systemctl start alerthub
sudo alerthub check
sudo alerthub subscribe
sudo alerthub token add --name "Мій телефон" --regions 32
```

Далі — щоденна резервна копія бази ([docs/maintenance.md](docs/maintenance.md#резервні-копії)).

```bash
curl -H "Authorization: Bearer ac_…" "https://alerts.example.com/api/v1/status?regions=32"
```

## Документація

| Файл | Що |
|---|---|
| [docs/api.md](docs/api.md) | **API для пристроїв**: токени, стан, потоки, помилки, сумісність з ukrainealarm, приклади (інтерактивно — `/docs` на сервері) |
| [docs/install.md](docs/install.md) | перше розгортання крок за кроком |
| [docs/proxy.md](docs/proxy.md) | Caddy, nginx, Cloudflare; VPN; сервер без публічної адреси, брандмауер |
| [docs/database.md](docs/database.md) | MariaDB: підготовка, таблиці, запити, резервні копії, перенесення з alertd/alertcast |
| [docs/tokens.md](docs/tokens.md) | токени пристроїв і обмеження |
| [docs/admin.md](docs/admin.md) | вебадмінка: доступ через VPN, пароль + 2FA |
| [docs/maintenance.md](docs/maintenance.md) | стан, журнал, оновлення, резервні копії, діагностика, видалення |
| [docs/configuration.md](docs/configuration.md) | усі змінні `alerthub.env` |
| [docs/security.md](docs/security.md) | модель загроз і захист |
| [docs/collector-api.md](docs/collector-api.md) | локальний API збирача (для власних скриптів на сервері) |
| [docs/development.md](docs/development.md) | будова, збірка, тести, релізи |

## Походження

Об'єднує й замінює [ukrainealarm-alertd](https://github.com/Hyrol7/ukrainealarm-alertd)
(збирач) і [ukrainealarm-alertcast](https://github.com/Hyrol7/ukrainealarm-alertcast)
(роздача); їхні дані переносить `alerthub import`.

## Ліцензія

[MIT](LICENSE). Проєкт не пов'язаний з ukrainealarm.com; дані належать їхнім власникам,
користуйтеся відповідно до умов їхнього API.
