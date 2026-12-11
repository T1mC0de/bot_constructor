#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/botconstructor-pg-isolation.XXXXXXXX")
prefix=$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')
first="$prefix-a"
second="$prefix-b"

compose() {
  project=$1
  shift
  docker compose --project-name "$project" --file "$script_dir/compose.yaml" "$@"
}

cleanup() {
  status=$?
  trap - EXIT
  for project in "$first" "$second"; do
    compose "$project" down --volumes || status=1
  done
  rmdir "$run_dir" || status=1
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

compose "$first" up --detach --wait --wait-timeout 60 &
first_pid=$!
compose "$second" up --detach --wait --wait-timeout 60 &
second_pid=$!
status=0
wait "$first_pid" || status=1
wait "$second_pid" || status=1
test "$status" = 0

run_sql() {
  project=$1
  shift
  compose "$project" exec -T db psql -X -U bot_test -d bot_constructor_test -Atq -v ON_ERROR_STOP=1 "$@"
}

for project in "$first" "$second"; do
  container=$(compose "$project" ps -q db)
  test "$(docker inspect --format '{{len .HostConfig.PortBindings}}' "$container")" = 0
done

run_sql "$first" <<'SQL'
CREATE TABLE isolation_probe (value text NOT NULL);
INSERT INTO isolation_probe VALUES ('first project');
SQL

test "$(run_sql "$first" -c 'SELECT value FROM isolation_probe')" = 'first project'
test "$(run_sql "$second" -c "SELECT to_regclass('public.isolation_probe') IS NULL")" = t
echo 'The two Compose projects have isolated databases and no published ports'
