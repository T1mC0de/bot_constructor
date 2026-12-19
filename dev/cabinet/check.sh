#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
container=$(docker run --detach --rm --publish 127.0.0.1::5432  --tmpfs /var/lib/postgresql/data --env POSTGRES_USER=bot_test  --env POSTGRES_PASSWORD=local-test-only --env POSTGRES_DB=cabinet_test postgres:17-alpine)
trap 'docker rm -f "$container" >/dev/null' EXIT
tries=0
until docker exec "$container" pg_isready -U bot_test -d cabinet_test >/dev/null; do
 tries=$((tries+1))
 if [ "$tries" -ge 30 ]; then exit 1; fi
 sleep 1
done
for migration in "$root"/backend/core/migrations/*.up.sql; do
 docker exec -i "$container" psql -X -U bot_test -d cabinet_test -v ON_ERROR_STOP=1 -1 < "$migration"
done
address=$(docker port "$container" 5432/tcp)
cd "$root/backend"
export POSTGRES_STORE_TEST_DSN="postgres://bot_test:local-test-only@$address/cabinet_test?sslmode=disable"
if [ -n "${CABINET_REPORT:-}" ]; then
  go test -count=1 -race -json ./core/internal/cabinet > "$CABINET_REPORT" || {
    cat "$CABINET_REPORT"
    exit 1
  }
  python3 "$root/dev/ci/check_report.py" cabinet "$CABINET_REPORT"
else
  go test -count=1 -race -v ./core/internal/cabinet
fi
# Verify reversible schema changes without touching the old v1 tables.
docker exec -i "$container" psql -X -U bot_test -d cabinet_test -v ON_ERROR_STOP=1 -1 < core/migrations/000004_order_notifications.down.sql
docker exec -i "$container" psql -X -U bot_test -d cabinet_test -v ON_ERROR_STOP=1 -1  < core/migrations/000003_cabinet.down.sql
docker exec -i "$container" psql -X -U bot_test -d cabinet_test -v ON_ERROR_STOP=1 -1  < core/migrations/000003_cabinet.up.sql

docker exec -i "$container" psql -X -U bot_test -d cabinet_test -v ON_ERROR_STOP=1 -1 < core/migrations/000004_order_notifications.up.sql
