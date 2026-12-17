#!/usr/bin/env bash
# deploy/caddy şablonundan üç TLS modunun (ve alan adı/IP varyantlarının) Caddyfile'ını
# kyr-release.sh render-caddy ile üretir ve caddy validate ile doğrular. Yerel caddy yoksa
# caddy:2-alpine konteyneri kullanılır (yalnız geliştirme testi).
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
fail=0
validate() {
  if command -v caddy >/dev/null 2>&1; then
    HOME=$T caddy validate --adapter caddyfile --config "$1" >/dev/null 2>&1
  else
    docker run --rm -v "$1":/etc/caddy/Caddyfile:ro caddy:2-alpine \
      caddy validate --adapter caddyfile --config /etc/caddy/Caddyfile >/dev/null 2>&1
  fi
}
for mode in off internal acme; do
  for domain in kyr.test 10.1.1.181; do
    printf 'KYR_TLS_MODE=%s\nKYR_TLS_DOMAIN=%s\nKYR_TLS_EMAIL=a@kyr.test\nWEB_PORT=80\n' "$mode" "$domain" > "$T/kyr.env"
    if KYR_ENV_FILE="$T/kyr.env" bash "$ROOT/deploy/host/kyr-release.sh" render-caddy "$ROOT/deploy" > "$T/Caddyfile-$mode-$domain" \
      && validate "$T/Caddyfile-$mode-$domain"; then
      echo "ok   - caddy validate $mode $domain"
    else
      echo "FAIL - caddy validate $mode $domain"; fail=1
    fi
  done
done
exit "$fail"
