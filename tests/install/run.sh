#!/usr/bin/env bash
# install.sh test harness: ubuntu:24.04 konteyneri icinde --dry-run ve girdi dogrulama senaryolari.
# Kullanim: bash tests/install/run.sh   (shellcheck icin: --shellcheck)
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

if [ "${1:-}" = "--inner" ]; then
  # Konteyner icinde calisir; /repo salt okunur bagli.
  fail=0
  ok()  { echo "ok   - $1"; }
  bad() { echo "FAIL - $1"; fail=1; }
  check() { # check <ad> <komut...>
    local name=$1; shift
    if "$@"; then ok "$name"; else bad "$name"; fi
  }

  out=$(bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1); rc=$?
  check "dry-run cikis kodu 0" test "$rc" -eq 0
  for n in 1 2 3 4 5 6 7 8 9 10 11; do
    check "dry-run adim $n/11 listeli" grep -q "\[$n/11\]" <<<"$out"
  done
  check "dry-run hicbir sey kurmadi" bash -c '! command -v docker >/dev/null'

  out=$(bash /repo/install.sh --dry-run https://x 2>&1); rc=$?
  check "kotu URL cikis 1" test "$rc" -eq 1
  check "kotu URL mesaji" grep -q "geçersiz repo adresi" <<<"$out"

  out=$(bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "URL yok cikis 1" test "$rc" -eq 1

  printf 'ID=debian\nVERSION_ID="12"\n' > /tmp/os-release
  out=$(KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1); rc=$?
  check "Ubuntu olmayan OS cikis 1" test "$rc" -eq 1
  check "Ubuntu olmayan OS mesaji" grep -q "Ubuntu" <<<"$out"

  printf 'ID=ubuntu\nVERSION_ID="20.04"\n' > /tmp/os-release
  KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run git@github.com:o/r.git >/dev/null 2>&1; rc=$?
  check "Ubuntu 20.04 reddedilir" test "$rc" -eq 1

  # configure_env: .env yoksa olusturur, varsa dokunmaz.
  d=$(mktemp -d)
  cp /repo/.env.example "$d/.env.example"
  ( # shellcheck disable=SC1091
    source /repo/install.sh; configure_env "$d" ) >/dev/null 2>&1
  pw=$(sed -n 's/^CLICKHOUSE_PASSWORD=//p' "$d/.env")
  check ".env olusturuldu, 32 hex parola" bash -c "[[ '$pw' =~ ^[0-9a-f]{32}\$ ]]"
  echo 'SENTINEL=1' >> "$d/.env"
  before=$(cat "$d/.env")
  ( # shellcheck disable=SC1091
    source /repo/install.sh; configure_env "$d" ) >/dev/null 2>&1
  check ".env uzerine yazilmadi" test "$before" = "$(cat "$d/.env")"

  exit "$fail"
fi

if [ "${1:-}" = "--shellcheck" ]; then
  exec docker run --rm -v "$ROOT":/m -w /m koalaman/shellcheck:stable install.sh tests/install/run.sh
fi

docker run --rm -v "$ROOT":/repo:ro ubuntu:24.04 bash /repo/tests/install/run.sh --inner
