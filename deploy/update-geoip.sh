#!/usr/bin/env bash
# Ежемесячное обновление бесплатных баз DB-IP Lite для ipwhois.
# Запускается таймером ipwhois-update.timer (3-е число месяца, ~06:00).
# Логика: скачать свежие .gz, проверить целостность gzip и размер,
# разжать во временный файл и атомарно подменить. Рестарт ipwhois не нужен:
# процесс сам замечает смену mtime (проверка раз в 15 минут).
#
# DB-IP Lite обновляется раз в месяц; если файла за текущий месяц ещё нет
# (рано утром 3-го числа по их расписанию), скрипт молча завершится —
# таймер Persistent догонит при следующем запуске системы.
#
# Лицензия DB-IP Lite: CC BY 4.0 — атрибуция есть в футере сайта.
set -euo pipefail

DATA_DIR=/opt/ipwhois/data
Y=$(date +%Y)
M=$(date +%m)

for kind in city asn; do
	url="https://download.db-ip.com/free/dbip-${kind}-lite-${Y}-${M}.mmdb.gz"
	tmp_gz=$(mktemp)
	tmp_db=$(mktemp)
	trap 'rm -f "$tmp_gz" "$tmp_db"' EXIT

	if ! curl -fsSL --retry 3 --retry-delay 5 --connect-timeout 30 -o "$tmp_gz" "$url"; then
		echo "[$kind] базы за ${Y}-${M} ещё нет или сеть недоступна — пропускаю"
		continue
	fi

	# Проверки: валидный gzip и разумный размер (city ~55 МБ, asn ~5 МБ; отсечка 1 МБ)
	gzip -t "$tmp_gz"
	if [ "$(stat -c%s "$tmp_gz")" -lt 1000000 ]; then
		echo "[$kind] файл подозрительно мал — пропускаю"
		continue
	fi

	gunzip -c "$tmp_gz" > "$tmp_db"
	install -m 0644 "$tmp_db" "${DATA_DIR}/dbip-${kind}-lite.mmdb"
	echo "[$kind] обновлено: $(stat -c%s "${DATA_DIR}/dbip-${kind}-lite.mmdb") байт"

	rm -f "$tmp_gz" "$tmp_db"
	trap - EXIT
done

echo "Готово. ipwhois подхватит базы сам в течение 15 минут."
