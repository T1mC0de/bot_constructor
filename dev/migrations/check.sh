#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
db=$(docker run --rm -d --tmpfs /var/lib/postgresql/data -e POSTGRES_USER=bot_test \
  -e POSTGRES_PASSWORD=local-test-only postgres:17-alpine)
cleanup() {
  result=$?
  trap - EXIT
  docker rm -f "$db" >/dev/null || result=1
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
tries=0
until docker exec "$db" pg_isready -h 127.0.0.1 -U bot_test >/dev/null; do
  tries=$((tries+1))
  [ "$tries" -lt 40 ] || exit 1
  sleep 1
done
sql() {
  docker exec -i "$db" psql -X -U bot_test -d "$case_db" -Atq -v ON_ERROR_STOP=1 "$@"
}
migrate() {
  # Stream the SQL snapshot: the Docker daemon may not share the checkout path.
  COPYFILE_DISABLE=1 tar -C "$source_dir" -cf - . |
    docker run --rm -i --network "container:$db" --entrypoint /bin/sh \
      migrate/migrate:v4.19.1 -ec '
        mkdir /tmp/migrations
        tar -xf - -C /tmp/migrations
        exec migrate -path /tmp/migrations "$@"
      ' sh -database "postgres://bot_test:local-test-only@127.0.0.1:5432/$case_db?sslmode=disable" "$@"
}
expect() {
  actual=$(sql -c "$1")
  if [ "$actual" != "$2" ]; then
    echo "$case_db: $1 returned '$actual', expected '$2'" >&2
    exit 1
  fi
}
for case_db in fresh upgrade broken; do
  docker exec "$db" createdb -U bot_test "$case_db"
  source_dir="$root/backend/core/migrations"
  case "$case_db" in
    fresh)
      migrate up
      migrate up
      expect "SELECT count(*) FROM cabinet_notification_outbox" 0
      expect "SELECT dirty FROM schema_migrations" f
      migrate down -all
      expect "SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename <> 'schema_migrations'" 0
      migrate up
      expect "SELECT count(*) FROM cabinet_bots" 0
      ;;
    upgrade)
      migrate goto 1
      sql <<'SQL'
INSERT INTO orders (telegram_user_id,username,has_answers) VALUES (7,'"tester"',true);
INSERT INTO order_answers VALUES (1,0,'{"answer":"Пионы"}');
SQL
      migrate goto 3
      expect "SELECT status FROM orders" new
      sql <<'SQL'
INSERT INTO cabinet_users (id,email) VALUES ('seller','local@example.test');
INSERT INTO cabinet_bots (id,owner_id,name,survey,webhook_secret) VALUES ('b','seller','Цветы','{}','test');
SQL
      migrate goto 4
      expect "SELECT notify_new_orders FROM cabinet_bots" f
      migrate down 1
      expect "SELECT to_regclass('cabinet_notification_outbox') IS NULL" t
      expect "SELECT name FROM cabinet_bots" Цветы
      migrate up
      expect "SELECT document->>'answer' FROM order_answers WHERE order_id=1" Пионы
      expect "SELECT name FROM cabinet_bots" Цветы
      ;;
    broken)
      source_dir="$root/dev/migrations/invalid"
      if output=$(migrate up 2>&1); then echo 'invalid migration succeeded' >&2; exit 1; fi
      printf '%s\n' "$output"
      case "$output" in *'division by zero'*) ;; *) exit 1 ;; esac
      expect "SELECT version,dirty FROM schema_migrations" '1|t'
      expect "SELECT to_regclass('partial_write') IS NULL" t
      if output=$(migrate up 2>&1); then echo 'dirty database accepted' >&2; exit 1; fi
      printf '%s\n' "$output"
      case "$output" in *'Dirty database version 1'*) ;; *) exit 1 ;; esac
      ;;
  esac
  echo "PASS: $case_db"
done
