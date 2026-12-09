# Зміни

## 1.0.2

- Адмінка, журнал служби, `alerthub check` і `verify` називають частини однієї служби
  «збирач» і «роздача» замість alertd і alertcast. Помилки консольних команд більше не
  радять `systemctl status alertcast` / `journalctl -u alertcast`, а вказують на `alerthub`.
- Нові налаштування 2FA адмінки отримують у застосунку мітку `alerthub:admin` (наявні записи
  працюють далі).
- Документація: щоденні резервні копії бази за таймером systemd і відновлення
  ([maintenance.md](docs/maintenance.md#резервні-копії)); які шляхи пропускати через proxy
  (сторінці `/docs` потрібні `/docs.css` і `/docs.js`); брандмауер внутрішнього сервера;
  `IPAddressAllow` з власною адресою в тунелі; ключ підпису за перевіркою Cloudflare.
- Швидкий старт і встановлення беруть останній реліз автоматично.

## 1.0.1

- `sudo alerthub import` з типовим входом у MariaDB через сокет більше не падає з «Access denied
  for user 'alerthub'@'localhost'»: від root імпорт підключається до тієї ж бази як MariaDB root
  (теж через сокет, без пароля). Обхід для 1.0.0: `sudo -u alerthub alerthub import …`.
- `alerthub subscribe | update | unsubscribe` при запущеній службі йдуть через неї (сокет
  `ADMIN_SOCKET`, лише root), у її черзі запитів до API: більше не чекають нескінченно на ліміт
  і не потребують зупинки служби. Новий домен у `PUBLIC_HOOK_URL` — без перезапуску; новий
  `HOOK_SECRET` — після `systemctl restart alerthub`. Без служби запит іде напряму, як раніше.
- Якщо ключ підпису (`/webhook-public.pem`) закриває Cloudflare-перевірка, у журналі тепер
  виразна помилка з підказкою покласти ключ у `PUBKEY_FILE` замість голого «HTTP 403».
- `alerthub check` називає частини служби «збирач» і «роздача» замість alertd і alertcast.

## 1.0.0

Перший випуск: [ukrainealarm-alertd](https://github.com/Hyrol7/ukrainealarm-alertd) 1.0.1 і
[ukrainealarm-alertcast](https://github.com/Hyrol7/ukrainealarm-alertcast) 1.2.0 в одній службі.

- Одна програма `alerthub`: збирач (webhook + щохвилинна звірка з API) і роздача (API для
  пристроїв, потоки SSE, сумісність з v3, адмінка) в одному процесі; роздача читає збирача через
  слухач у пам'яті, без мережі й окремого порту.
- База — MariaDB 10.6+ / MySQL 8 замість двох файлів SQLite (`DB_DSN`); типово локальна MariaDB
  через сокет із входом за системним користувачем, без пароля.
- `alerthub import` — перенесення журналу, сесій, токенів, метрик і адмінки з SQLite-баз
  alertd і alertcast; нумерація подій (`epoch`) зберігається.
- Одна служба systemd `alerthub`, одні налаштування `/etc/alerthub/alerthub.env`, один
  інсталятор, що створює й базу в локальній MariaDB.
- Сервер без публічної адреси: webhook, API й адмінка — через proxy в тунелі
  (`TRUSTED_PROXIES`), опитування API — через proxy (`UA_API_BASE`).
- Локальний API збирача — на `LOCAL_LISTEN` під `/collector/`.
- Свіжість даних після старту видно за секунду (раніше — до 10 с).
