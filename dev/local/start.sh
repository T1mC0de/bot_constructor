#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root"
if [ ! -f .env.local ]; then
  umask 077
  cat > .env.local <<CONFIG
POSTGRES_PASSWORD=$(openssl rand -hex 24)
TOKEN_ENCRYPTION_KEY=$(openssl rand -base64 32)
TELEGRAM_MANAGER_SECRET=$(openssl rand -hex 24)
TELEGRAM_MANAGER_TOKEN=
TELEGRAM_MANAGER_USERNAME=
LOCAL_WEB_PORT=8080
LOCAL_API_PORT=8081
LOCAL_MAIL_PORT=8025
LOCAL_SWAGGER_PORT=8082
CONFIG
fi
compose() {
  docker compose --env-file .env.local -f compose.local.yaml "$@"
}
compose up --build --wait
printf 'Кабинет   http://%s\n' "$(compose port web 8080)"
printf 'Почта     http://%s\n' "$(compose port mailpit 8025)"
printf 'API       http://%s\n' "$(compose port core 8080)"
printf 'Swagger   http://%s\n' "$(compose port swagger 8080)"
printf '%s\n' 'Telegram: fill TELEGRAM_MANAGER_TOKEN and TELEGRAM_MANAGER_USERNAME in .env.local, then run this script again.'
