# Reverse proxy, Cloudflare, VPN і сервер без публічної адреси

alerthub слухає лише loopback (або адресу в тунелі, див. «Сервер без публічної адреси») по
HTTP; назовні його публікує reverse proxy з TLS.

| Вхід | Типово | Для чого |
|---|---|---|
| webhook (`HOOK_LISTEN`) | `127.0.0.1:8787` | `https://hook.example.com` — лише ukrainealarm |
| публічний (`PUBLIC_LISTEN`) | `127.0.0.1:8790` | `https://alerts.example.com` — пристрої з будь-якої мережі |
| VPN (`VPN_LISTEN`) | вимкнено, напр. `127.0.0.1:8791` | `https://alerts-vpn.example.com` — API лише з VPN |
| адмінка (`ADMIN_LISTEN`) | `127.0.0.1:8793` | `https://alerts-admin.example.com` — **лише з VPN** |
| локальний (`LOCAL_LISTEN`) | `127.0.0.1:8792` | `/health`, `/stats`, `/collector/…` — лише для цього сервера, ніколи не публікуйте |

Кожен вхід — окремий сайт (домен), і на кожен достатньо передавати **весь сайт**: alerthub
сам вирішує, що віддати світу, і на все невідоме відповідає однаковою 404.

### Які шляхи пропускати

