#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
source .env

tripgo_url="http://127.0.0.1:${HTTP_ADDR##*:}"
push_admin_url="${PUSH_ADMIN_URL:-$PUSH_HTTP_URL}"

set_push_latency() {
    curl -fsS --max-time 5 "${push_admin_url%/}/admin/behaviour" \
        -H 'Content-Type: application/json' \
        -d "$(printf '{"latency_ms":%s}' "$1")" >/dev/null
}

curl -fsS --max-time 5 "$tripgo_url/ready" >/dev/null
psql "$DATABASE_URL" -X -w -v ON_ERROR_STOP=1 -f scripts/seed-worker-tasks.sql

trip_id=$(psql "$DATABASE_URL" -XAtw -v ON_ERROR_STOP=1 <<'SQL'
SELECT id FROM trips
WHERE status = 'active'
  AND user_id = md5('tripgo-lab03-worker-user')::uuid
ORDER BY id
LIMIT 1;
SQL
)
if [[ -z "$trip_id" ]]; then
    printf '%s\n' 'В наборе Grafana нет активной тестовой поездки.' >&2
    exit 1
fi

trap 'set_push_latency 0' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
set_push_latency 600

printf '%s\n' 'Задержка Push — 600 мс. Ждём первый тик сканера.'
sleep 35

curl -fsS --max-time 5 "$tripgo_url/api/v1/trips/$trip_id/positions" \
    -H 'Content-Type: application/json' \
    -d "$(printf '{"coordinates":{"latitude":59.9343,"longitude":30.3351},"recorded_at":"%s"}' "$(date -u +%FT%TZ)")" \
    >/dev/null

printf '%s\n' 'Тестовая координата сохранена. Ждём следующий тик и экспорт метрик.'
sleep 35
