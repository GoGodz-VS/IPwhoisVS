# IPwhoisVS — лёгкий self-hosted сервис «мой IP»

> 🌐 English readme: [README.md](README.md)

Определение IP-адреса, геолокации, провайдера (ASN) и обратного DNS на стороне
сервера. Один статический бинарник на Go без зависимостей: фронтенд встроен в
бинарник, базы GeoIP — локальные `.mmdb`. Никаких фреймворков, PHP, Node и
контейнеров — подходит даже для слабого VPS.

![Интерфейс ipwhois](docs/screenshot.png)

## Спонсор

Развитие сервиса поддерживается проектом [DarkyVS](https://darkyvs.me).


## Возможности

- **IP клиента** — корректное извлечение реального адреса из `X-Forwarded-For`
  за реверс-прокси (крайний правый недоверенный адрес — клиентская подделка
  игнорируется), поддержка IPv4 и IPv6, классификация (публичный/приватный/CGNAT),
  определение собственной цепочки прокси/VPN посетителя (`ip_behind_proxy` в API)
- **Геолокация** по локальной базе DB-IP Lite `.mmdb` (страна, регион, город,
  координаты, точность) — без внешних API в рантайме
- **ASN** — номер автономной системы и название организации (провайдера)
- **Диапазоны AS** — сети, анонсируемые провайдером в BGP (RIPEstat, кэш 24 ч,
  в UI сворачиваются, если их больше 5)
- **Обратный DNS (PTR)** — с таймаутом 2 с и кэшем
- **Информация о браузере** — разбор User-Agent, язык, все заголовки запроса
- **Клиентские проверки** — сравнение часового пояса браузера со страной гео
  (детектор VPN), обнаружение WebRTC-утечки реального IP
- **Приватность** — noindex на каждый ответ + robots.txt, журналы без IP
  посетителей (включается флагом), страница не ходит во внешние ресурсы

## Требования

- Linux amd64 или arm64 (Debian/Ubuntu и любой systemd-дистрибутив)
- ~20 МБ RAM в работе (лимит cgroup в юните: 64 МБ), ~150 МБ диска под базы
- Реверс-прокси с TLS (Caddy, nginx, …) — TLS-терминацию сервис не делает

## Быстрая установка (один скрипт)

```bash
curl -fsSL -o install.sh https://raw.githubusercontent.com/GoGodz-VS/IPwhoisVS/main/install.sh
REPO=GoGodz-VS/IPwhoisVS bash install.sh
```

Скрипт от root: скачает релиз (проверив sha256), поставит `/opt/ipwhois`,
установит systemd-юнит и таймер ежемесячного обновления баз, скачает базы
DB-IP Lite и запустит сервис на `127.0.0.1:8077`. **Реверс-прокси он не трогает** —
добавьте блок сами по образцу `deploy/Caddyfile.example`.

## Ручная установка

```bash
# 1. Бинарник
curl -fsSL -o ipwhois.tar.gz \
  https://github.com/GoGodz-VS/IPwhoisVS/releases/latest/download/ipwhois-linux-amd64.tar.gz
mkdir ipwhois-pkg && tar -xzf ipwhois.tar.gz -C ipwhois-pkg
install -m 755 ipwhois-pkg/ipwhois /opt/ipwhois/ipwhois   # и deploy/*.service|timer в /etc/systemd/system

# 2. Базы GeoIP (обновляются раз в месяц)
mkdir -p /opt/ipwhois/data
for kind in city asn; do
  curl -fsSL "https://download.db-ip.com/free/dbip-${kind}-lite-$(date +%Y-%m).mmdb.gz" | \
    gunzip > /opt/ipwhois/data/dbip-${kind}-lite.mmdb
done

# 3. Сервис
systemctl daemon-reload && systemctl enable --now ipwhois
```

Сборка из исходников: `./build.sh` (Linux, нужен Go 1.27+) или `build.ps1` (Windows).

## Реверс-прокси

Caddy — достаточно:

```caddy
ip.example.org {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8077 {
		trusted_proxies 0.0.0.0/0 ::/0
		header_up X-Real-IP {remote_host}
	}
}
```

`trusted_proxies` заставляет Caddy **дописывать** адрес клиента в
`X-Forwarded-For`, а не затирать всю цепочку. Без него сервис не видит,
пришёл ли посетитель через свой прокси/VPN (индикатор `ip_behind_proxy`
будет всегда показывать прямое подключение). Подделки клиентских записей
сервис игнорирует сам — берёт крайний правый недоверенный адрес. У nginx
такое поведение из коробки (`proxy_add_x_forwarded_for` дописывает).

## Конфигурация (флаги = переменные окружения)

| Флаг | Env | По умолчанию | Описание |
|---|---|---|---|
| `-addr` | `IPWHOIS_ADDR` | `127.0.0.1:8077` | адрес прослушивания (держите на loopback) |
| `-data` | `IPWHOIS_DATA` | `data` | каталог с `.mmdb` базами |
| `-trusted-proxies` | `IPWHOIS_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | CIDR прокси, которым верить `X-Forwarded-For` |
| `-log-ip` | `IPWHOIS_LOG_IP=1` | выкл | писать IP клиента в журнал |
| `-rdns` | `IPWHOIS_RDNS=0` | вкл | обратный DNS (PTR) |
| `-asn-ranges` | `IPWHOIS_ASN_RANGES=0` | вкл | диапазоны AS через RIPEstat |
| — | `IPWHOIS_EXTERNAL_URL` | выкл | шаблон URL стороннего API для обогащения, `{ip}` заменяется на адрес |

Имена файлов баз: `dbip-city-lite.mmdb` и `dbip-asn-lite.mmdb`. Сервис
подхватывает новые файлы по mtime (проверка раз в 15 минут) — обновлять
можно без рестарта. Ежемесячное обновление: `deploy/update-geoip.sh` +
таймер `ipwhois-update.timer` (3-е число месяца).

## API

| Маршрут | Ответ |
|---|---|
| `GET /` | HTML-страница |
| `GET /ip` | только IP, text/plain |
| `GET /api/v1/info` | JSON: IP, PTR, гео, ASN, диапазоны AS, UA, заголовки |
| `GET /healthz` | живость и состояние баз |
| `GET /robots.txt` | запрет индексации |

```bash
curl -s http://127.0.0.1:8077/ip
curl -s http://127.0.0.1:8077/api/v1/info
```

## Для ИИ-агентов: чеклист развёртывания

1. Требования: Linux amd64/arm64, systemd, root. Порты наружу — только у
   реверс-прокси; сам сервис слушает loopback.
2. Выполните `install.sh` (см. «Быстрая установка») — он идемпотентен.
3. Проверка: `curl 127.0.0.1:8077/healthz` → `"status":"ok"`.
4. Добавьте домен в DNS (A-запись на сервер) и блок реверс-прокси
   (`deploy/Caddyfile.example`); НЕ публикуйте ссылки на этот сайт, если он
   предназначен для узкого круга — noindex защищает от поисковиков, но не от
   прямых визитов.
5. Обновление версии: повторный запуск `install.sh` поверх (бинарник меняется
   атомарно, `systemctl restart ipwhois` после замены).

## Приватность и безопасность

- noindex/nofollow/nofarchive заголовками на каждом ответе + robots.txt
- Журналы не содержат IP посетителей (флаг `-log-ip` включает)
- systemd-hardening: `DynamicUser`, `ProtectSystem=strict`, `MemoryMax=64M`,
  запрет привилегий и сети кроме прослушивания
- Внешние запросы (только с кэшем и таймаутами): DNS-резолвер для PTR и
  `stat.ripe.net` для диапазонов AS; оба отключаются флагами

## Лицензии

- Код — [MIT](LICENSE)
- Базы DB-IP Lite — [CC BY 4.0](https://db-ip.com/db/license.php)
  (атрибуция сохранена в футере страницы)
- Данные диапазонов AS — RIPE NCC (RIPEstat, open data)
