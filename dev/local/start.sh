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
docker compose --env-file .env.local -f compose.local.yaml up --build --wait
printf '%s\n' 'API defaults to http://localhost:8081; local mailbox defaults to http://localhost:8025.' 'Swagger UI defaults to http://localhost:8082.' 'Frontend defaults to http://localhost:8080.'  'Telegram: fill TELEGRAM_MANAGER_TOKEN and TELEGRAM_MANAGER_USERNAME in .env.local, then run this script again.'
