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

migrate() {
  docker run --rm --network "container:$container" \
    --mount "type=bind,source=$script_dir/migrations,target=/migrations,readonly" \
    migrate/migrate:v4.19.1 -path /migrations \
    -database 'postgres://bot_test:local-test-only@127.0.0.1:5432/bot_constructor_test?sslmode=disable' "$@"
}

psql_in_test_db() {
  docker exec -i "$container" psql -X -U bot_test -d bot_constructor_test -Atq -v ON_ERROR_STOP=1 "$@"
}

migrate up
migrate up
psql_in_test_db < "$script_dir/check-schema.sql"
(
  cd "$script_dir/../../backend"
  address=$(docker port "$container" 5432/tcp)
  POSTGRES_SPIKE_DSN="postgres://bot_test:local-test-only@$address/bot_constructor_test?sslmode=disable" \
    go run ./core/cmd/postgres-spike
)
migrate down 1
result=$(psql_in_test_db -c "SELECT to_regclass('public.spike_orders') IS NULL")
test "$result" = t
migrate up
test "$(psql_in_test_db -c 'SELECT count(*) FROM spike_orders')" = 0
printf 'Migration apply, repeat and rollback verified\n'
