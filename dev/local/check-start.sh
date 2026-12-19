#!/bin/sh
# Exercise the documented entrypoint twice in a clean, disposable checkout.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/cabinet-start.XXXXXXXX")
export COMPOSE_PROJECT_NAME="start-$(openssl rand -hex 8)"
export LOCAL_WEB_PORT=0 LOCAL_API_PORT=0 LOCAL_SWAGGER_PORT=0 LOCAL_MAIL_PORT=0
export TELEGRAM_MANAGER_TOKEN='' TELEGRAM_MANAGER_USERNAME='' CABINET_URL=''
unset TOKEN_ENCRYPTION_KEY TELEGRAM_MANAGER_SECRET POSTGRES_PASSWORD COMPOSE_PROFILES
compose() {
  docker compose --env-file .env.local -f compose.local.yaml "$@"
}
cleanup() {
  status=$?
  trap - EXIT
  if [ -f .env.local ]; then compose down --volumes --rmi local || status=1; fi
  cd "$root"
  python3 -c 'import shutil,sys; shutil.rmtree(sys.argv[1])' "$tmp"
  exit "$status"
}
git -C "$root" archive HEAD > "$tmp/project.tar"
cd "$tmp"
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
tar -xf project.tar
./dev/local/start.sh
umask 077
cp .env.local first-run
./dev/local/start.sh
cmp first-run .env.local
for endpoint in 'web 8080 /healthz' 'core 8080 /healthz' 'mailpit 8025 /api/v1/messages' 'swagger 8080 /openapi.json'; do
  set -- $endpoint
  curl -fsS --noproxy '*' "http://$(compose port "$1" "$2")$3" >/dev/null
done
