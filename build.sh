#!/usr/bin/env bash
# Сборка ipwhois из исходников (если не хотите брать готовый релиз).
#   ./build.sh          — релиз под linux/amd64 в build/ipwhois
#   ./build.sh local    — бинарник под текущую ОС (для локального запуска)
# Требуется Go 1.27+ (проверка: go version). CGO не нужен — сборка чисто статическая.
set -euo pipefail

OUT=build
mkdir -p "$OUT"

if [ "${1:-}" = "local" ]; then
	go build -trimpath -ldflags "-s -w" -o "$OUT/ipwhois-local" .
	echo "Собрано: $OUT/ipwhois-local"
else
	export CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH:-amd64}"
	go build -trimpath -ldflags "-s -w" -o "$OUT/ipwhois" .
	echo "Собрано: $OUT/ipwhois (linux/${GOARCH:-amd64})"
fi