Якщо proxy вміє обмежувати шляхи (Caddy `path`, nginx `location`, `wgctl site --paths` у
[wgctl-hub](https://github.com/Hyrol7/wgctl-hub)), зайве можна відсікати ще до alerthub:

| Сайт | Шляхи |
|---|---|
| webhook | `/hook/*`; за бажанням `/` і `/s` — для моніторингу |
| API | `/`, `/s`, `/docs`, `/docs/`, `/docs.css`, `/docs.js`, `/api/*` |
| адмінка | весь сайт (доступ і так лише з VPN) |

Сторінка `/docs` бере оформлення й скрипт із `/docs.css` і `/docs.js`: без них вона
відкривається без стилів і без інтерактивних прикладів. `alerthub check` перевіряє ланцюжок
запитами `POST /hook/…` і `GET /api/v1/me`, тож ці шляхи мають проходити.

## Сервер без публічної адреси

alerthub може жити на сервері без публічної адреси (вдома, у внутрішній мережі), а HTTPS,
Cloudflare і вихід в інтернет лишаються на сервері з публічною адресою; між ними — тунель
(WireGuard). Приклад: публічний сервер `10.77.0.1` з Caddy, alerthub на `10.77.0.50`.

```
ukrainealarm ──webhook──► публічний сервер (Caddy, TLS) ──тунель──► alerthub :8787
пристрої ──────API──────► публічний сервер (Caddy, TLS) ──тунель──► alerthub :8790
alerthub ──опитування API──тунель──► публічний сервер (Caddy) ──► https://api.ukrainealarm.com
```

```ini
# /etc/alerthub/alerthub.env на внутрішньому сервері
TRUSTED_PROXIES=10.77.0.1
HOOK_LISTEN=10.77.0.50:8787
PUBLIC_LISTEN=10.77.0.50:8790
ADMIN_LISTEN=10.77.0.50:8793
# Якщо внутрішній сервер не має власного виходу в інтернет:
UA_API_BASE=https://ua-api.example.com
# LOCAL_LISTEN лишається на 127.0.0.1
```

- Proxy на публічному сервері передає на `http://10.77.0.50:8787` (`…:8790`, `…:8793`) так
  само, як на локальний порт: `X-Forwarded-For` і `CF-Connecting-IP` не змінюйте. Трафік у
  тунелі вже зашифрований WireGuard.
- Режими `cf` і `xff` працюють як із локальним proxy; з'єднання з будь-якої іншої адреси
  тунелю отримують свою справжню адресу, підставлені заголовки ігноруються.
- Адмінка на адресі в тунелі приймає лише proxy, loopback і сам сервер (`alerthub check`);
  інші вузли VPN отримують 404.
- `TRUSTED_PROXIES` — лише адреса proxy, не вся мережа VPN.
- **API ukrainealarm через публічний сервер.** alerthub ходить до API лише по HTTPS, тож це
  окремий сайт proxy, доступний лише з тунелю, який передає запити на ukrainealarm як є
  (токен у заголовку `Authorization` proxy не змінює й у журнал не пише):

  ```caddy
  ua-api.example.com {
  	@outside not remote_ip 10.77.0.50
  	respond @outside 404
  	reverse_proxy https://api.ukrainealarm.com {
  		header_up Host api.ukrainealarm.com
  	}
  }
  ```

  З wgctl-hub такий сайт створює `wgctl site add ua-api https://api.ukrainealarm.com
  --external` (доступ — лише ключу внутрішнього сервера).

  Новий ключ підпису webhook (`/webhook-public.pem`) alerthub теж бере через цю адресу, коли
  закріплений файлом ключ перестає підходити. Але ukrainealarm закриває цей файл
  перевіркою Cloudflare для програм (403, «Just a moment…»), тож автоматично ключ зазвичай
  не оновиться: тримайте його в `PUBKEY_FILE`, а якщо в журналі з'явиться `public key: …
  Cloudflare challenge`, завантажте новий у браузері.
- **Обмеження з'єднань ядром** (необов'язково): `sudo systemctl edit alerthub` →

  ```ini
  [Service]
  IPAddressDeny=any
  IPAddressAllow=localhost 10.77.0.1 10.77.0.50
  ```

  Обмеження діє в обидва боки: служба зможе з'єднуватися лише з MariaDB на цьому сервері й
  з proxy і приймати з'єднання лише від них. Власна адреса в тунелі (`10.77.0.50`) потрібна,
  якщо програми на цьому ж сервері (бот, скрипти) звертаються до alerthub за нею — для ядра
  це не `localhost`. Вмикайте, коли `UA_API_BASE` уже йде через proxy: інакше служба не
  дістанеться до API ukrainealarm.
- **Брандмауер на внутрішньому сервері.** alerthub слухає лише адресу в тунелі, але Linux
  приймає пакети на будь-яку свою адресу з будь-якого інтерфейсу: пристрій у локальній
  мережі, якому прописали маршрут, дістанеться до портів напряму, в обхід proxy і його
  обмежень. Пропускайте до служби лише proxy через тунель. Приклад `/etc/nftables.conf`
  (тунель `wg0`, локальна мережа `eth0` 192.168.1.0/24, хаб WireGuard слухає UDP 51820;
  SSH — через тунель і, як запасний вхід, з локальної мережі):

  ```nft
  #!/usr/sbin/nft -f
  flush ruleset
  table inet filter {
    chain input {
      type filter hook input priority filter; policy drop;
      iif lo accept
      ct state established,related accept
      ct state invalid drop
      meta l4proto { icmp, ipv6-icmp } accept
      udp sport 51820 accept
      iifname "wg0" ip saddr 10.77.0.1 tcp dport { 22, 8787, 8790, 8793 } accept
      iifname "eth0" ip saddr 192.168.1.0/24 tcp dport 22 accept
    }
    chain forward { type filter hook forward priority filter; policy drop; }
  }
  ```

  Застосовуйте з автовідкатом, не закриваючи поточну SSH-сесію:

  ```bash
  sudo nft -c -f /etc/nftables.conf && echo SYNTAX_OK
  sudo systemd-run --on-active=5min --unit=nft-rollback /usr/sbin/nft flush ruleset
  sudo nft -f /etc/nftables.conf
  # у новому вікні: вхід SSH, sudo alerthub check, сайти відкриваються — тоді:
  sudo systemctl stop nft-rollback.timer && sudo systemctl enable nftables
  ```

  Якщо щось зламалося, за 5 хвилин правила знімуться самі.

## Webhook

| Запит | Відповідь alerthub |
|---|---|
| `GET`/`HEAD /` | нейтральна сторінка «Тут тихо.» з індикатором стану |
| `GET /s` | три слова для індикатора, напр. `ok ok ok` |
| `POST /hook/<HOOK_SECRET>` | webhook ukrainealarm (тіло ≤ 256 КБ) |
| будь-що інше | однакова 404 «Тут нічого немає.» — і для неправильного секрету чи методу |

Інші сторінки: 401 (невірний підпис), 413 (завелике тіло), 500 (внутрішня помилка,
подробиці — в журналі), 503 (ключ підпису ще не завантажений, з `Retry-After`).

### Секрет у журналах

ukrainealarm дозволяє задати лише URL, тож секрет — у шляху, і reverse proxy зазвичай
пише його в журнал доступу. Секрет — додатковий шар: головний захист — RSA-підпис,
без приватного ключа ukrainealarm webhook не підробити навіть зі знанням секрету.
Але краще не писати його в журнали — приклади нижче це роблять. Якщо секрет
засвітився, змініть його: новий `HOOK_SECRET` і `PUBLIC_HOOK_URL`, `sudo systemctl
restart alerthub`, `sudo alerthub update`.

### Caddy

```caddy
hook.example.com {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8787

	log {
		output file /var/log/caddy/alerts-access.log
		format filter {
			wrap json
			fields {
				request>uri regexp ^/hook/.* /hook/…
			}
		}
	}
}
```

Caddy сам отримає сертифікат Let's Encrypt. Якщо журнал доступу не потрібен,
приберіть блок `log` — за замовчуванням Caddy журнал доступу не пише.

### nginx

```nginx
map $request_uri $alerthub_log_uri {
    ~^/hook/   "/hook/…";
    default    $request_uri;
}
log_format alerthub '$remote_addr [$time_local] "$request_method $alerthub_log_uri" $status $body_bytes_sent';

server {
    listen 443 ssl;
    http2 on;
    server_name hook.example.com;
    ssl_certificate     /etc/letsencrypt/live/hook.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hook.example.com/privkey.pem;

    access_log /var/log/nginx/alerthub.log alerthub;
    client_max_body_size 256k;

    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_read_timeout 20s;
    }
}
```

### Cloudflare (необов'язково)

Cloudflare приховує IP сервера й відсікає сміття ще до нього. Для webhook треба
зняти перевірки, що ламають запити від серверів:

| Що | Значення |
|---|---|
| DNS | запис домену → IP сервера, **Proxied** |
| SSL/TLS | **Full (strict)** |
| Security → WAF → Custom rules → **Skip** | `(http.host eq "hook.example.com" and starts_with(http.request.uri.path, "/hook/"))` → пропустити: remaining custom rules, rate limiting, managed rules, Super Bot Fight Mode; у *More components* — Browser Integrity Check, Security Level |
| Security → Settings | **Bot Fight Mode вимкнений** (на безкоштовному тарифі Skip його може не обходити) |

Додатково можна відсікти все зайве (правило **Block**, нижче за Skip):

```
(http.host eq "hook.example.com" and not (
  (http.request.method eq "POST" and starts_with(http.request.uri.path, "/hook/")) or
  (http.request.method in {"GET" "HEAD"} and http.request.uri.path in {"/" "/s"})))
```

На сервері відкрийте 443 лише для [діапазонів Cloudflare](https://www.cloudflare.com/ips/),
щоб обійти Cloudflare напряму було неможливо. alerthub у журналі показує адресу клієнта
з `CF-Connecting-IP`, якщо заголовок є.

### Перевірка

```bash
curl -s https://hook.example.com/ | grep '<h1>'     # <h1>Тут тихо.</h1>
curl -s https://hook.example.com/x | grep '<h1>'    # <h1>Тут нічого немає.</h1>
sudo alerthub check                                      # рядок «публічна адреса» ✓
```

| Помилка в `check` | Причина |
|---|---|
| `403` | блокує CDN/фаєрвол (Cloudflare WAF, Bot Fight Mode) |
| `404 від alerthub` | `HOOK_SECRET` у `PUBLIC_HOOK_URL` не збігається з `HOOK_SECRET` |
| `404` | reverse proxy не передає шлях на alerthub |
| `503 … ключ підпису` | alerthub працює, але ще не завантажив ключ |
| `502`/`503` | alerthub не запущений або proxy не бачить `HOOK_LISTEN` |

## API для пристроїв

### Справжня адреса клієнта

Від неї залежать обмеження токенів за адресою, ліміти й блокування підбору, тому кожен вхід
має власне правило (`*_IP_SOURCE`):

| Значення | Звідки адреса | Коли |
|---|---|---|
| `cf` | `CF-Connecting-IP`, але **лише** якщо до proxy з'єднався вузол Cloudflare (останній запис `X-Forwarded-For` — у мережах Cloudflare); інакше — адреса, з якої з'єднались з proxy | сайт за Cloudflare |
| `xff` | останній запис `X-Forwarded-For` — його дописує сам proxy | proxy без Cloudflare; VPN-сайт |
| `remote` | адреса TCP-з'єднання | без proxy |

Заголовкам alerthub вірить лише тоді, коли з'єднання прийшло з loopback (від вашого proxy)
або з адреси з `TRUSTED_PROXIES` (proxy на іншому сервері, див. нижче).
Перевірка мереж Cloudflare в режимі `cf` захищає від випадку, коли публічний сайт доступний
ще й з VPN: тоді клієнт міг би підставити будь-який `CF-Connecting-IP`, але alerthub візьме
його справжню адресу в тунелі. Мережі Cloudflare вбудовані; змінити — `CF_RANGES`.

### Токени в журналах

Токен у заголовку `Authorization` proxy в журнал не пише. Токен у адресі (`?token=`, лише для
токенів з `--allow-query`) — пише, якщо не налаштовано інакше:

- **Caddy:** приберіть query з журналу фільтром або вимкніть журнал сайту:
  ```caddy
  alerts.example.com {
  	reverse_proxy 127.0.0.1:8790
  	log {
  		output file /var/log/caddy/alerts-access.log
  		format filter {
  			fields {
  				request>uri regexp \?.*$ ?…
  				request>headers>Authorization delete
  			}
  		}
  	}
  }
  ```
- **nginx:** у `log_format` пишіть `$uri` замість `$request_uri`.
- **VPN-вхід** токен у адресі не приймає взагалі (`VPN_ALLOW_QUERY=0`), бо журнали VPN-сайтів
  часто спільні й не фільтруються.

### Потоки (SSE)

- **Caddy** скидає `text/event-stream` одразу, тайм-аутів на довгі відповіді немає — нічого
  налаштовувати не треба.
- **nginx:** `proxy_buffering off; proxy_read_timeout 1h;` (alerthub також ставить
  `X-Accel-Buffering: no`).
- **Cloudflare** закриває з'єднання без даних через 100 с — alerthub шле `ping` кожні 15 с.
- Перезавантаження proxy може обірвати потоки — пристрої перепідключаються й отримують
  свіжий знімок, нічого не губиться.

### nginx

```nginx
server {
    listen 443 ssl;
    http2 on;
    server_name alerts.example.com;
    ssl_certificate     /etc/letsencrypt/live/alerts.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/alerts.example.com/privkey.pem;

    log_format alerthub '$remote_addr [$time_local] "$request_method $uri" $status';
    access_log /var/log/nginx/alerthub.log alerthub;

    location / {
        proxy_pass http://127.0.0.1:8790;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
```

### Адмінка

Окремий сайт, доступний **лише з VPN**: адмінці не потрібна публічна адреса, а VPN — перший
рубіж перед паролем і 2FA. Окремий сайт (а не шлях на сайті API) — це окремі cookie, окремий
журнал proxy й окреме правило доступу.

- Адреса сервісу — `http://127.0.0.1:8793` (звичайний HTTP; HTTPS робить proxy). Сайт має бути
  на HTTPS: cookie входу має прапорець `Secure`.
- Proxy має передавати оригінальний `Host` (так роблять Caddy і nginx з `proxy_set_header Host
  $host`): зміни в адмінці приймаються лише з того самого `Origin`.
- `ADMIN_IP_SOURCE=xff`: адреса адміна для журналу й блокувань — з `X-Forwarded-For` від proxy.

```caddy
alerts-admin.example.com {
	@outside not remote_ip 10.8.0.0/24     # ваша мережа VPN
	respond @outside 404
	reverse_proxy 127.0.0.1:8793
}
```

Через Cloudflare адмінку не пропускайте (DNS-запис — **DNS only** або лише у VPN-DNS).

### Cloudflare

| Що | Значення |
|---|---|
| DNS | **Proxied** |
| SSL/TLS | **Full (strict)** |
| Security → Bots | Bot Fight Mode **вимкнений** — інакше пристрої отримують перевірку «чи ви людина» |
| WAF | правило **Skip** для `starts_with(http.request.uri.path, "/api/")`: managed rules, Browser Integrity Check, Security Level |

На сервері 443 має бути відкритий лише для [мереж Cloudflare](https://www.cloudflare.com/ips/).

### Перевірка

```bash
sudo alerthub check
curl -s https://alerts.example.com/ | grep '<h1>'                 # <h1>Тривоги зараз</h1>
curl -s https://alerts.example.com/api/v1/me                      # {"ok":false,"error":"unauthorized"}
curl -s -H "Authorization: Bearer ac_…" https://alerts.example.com/api/v1/me   # ваша адреса в "ip"
```

Поле `ip` у `/api/v1/me` показує, яку адресу бачить alerthub: це має бути справжня адреса
пристрою (на VPN-вході — адреса в тунелі), а не адреса Cloudflare чи `127.0.0.1`.

