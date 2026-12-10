#!/usr/bin/env bash
# Caddyfile'in uc TLS modunu (ve alan adi/IP varyantlarini) caddy validate ile dogrular.
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fail=0
for mode in off internal acme; do
  for domain in kyr.test 10.1.1.181; do
    if docker run --rm -e KYR_TLS_MODE="$mode" -e KYR_TLS_DOMAIN="$domain" -e KYR_TLS_EMAIL=a@kyr.test \
      -v "$ROOT/web/Caddyfile":/etc/caddy/Caddyfile:ro -v "$ROOT/web/caddy/modes":/etc/caddy/modes:ro \
      caddy:2-alpine caddy validate --config /etc/caddy/Caddyfile >/dev/null 2>&1; then
      echo "ok   - caddy validate $mode $domain"
    else
      echo "FAIL - caddy validate $mode $domain"; fail=1
    fi
  done
done
exit "$fail"
