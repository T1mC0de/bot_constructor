#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/botconstructor-pg.XXXXXXXX")
project=$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')

compose() {
  docker compose --project-name "$project" --file "$script_dir/compose.yaml" "$@"
}

cleanup() {
  status=$?
  trap - EXIT
  if ! compose down --volumes; then
    printf 'Failed to remove Docker Compose project %s\n' "$project" >&2
    status=1
  fi
  rmdir "$run_dir"
  exit "$status"
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

compose up --detach --wait --wait-timeout 60
compose exec -T db sh -eu -c '
  export PGPASSWORD="$POSTGRES_PASSWORD"
  exec psql -h 127.0.0.1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1
' <<'SQL'
BEGIN;
CREATE TABLE smoke (id integer PRIMARY KEY);
INSERT INTO smoke VALUES (1);
DO $$
BEGIN
  IF (SELECT count(*) FROM smoke WHERE id = 1) <> 1 THEN
    RAISE EXCEPTION 'expected the inserted smoke row';
  END IF;
END
$$;
COMMIT;
SQL
