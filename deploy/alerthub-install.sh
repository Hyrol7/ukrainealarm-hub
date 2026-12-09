#!/usr/bin/env bash
# Встановлення alerthub (Linux із systemd) з розпакованого релізу: sudo ./alerthub-install.sh
# Повторний запуск оновлює програму й не чіпає налаштувань і бази даних.
#
#   --keep    не видаляти пакет (цю теку, архів і SHA256SUMS поруч) після встановлення
#   --no-db   не створювати базу й користувача в локальній MariaDB
set -euo pipefail
cd "$(dirname "$0")"
PKG=$(pwd -P)
DOCS=https://github.com/Hyrol7/ukrainealarm-hub/blob/main/docs

KEEP=0 MKDB=1
for a in "$@"; do
  case $a in
    --keep) KEEP=1 ;;
    --no-db) MKDB=0 ;;
    *) echo "Невідомий параметр: $a"; exit 2 ;;
  esac
done

[[ $EUID -eq 0 ]] || { echo "Запустіть через sudo"; exit 1; }
command -v systemctl >/dev/null || { echo "Потрібен systemd (systemctl не знайдено)"; exit 1; }

case "$(uname -m)" in
  x86_64)  BIN=alerthub-linux-amd64 ;;
  aarch64) BIN=alerthub-linux-arm64 ;;
  *) echo "Непідтримувана архітектура: $(uname -m)"; exit 1 ;;
esac

id alerthub &>/dev/null || useradd --system --no-create-home --home-dir /var/lib/alerthub --shell /usr/sbin/nologin alerthub

install -m 0755 "$BIN" /usr/local/bin/alerthub.new
mv -f /usr/local/bin/alerthub.new /usr/local/bin/alerthub
install -m 0755 alerthub-update.sh /usr/local/sbin/alerthub-update
install -m 0644 alerthub.service /etc/systemd/system/alerthub.service
install -d -m 0750 -o root -g alerthub /etc/alerthub   # служба читає ключ підпису, але не alerthub.env (600)
install -m 0640 -o root -g alerthub webhook-public.pem /etc/alerthub/webhook-public.pem

ENV=/etc/alerthub/alerthub.env
NEW=0
if [[ ! -f $ENV ]]; then
  SECRET=$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')   # 48 hex-символів
  sed -e "s|^HOOK_SECRET=.*|HOOK_SECRET=$SECRET|" \
      -e "s|ВСТАВТЕ_HOOK_SECRET|$SECRET|" alerthub.env.example > "$ENV"
  chmod 600 "$ENV"; chown root:root "$ENV"
  NEW=1
  echo "Створено $ENV із новим HOOK_SECRET."
fi

# База в локальній MariaDB: користувач alerthub входить через сокет за системним
# користувачем (unix_socket), пароля немає. Лише якщо DB_DSN — типовий.
DSN=$(grep -E '^DB_DSN=' "$ENV" | cut -d= -f2- || true)
if [[ $MKDB -eq 1 && ( -z $DSN || $DSN == 'alerthub@unix(/run/mysqld/mysqld.sock)/alerthub' ) ]]; then
  if command -v mariadb >/dev/null && mariadb -e 'SELECT 1' >/dev/null 2>&1; then
    mariadb <<'SQL'
CREATE DATABASE IF NOT EXISTS alerthub CHARACTER SET utf8mb4 COLLATE utf8mb4_bin;
CREATE USER IF NOT EXISTS 'alerthub'@'localhost' IDENTIFIED VIA unix_socket;
GRANT ALL PRIVILEGES ON alerthub.* TO 'alerthub'@'localhost';
SQL
    echo "MariaDB: база alerthub і користувач alerthub@localhost (unix_socket) готові."
  else
    echo "Локальної MariaDB не знайдено: створіть базу й користувача самі і вкажіть DB_DSN ($DOCS/database.md)."
  fi
fi

systemctl daemon-reload
systemctl enable alerthub >/dev/null

if [[ $NEW -eq 0 ]] && grep -qE '^UA_TOKEN=.+' "$ENV"; then
  systemctl restart alerthub
  sleep 2
  systemctl --no-pager --lines=8 status alerthub || true
else
  echo
  echo "Далі:"
  echo "  1. Налаштування:  sudo nano $ENV"
  echo "                    UA_TOKEN=<токен ukrainealarm>, PUBLIC_HOOK_URL і PUBLIC_URL (ваш домен)"
  echo "  2. Reverse proxy: webhook → $(grep -E '^HOOK_LISTEN=' "$ENV" | cut -d= -f2), API → $(grep -E '^PUBLIC_LISTEN=' "$ENV" | cut -d= -f2): $DOCS/proxy.md"
  echo "  3. Дані з alertd/alertcast (якщо були): sudo alerthub import"
  echo "  4. Запуск:        sudo systemctl start alerthub"
  echo "  5. Перевірка:     sudo alerthub check"
  echo "  6. Підписка:      sudo alerthub subscribe"
  echo "  7. Адмінка:       sudo alerthub admin setup   (пароль і 2FA)"
  echo "  8. Перший токен:  в адмінці або sudo alerthub token add --name \"Мій телефон\""
  echo "  9. Резервні копії бази: $DOCS/maintenance.md#резервні-копії"
fi
VERSION=$(/usr/local/bin/alerthub version)
echo
echo "alerthub $VERSION встановлено. Оновлення: sudo alerthub-update"

# Прибирання: лише якщо це справді розпакований реліз (а не, скажімо, тека з кодом).
if [[ $KEEP -eq 0 && $(basename "$PKG") == alerthub && -f $PKG/alerthub-linux-amd64 && ! -e $PKG/.git && $PKG != / ]]; then
  PARENT=$(dirname "$PKG")
  cd /
  rm -rf -- "$PKG"
  rm -f -- "$PARENT/alerthub-$VERSION.tar.gz"
  if [[ -f $PARENT/SHA256SUMS ]] && grep -q "alerthub-$VERSION\.tar\.gz" "$PARENT/SHA256SUMS"; then
    rm -f -- "$PARENT/SHA256SUMS"
  fi
  echo "Файли встановлення видалено ($PKG). Перейдіть в іншу теку: cd ~"
fi
