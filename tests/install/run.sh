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
  out_dry=$out
  check "dry-run cikis kodu 0" test "$rc" -eq 0
  for n in 1 2 3 4 5 6 7 8 9 10 11; do
    check "dry-run adim $n/11 listeli" grep -q "\[$n/11\]" <<<"$out"
  done
  check "dry-run hicbir sey kurmadi" bash -c '! command -v docker >/dev/null'
  check "dry-run ajan birimleri listeli" grep -q "kyr-agent{.service,.path}" <<<"$out"
  check "dry-run agent.env yazilir" grep -q "/etc/kyr-analyzer/agent.env yazılır" <<<"$out"
  check "dry-run ajan zamanlayicilari etkinlestirilir" grep -q "systemctl enable --now kyr-agent.path kyr-agent-check.timer" <<<"$out"
  check "dry-run data/agent/requests API UID'ine verilir" grep -q "chown 1000:1000 /opt/kyr-analyzer/data/agent/requests" <<<"$out"
  check "dry-run data/geoip API UID'ine verilir" grep -q "chown 1000:1000 /opt/kyr-analyzer/data/geoip" <<<"$out"
  check "dry-run data/geoip olusturulur" grep -q "mkdir -p /opt/kyr-analyzer/data/geoip" <<<"$out"
  check "dry-run data/alerts API UID'ine verilir" grep -q "chown 1000:1000 /opt/kyr-analyzer/data/alerts" <<<"$out"
  check "dry-run data/alerts olusturulur" grep -q "mkdir -p /opt/kyr-analyzer/data/alerts" <<<"$out"
  check "dry-run data/alerts 0700" grep -q "chmod 0700 /opt/kyr-analyzer/data/alerts" <<<"$out"
  check "dry-run data/agent dizinleri 0755" grep -q "chmod 0755 /opt/kyr-analyzer/data/agent /opt/kyr-analyzer/data/agent/requests" <<<"$out"
  check "path birimi istek dizinini izler" bash -c 'grep -q "^PathChanged=<KYR_DIR>/data/agent/requests" /repo/deploy/host/kyr-agent.path && grep -q "^DirectoryNotEmpty=<KYR_DIR>/data/agent/requests" /repo/deploy/host/kyr-agent.path'
  check "check zamanlayicisi 2dk/6sa" bash -c 'grep -q "^OnBootSec=2min" /repo/deploy/host/kyr-agent-check.timer && grep -q "^OnUnitActiveSec=6h" /repo/deploy/host/kyr-agent-check.timer'
  check "ajan servisi oneshot process" bash -c 'grep -q "^Type=oneshot" /repo/deploy/host/kyr-agent.service && grep -q "^ExecStart=<KYR_DIR>/deploy/host/kyr-agent.sh process" /repo/deploy/host/kyr-agent.service'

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

  # --- fix round 1 ---
  check "dry-run python3 ve openssh-client paketlerde" bash -c "grep -q 'install -y.*python3' <<<\"\$1\" && grep -q 'install -y.*openssh-client' <<<\"\$1\"" _ "$out_dry"
  check "dry-run docker deposu noble" grep -q "ubuntu noble stable" <<<"$out_dry"
  printf 'ID=ubuntu\nVERSION_ID="22.04"\n' > /tmp/os-release
  out=$(KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1); rc=$?
  check "22.04 dry-run 0 ve jammy" bash -c "[ $rc -eq 0 ] && grep -q 'ubuntu jammy stable' <<<\"\$1\"" _ "$out"
  out=$(KYR_REPO=git@github.com:o/r.git bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "KYR_REPO ile calisir" test "$rc" -eq 0

  # userland-proxy daemon.json birlestirme
  apt-get update -qq >/dev/null 2>&1; apt-get install -y -qq python3 >/dev/null 2>&1
  dj=$(mktemp -d)/daemon.json
  KYR_DOCKER_DAEMON_JSON=$dj bash -c 'source /repo/install.sh; DRY_RUN=0; merge_daemon_json' >/dev/null 2>&1; rc=$?
  check "daemon.json yoksa olusturulur" bash -c "[ $rc -eq 0 ] && python3 -c \"import json,sys;d=json.load(open('$dj'));sys.exit(0 if d=={'userland-proxy':False} else 1)\""
  echo '{"log-driver":"local"}' > "$dj"
  KYR_DOCKER_DAEMON_JSON=$dj bash -c 'source /repo/install.sh; DRY_RUN=0; merge_daemon_json' >/dev/null 2>&1
  check "mevcut anahtarlar korunur" python3 -c "import json,sys;d=json.load(open('$dj'));sys.exit(0 if d=={'log-driver':'local','userland-proxy':False} else 1)"
  check "yedek .bak yazildi" test -f "$dj.bak"
  echo '{bozuk' > "$dj"
  out=$(KYR_DOCKER_DAEMON_JSON=$dj bash -c 'source /repo/install.sh; DRY_RUN=0; merge_daemon_json' 2>&1); rc=$?
  check "gecersiz JSON cikis 1" test "$rc" -eq 1
  check "gecersiz JSON dosyaya dokunulmaz" test "$(cat "$dj")" = '{bozuk'
  check "gecersiz JSON Turkce mesaj" grep -q "geçersiz JSON" <<<"$out"
  echo '{"userland-proxy": false}' > "$dj"
  out=$(KYR_DOCKER_DAEMON_JSON=$dj bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "ayarli ise degismedi" grep -q "değişmedi" <<<"$out"
  check "ayarli ise docker restart yok" bash -c '! grep -q "restart docker" <<<"$1"' _ "$out"
  echo '{"log-driver":"local"}' > "$dj"
  out=$(KYR_DOCKER_DAEMON_JSON=$dj bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "degisecekse restart listelenir" grep -q "restart docker" <<<"$out"
  check "dry-run daemon.json'a yazmadi" test "$(cat "$dj")" = '{"log-driver":"local"}'

  # mevcut klon sahipligi
  apt-get install -y -qq git >/dev/null 2>&1
  cl=$(mktemp -d)/kyr
  git init -q "$cl" 2>/dev/null
  git -C "$cl" -c user.email=a@b -c user.name=t commit -q --allow-empty -m x
  br=$(git -C "$cl" symbolic-ref --short HEAD)
  git -C "$cl" remote add origin git@github-kyr:o/r.git
  git -C "$cl" update-ref "refs/remotes/origin/$br" HEAD
  git -C "$cl" config "branch.$br.remote" origin
  git -C "$cl" config "branch.$br.merge" "refs/heads/$br"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "root sahipli klonda tuzak yok" bash -c '! grep -q -- "-prune" <<<"$1"' _ "$out"
  out=$(KYR_DIR=$cl/yok bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "yeni klonda tuzak yok" bash -c '! grep -q -- "-prune" <<<"$1"' _ "$out"
  chown 1234:1234 "$cl"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "kullanici sahipli klonda find chown" grep -q "chown -h 1234:1234" <<<"$out"
  check "data ve .env budanir" bash -c 'grep -q -- "-path $2/data -o -path $2/.env" <<<"$1" && grep -q -- "-prune" <<<"$1"' _ "$out" "$cl"
  check "ls-files tabanli chown yok" bash -c '! grep -q "ls-files" <<<"$1"' _ "$out"
  # kayittan sonra die (kirli agac) yine de geri yuklemeyi yazdirir
  echo kirli > "$cl/f"; git -C "$cl" add f
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1); rc=$?
  check "kirli agac die cikis 1" test "$rc" -eq 1
  check "die sonrasi da geri yukleme yazdirilir" grep -q "chown -h 1234:1234" <<<"$out"

  # --- Task 10: HTTPS modlari ---
  out=$(bash /repo/install.sh --dry-run --tls internal git@github.com:o/r.git 2>&1); rc=$?
  ip1=$(hostname -I 2>/dev/null | awk '{print $1}')
  check "tls-internal-default-domain cikis 0" test "$rc" -eq 0
  check "tls-internal-default-domain: alan adi hostname -I ilk adresi" bash -c 'grep -q "KYR_TLS_DOMAIN=$2" <<<"$1" && [ -n "$2" ]' _ "$out" "$ip1"
  check "tls-internal KYR_TLS_MODE yazilir" grep -q "KYR_TLS_MODE=internal" <<<"$out"
  out=$(bash /repo/install.sh --dry-run --tls acme git@github.com:o/r.git 2>&1); rc=$?
  check "tls-acme-requires-domain-email cikis 1" test "$rc" -eq 1
  check "tls-acme-requires-domain-email mesaji" grep -q "acme için --domain ve --email gerekli" <<<"$out"
  out=$(bash /repo/install.sh --dry-run --tls acme --domain kyr.test git@github.com:o/r.git 2>&1); rc=$?
  check "acme email olmadan cikis 1" test "$rc" -eq 1
  out=$(bash /repo/install.sh --dry-run --tls acme --domain kyr.test --email a@kyr.test git@github.com:o/r.git 2>&1); rc=$?
  check "acme domain+email cikis 0" test "$rc" -eq 0
  out=$(bash /repo/install.sh --dry-run --tls bogus git@github.com:o/r.git 2>&1); rc=$?
  check "gecersiz tls modu cikis 1" test "$rc" -eq 1
  # configure_env: TLS degiskenleri yalniz eksikse yazilir, mevcut deger korunur.
  d=$(mktemp -d); cp /repo/.env.example "$d/.env.example"
  ( # shellcheck disable=SC1091
    source /repo/install.sh; export TLS_MODE=internal TLS_DOMAIN=kyr.test TLS_EMAIL=""; configure_env "$d" ) >/dev/null 2>&1
  check "yeni .env'e tls degiskenleri yazildi" bash -c "grep -q '^KYR_TLS_MODE=internal\$' '$d/.env' && grep -q '^KYR_TLS_DOMAIN=kyr.test\$' '$d/.env' && grep -q '^KYR_TLS_EMAIL=\$' '$d/.env'"
  ( # shellcheck disable=SC1091
    source /repo/install.sh; export TLS_MODE=acme TLS_DOMAIN=baska.test TLS_EMAIL=x@y.z; configure_env "$d" ) >/dev/null 2>&1
  check "mevcut tls degerleri ezilmedi" bash -c "grep -q '^KYR_TLS_MODE=internal\$' '$d/.env' && grep -q '^KYR_TLS_DOMAIN=kyr.test\$' '$d/.env' && [ \$(grep -c '^KYR_TLS_MODE=' '$d/.env') -eq 1 ]"
  d=$(mktemp -d); printf 'CLICKHOUSE_PASSWORD=x\nSENTINEL=1\n' > "$d/.env"; cp /repo/.env.example "$d/.env.example"
  ( # shellcheck disable=SC1091
    source /repo/install.sh; configure_env "$d" ) >/dev/null 2>&1
  check "eski .env'e eksik tls degiskenleri eklenir (off)" bash -c "grep -q '^KYR_TLS_MODE=off\$' '$d/.env' && grep -q '^SENTINEL=1\$' '$d/.env' && grep -q '^CLICKHOUSE_PASSWORD=x\$' '$d/.env'"

  exit "$fail"
fi

if [ "${1:-}" = "--shellcheck" ]; then
  exec docker run --rm -v "$ROOT":/m -w /m koalaman/shellcheck:stable install.sh tests/install/run.sh
fi

docker run --rm -v "$ROOT":/repo:ro ubuntu:24.04 bash /repo/tests/install/run.sh --inner
