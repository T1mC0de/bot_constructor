#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
container=$(docker run --detach --rm \
  --publish 127.0.0.1::5432 \
  --tmpfs /var/lib/postgresql/data \
  --env POSTGRES_USER=bot_test \
  --env POSTGRES_PASSWORD=local-test-only \
  --env POSTGRES_DB=bot_constructor_test \
  postgres:17-alpine)

cleanup() {
  status=$?
  trap - EXIT
  if ! docker rm -f "$container" >/dev/null; then
    printf 'Failed to remove disposable PostgreSQL container %s\n' "$container" >&2
    status=1
  fi
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

tries=0
until docker exec "$container" pg_isready -h 127.0.0.1 -U bot_test -d bot_constructor_test >/dev/null; do
  tries=$((tries + 1))
  if [ "$tries" -ge 30 ]; then
    docker logs "$container" >&2
    exit 1
  fi
  sleep 1
done

cd "$script_dir/../../backend"
docker exec -i "$container" psql -X -U bot_test -d bot_constructor_test -v ON_ERROR_STOP=1 -1 \
  < core/migrations/000001_store.up.sql
docker exec -i "$container" psql -X -U bot_test -d bot_constructor_test -v ON_ERROR_STOP=1 -1 \
  < core/migrations/000002_order_status.up.sql
address=$(docker port "$container" 5432/tcp)
POSTGRES_STORE_TEST_DSN="postgres://bot_test:local-test-only@$address/bot_constructor_test?sslmode=disable" \
  go test -count=1 -race -v ./core/internal/storage/postgres

# Exercise the real import entry point against a separate, empty schema.
docker exec "$container" psql -X -U bot_test -d bot_constructor_test -v ON_ERROR_STOP=1 \
  -c 'CREATE SCHEMA import_smoke'
docker exec -i -e 'PGOPTIONS=-c search_path=import_smoke' "$container" \
  psql -X -U bot_test -d bot_constructor_test -v ON_ERROR_STOP=1 -1 \
  < core/migrations/000001_store.up.sql
docker exec -i -e 'PGOPTIONS=-c search_path=import_smoke' "$container" \
  psql -X -U bot_test -d bot_constructor_test -v ON_ERROR_STOP=1 -1 \
  < core/migrations/000002_order_status.up.sql
DATABASE_URL="postgres://bot_test:local-test-only@$address/bot_constructor_test?sslmode=disable&search_path=import_smoke" \
  SURVEY_FILE=core/examples/survey_v1.json ORDERS_FILE=core/examples/orders_v1.json \
  go run ./core/cmd/core import-json
test "$(docker exec "$container" psql -X -U bot_test -d bot_constructor_test -Atqc \
  "SELECT order_id FROM import_smoke.order_answers a JOIN import_smoke.orders o ON o.id=a.order_id WHERE o.status='new'")" = 41
