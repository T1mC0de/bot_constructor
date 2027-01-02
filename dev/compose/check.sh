#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/../.." && pwd)
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/botconstructor-compose.XXXXXXXX")
project=$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')
export POSTGRES_PASSWORD=temporary-smoke-password WEB_PORT=0

compose() {
  docker compose --env-file /dev/null --project-name "$project" --file "$root/compose.yaml" "$@"
}
cleanup() {
  status=$?
  trap - EXIT
  if ! compose down --volumes; then
    printf 'Failed to remove isolated project %s\n' "$project" >&2
    status=1
  fi
  rm -f "$run_dir/saved.json" "$run_dir/order.json"
  rmdir "$run_dir" || status=1
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

compose up --build --wait --wait-timeout 90
address=$(compose port web 8080)
url="http://$address"
curl -fsS "$url/healthz" >/dev/null
curl -fsS "$url/" | grep -q '<div id="root"></div>'
curl -fsS -X PUT -H 'Content-Type: application/json' \
  --data-binary "@$root/backend/core/examples/survey_v1.json" "$url/api/v1/survey" >"$run_dir/saved.json"
curl -fsS -H 'Content-Type: application/json' -d '{"tg_user_id":1,"username":"smoke","answers":[]}' \
  "$url/api/v1/orders" >"$run_dir/order.json"
compose stop
compose up --wait --wait-timeout 90
address=$(compose port web 8080)
url="http://$address"
curl -fsS "$url/api/v1/survey" | cmp "$run_dir/saved.json" -
curl -fsS "$url/api/v1/orders" | grep -q '"username":"smoke"'
echo 'Verified frontend, API, database writes and persistence after restart'
