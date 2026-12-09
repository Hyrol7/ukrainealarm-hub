# Встановлення

Потрібно: Linux із systemd (amd64 або arm64), MariaDB 10.6+ (чи MySQL 8) на цьому або іншому
сервері, домен і reverse proxy з HTTPS (Caddy, nginx) — на цьому сервері або на іншому з
публічною адресою ([proxy.md](proxy.md#сервер-без-публічної-адреси)), токен
[API ukrainealarm](https://api.ukrainealarm.com).

## 1. MariaDB

Якщо її ще немає: `sudo apt install mariadb-server`. Базу й користувача на цьому сервері
інсталятор створить сам; для іншого сервера БД — [database.md](database.md).

## 2. Програма

```bash
# остання версія (без API GitHub і його лімітів)
V=$(curl -fsSIL -o /dev/null -w '%{url_effective}' https://github.com/Hyrol7/ukrainealarm-hub/releases/latest); V=${V##*/v}
cd "$(mktemp -d)"
curl -fLO https://github.com/Hyrol7/ukrainealarm-hub/releases/download/v$V/alerthub-$V.tar.gz
curl -fLO https://github.com/Hyrol7/ukrainealarm-hub/releases/download/v$V/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
tar xzf alerthub-$V.tar.gz && sudo ./alerthub/alerthub-install.sh
```

Інсталятор створює користувача `alerthub`, службу, `/etc/alerthub/alerthub.env` з новим
`HOOK_SECRET`, базу в локальній MariaDB і після успіху прибирає за собою пакет.
Походження архіву (зібрано GitHub Actions цього репозиторію):
`gh attestation verify alerthub-$V.tar.gz --repo Hyrol7/ukrainealarm-hub`.

## 3. Налаштування

```bash
sudo nano /etc/alerthub/alerthub.env
```

Мінімум: `UA_TOKEN`, `PUBLIC_HOOK_URL` (секрет уже вписано, змініть лише домен), `PUBLIC_URL`.
Решта — [configuration.md](configuration.md).

## 4. Reverse proxy

Два сайти: webhook → `127.0.0.1:8787`, API для пристроїв → `127.0.0.1:8790`; за бажанням —
адмінка лише з VPN → `127.0.0.1:8793`. Приклади для Caddy, nginx і Cloudflare, а також для
сервера без публічної адреси — [proxy.md](proxy.md). Найпростіше (Caddy на цьому сервері):

```caddy
hook.example.com {
	reverse_proxy 127.0.0.1:8787
}
alerts.example.com {
	reverse_proxy 127.0.0.1:8790
}
```

## 5. Дані з alertd і alertcast (якщо були)

```bash
sudo alerthub import --alertd /шлях/alerts.db --alertcast /шлях/alertcast.db
```

Див. [database.md](database.md#перенесення-з-alertd-і-alertcast).

## 6. Запуск і перевірка

```bash
sudo systemctl start alerthub
sudo alerthub check
sudo alerthub subscribe                # підписка на webhook ukrainealarm
sudo alerthub admin setup              # пароль і 2FA адмінки (необов'язково)
sudo alerthub token add --name "Мій телефон" --regions 32
curl -H "Authorization: Bearer ac_…" "https://alerts.example.com/api/v1/status?regions=32"
```

## 7. Резервні копії

Щоденна копія бази за таймером systemd — [maintenance.md](maintenance.md#резервні-копії).

Далі: [tokens.md](tokens.md), [api.md](api.md), [maintenance.md](maintenance.md).
