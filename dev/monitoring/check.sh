#!/bin/sh
set -eu
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
docker run --rm --network none --read-only --tmpfs /tmp:rw,noexec,nosuid,size=64m --entrypoint /bin/promtool \
  -v "$dir:/rules:ro" -w /rules prom/prometheus:v3.5.0 test rules tests.yml
