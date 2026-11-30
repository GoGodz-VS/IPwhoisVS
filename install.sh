#!/usr/bin/env bash
# install.sh — установка ipwhois из GitHub Releases на Debian/Ubuntu
# (работает и на других systemd-дистрибутивах).
#
# Что делает:
#   1. Скачивает свежий релиз (static binary, amd64/arm64) и проверяет sha256
#   2. Ставит в /opt/ipwhois, устанавливает systemd-юниты (сервис + таймер
#      ежемесячного обновления баз GeoIP)
#   3. Скачивает базы DB-IP Lite (city + asn) с download.db-ip.com
#   4. Запускает сервис на 127.0.0.1:8077
#
# Чего НЕ делает: не трогает ваш реверс-прокси (Caddy/nginx) — блок
# проксирования добавьте сами, см. deploy/Caddyfile.example.
#
# Запуск от root:
#   REPO=GoGodz-VS/IPwhoisVS bash install.sh
# или последовательно:
#   curl -fsSL -o install.sh https://raw.githubusercontent.com/GoGodz-VS/IPwhoisVS/main/install.sh
#   REPO=GoGodz-VS/IPwhoisVS bash install.sh
set -euo pipefail

REPO="${REPO:-GoGodz-VS/IPwhoisVS}"
DEST="${DEST:-/opt/ipwhois}"

[ "$(id -u)" -eq 0 ] || { echo "Запустите от root"; exit 1; }
command -v systemctl >/dev/null || { echo "Нужен systemd"; exit 1; }

# --- Архитектура ---
case "$(uname -m)" in
	x86_64)  GOARCH=amd64 ;;
	aarch64) GOARCH=arm64 ;;
	*) echo "Неизвестная архитектура: $(uname -m)"; exit 1 ;;
esac

# --- Свежий релиз ---
TAG=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
	| grep -o '"tag_name": *"[^"]*"' | cut -d'"' -f4)
[ -n "${TAG:-}" ] || { echo "Не удалось определить последний релиз"; exit 1; }
echo "Релиз: ${TAG} (${GOARCH})"

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL --retry 3 -o "$TMP/pkg.tar.gz" \
	"https://github.com/${REPO}/releases/download/${TAG}/ipwhois-linux-${GOARCH}.tar.gz"
curl -fsSL --retry 3 -o "$TMP/checksums.txt" \
	"https://github.com/${REPO}/releases/download/${TAG}/checksums.txt"

# --- Проверка sha256 ---
WANT=$(grep "ipwhois-linux-${GOARCH}.tar.gz" "$TMP/checksums.txt" | awk '{print $1}')
HAVE=$(sha256sum "$TMP/pkg.tar.gz" | awk '{print $1}')
[ "$WANT" = "$HAVE" ] || { echo "sha256 не совпал — отменяю"; exit 1; }

# --- Установка файлов ---
install -m 755 /dev/null "$DEST/ipwhois.new"   # атомарная замена
tar -xzf "$TMP/pkg.tar.gz" -C "$TMP"
install -m 755 "$TMP/ipwhois" "$DEST/ipwhois.new"
mv -f "$DEST/ipwhois.new" "$DEST/ipwhois"
install -d -m 755 "$DEST/data"
install -m 644 "$TMP/deploy/ipwhois.service" /etc/systemd/system/
install -m 644 "$TMP/deploy/ipwhois-update.service" /etc/systemd/system/
install -m 644 "$TMP/deploy/ipwhois-update.timer" /etc/systemd/system/
install -m 755 "$TMP/deploy/update-geoip.sh" "$DEST/update-geoip.sh"

# --- Базы GeoIP (если ещё нет) ---
if [ ! -s "$DEST/data/dbip-city-lite.mmdb" ]; then
	echo "Скачиваю базы DB-IP Lite..."
	Y=$(date +%Y); M=$(date +%m)
	for kind in city asn; do
		curl -fsSL --retry 3 -o "$TMP/$kind.mmdb.gz" \
			"https://download.db-ip.com/free/dbip-${kind}-lite-${Y}-${M}.mmdb.gz" \
			|| { echo "База $kind за ${Y}-${M} недоступна"; continue; }
		gunzip -c "$TMP/$kind.mmdb.gz" > "$DEST/data/dbip-${kind}-lite.mmdb"
	done
	# Если текущего месяца нет (начало месяца до публикации DB-IP) — берём прошлый.
	if [ ! -s "$DEST/data/dbip-city-lite.mmdb" ]; then
		PM=$(date -d "1 month ago" +%Y-%m 2>/dev/null || date -v-1m +%Y-%m 2>/dev/null)
		for kind in city asn; do
			curl -fsSL --retry 3 -o "$TMP/$kind.mmdb.gz" \
				"https://download.db-ip.com/free/dbip-${kind}-lite-${PM}.mmdb.gz"
			gunzip -c "$TMP/$kind.mmdb.gz" > "$DEST/data/dbip-${kind}-lite.mmdb"
		done
	fi
	chmod 644 "$DEST"/data/*.mmdb
fi

# --- Запуск ---
systemctl daemon-reload
systemctl enable --now ipwhois.service
systemctl enable --now ipwhois-update.timer
sleep 1
systemctl --no-pager --plain status ipwhois.service | head -5

echo
echo "Готово. Сервис слушает http://127.0.0.1:8077"
echo "Проверка:  curl 127.0.0.1:8077/ip"
echo "Дальше: пропишите реверс-прокси на 127.0.0.1:8077 —"
echo "  пример для Caddy/nginx: deploy/Caddyfile.example в репозитории"
echo "  (файлы поставлены в ${DEST}, юниты в /etc/systemd/system/)."
