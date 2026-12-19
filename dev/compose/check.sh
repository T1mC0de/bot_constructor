#!/bin/sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$script_dir/../.." && pwd)
run_dir=$(mktemp -d "${TMPDIR:-/tmp}/botconstructor-compose.XXXXXXXX")
project=$(basename "$run_dir" | tr '[:upper:].' '[:lower:]-')
export POSTGRES_PASSWORD=temporary-smoke-password WEB_PORT=0
export LOCAL_MAIL_PORT=0 LOCAL_WEB_PORT=0 LOCAL_API_PORT=0 LOCAL_SWAGGER_PORT=0
export TELEGRAM_MANAGER_TOKEN='' TELEGRAM_MANAGER_USERNAME='' TELEGRAM_BOT_TOKEN='' CABINET_URL=''
TOKEN_ENCRYPTION_KEY=$(openssl rand -base64 32)
TELEGRAM_MANAGER_SECRET=$(openssl rand -hex 24)
export TOKEN_ENCRYPTION_KEY TELEGRAM_MANAGER_SECRET

compose() {
  docker compose --env-file /dev/null --project-name "$project" --file "$root/compose.local.yaml" "$@"
}
cleanup() {
  status=$?
  trap - EXIT
  if ! compose down --volumes; then
    printf 'Failed to remove isolated project %s\n' "$project" >&2
    status=1
  fi
  rm -f "$run_dir/state.json"
  rmdir "$run_dir" || status=1
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

umask 077
docker compose --env-file /dev/null --project-name "$project" -f "$root/compose.yaml" config -q
compose config -q
compose up --build --wait --wait-timeout 180
python3 "$script_dir/smoke.py" create "$run_dir/state.json" "$(compose port web 8080)" \
  "$(compose port mailpit 8025)" "$(compose port swagger 8080)"

# Only the disposable project has this fixture. No Telegram bot is connected.
compose exec -T db psql -v ON_ERROR_STOP=1 -U bot -d bot_constructor <<'SQL'
INSERT INTO cabinet_orders (id, bot_id, tg_user_id, username, answers)
SELECT 'smoke', id, 1, 'buyer', '[{"question_id":"q","question_text":"Что заказать?","answer":"Букет"}]'
FROM cabinet_bots;
SQL
compose stop
compose up --wait --wait-timeout 180
python3 "$script_dir/smoke.py" verify "$run_dir/state.json" "$(compose port web 8080)"
echo 'Verified web, Swagger, email registration, survey and order after restart'
