#!/usr/bin/env bash
# install.sh test harness: ubuntu:24.04 konteyneri icinde --dry-run, girdi dogrulama ve (fonksiyonlar
# kaynak olarak yuklenip gecici dizinlerle cagrilarak) idempotentlik senaryolari. Gercek kurulum yapmaz.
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
  # shellcheck disable=SC2329  # check ile dolayli cagrilir
  has() { grep -qF -- "$2" <<<"$1"; }
  snapshot() { find /etc /usr/local /var/lib /var/cache /opt /root -xdev 2>/dev/null | grep -Ev '^/etc/(hostname|hosts|resolv.conf)$' | sort; }

  before=$(snapshot)
  out=$(bash /repo/install.sh --dry-run 2>&1); rc=$?
  after=$(snapshot)
  check "dry-run cikis kodu 0" test "$rc" -eq 0
  for n in 1 2 3 4 5 6 7 8 9 10 11 12; do
    check "dry-run adim $n/12 listeli" grep -q "\[$n/12\]" <<<"$out"
  done
  check "dry-run hicbir dosya yazmadi" test "$before" = "$after"
  check "dry-run hicbir sey kurmadi" bash -c '! command -v clickhouse-server && ! command -v caddy && ! id kyr' >/dev/null 2>&1
  check "dry-run varsayilan repo (https)" has "$out" "repo: https://github.com/BekirKayraCigdem/kyr-analyzer.git (https)"
  check "dry-run docker yok" bash -c '! grep -qiE "docker (compose|ce)|docker-ce|daemon.json|conntrack" <<<"$1"' _ "$out"
  check "dry-run clickhouse anahtar parmak izi" has "$out" "3A9EA1193A97B548BE1457D48919F6BD2B48D754"
  check "dry-run caddy anahtar parmak izi" has "$out" "65760C51EDEA2017CEA2CA15155B6D79CA56EA34"
  check "dry-run clickhouse deposu" has "$out" "https://packages.clickhouse.com/deb stable main"
  check "dry-run caddy deposu" has "$out" "https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main"
  check "dry-run 26.3 sabitleme" bash -c 'grep -qF "Pin: version 26.3.*" <<<"$1" && grep -qF "Pin-Priority: 1001" <<<"$1"' _ "$out"
  check "dry-run apt-mark hold" has "$out" "apt-mark hold clickhouse-server clickhouse-client clickhouse-common-static"
  check "dry-run go sha256" grep -q "go.dev/dl/go1\.27\.[0-9]*\.linux-amd64\.tar\.gz indirilir, SHA-256 [0-9a-f]\{64\}" <<<"$out"
  check "dry-run node SHASUMS256" grep -q "nodejs.org/dist/v22\.[0-9.]*/SHASUMS256.txt ile doğrulanır" <<<"$out"
  check "dry-run kyr kullanicisi" has "$out" "useradd --system --user-group --home-dir /var/lib/kyr-analyzer --no-create-home --shell /usr/sbin/nologin kyr"
  check "dry-run kyr-build kullanicisi" has "$out" "--shell /usr/sbin/nologin kyr-build"
  check "dry-run requests kyr'a ait 0755" has "$out" "install -d -m 0755 -o kyr -g kyr /var/lib/kyr-analyzer/agent/requests"
  check "dry-run ajan dizinleri root" has "$out" "install -d -m 0755 -o root -g root /var/lib/kyr-analyzer /var/lib/kyr-analyzer/agent /var/lib/kyr-analyzer/agent/jobs"
  check "dry-run exports 0750 root:kyr (yedekler herkese acik degil)" has "$out" "install -d -m 0750 -o root -g kyr /var/lib/kyr-analyzer/agent/exports"
  check "dry-run spool/geoip 0750" has "$out" "install -d -m 0750 -o kyr -g kyr /var/lib/kyr-analyzer/spool /var/lib/kyr-analyzer/geoip"
  check "dry-run alerts 0700" has "$out" "install -d -m 0700 -o kyr -g kyr /var/lib/kyr-analyzer/alerts"
  check "dry-run kyr.env 0640" has "$out" "/etc/kyr-analyzer/kyr.env oluşturulur (root:kyr 0640)"
  check "dry-run agent.env yazilir" has "$out" "/etc/kyr-analyzer/agent.env yazılır"
  check "dry-run users.d kyr.xml" has "$out" "/etc/clickhouse-server/users.d/kyr.xml yoksa üretilir"
  check "dry-run kyr_test yok (--dev degil)" bash -c '! grep -q "kyr-test.xml\|test.env" <<<"$1"' _ "$out"
  check "dry-run kyr veritabani" has "$out" "CREATE DATABASE IF NOT EXISTS kyr"
  check "dry-run derleme" has "$out" "deploy/host/kyr-release.sh build"
  check "dry-run dagitim" has "$out" "deploy/host/kyr-release.sh deploy"
  check "dry-run servisler etkin" has "$out" "systemctl enable clickhouse-server.service caddy.service kyr-analyzer.target kyr-collector.service kyr-api.service"
  check "dry-run ajan zamanlayicilari" has "$out" "systemctl enable --now kyr-agent.path kyr-agent-check.timer"
  check "dry-run klon dal main" has "$out" "git clone --branch main https://github.com/BekirKayraCigdem/kyr-analyzer.git /opt/kyr-analyzer"
  check "dry-run python3/gnupg/xz paketleri" bash -c 'grep -q "install -y.*python3" <<<"$1" && grep -q "install -y.*gnupg" <<<"$1" && grep -q "install -y.*xz-utils" <<<"$1"' _ "$out"
  check "dry-run gcc yok (--dev degil)" bash -c '! grep -q "install -y.* gcc" <<<"$1"' _ "$out"
  check "dry-run kuru calisma ozeti" has "$out" "Kuru çalışma bitti"

  # --dev
  out=$(bash /repo/install.sh --dry-run --dev 2>&1); rc=$?
  check "dev: cikis 0" test "$rc" -eq 0
  check "dev: gcc" grep -q "install -y.* gcc" <<<"$out"
  check "dev: test.env" has "$out" "/etc/kyr-analyzer/test.env yazılır"
  check "dev: kyr-test.xml" has "$out" "users.d/kyr-test.xml yoksa üretilir"
  check "dev: profile.d PATH" has "$out" "/etc/profile.d/kyr-dev.sh"

  # --branch, KYR_REPO, ssh, yerel yol
  out=$(bash /repo/install.sh --dry-run --branch gelistirme 2>&1)
  check "branch: klon dali" has "$out" "git clone --branch gelistirme"
  check "branch: agent.env dali" has "$out" "KYR_BRANCH=gelistirme"
  bash /repo/install.sh --dry-run --branch 'x;y' >/dev/null 2>&1; rc=$?
  check "branch: gecersiz ad cikis 1" test "$rc" -eq 1
  out=$(KYR_REPO=git@github.com:o/r.git bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "KYR_REPO ssh ile calisir" test "$rc" -eq 0
  check "ssh: deploy key akisi" bash -c 'grep -q "ssh-keygen -t ed25519" <<<"$1" && grep -q "git ls-remote git@github-kyr:o/r.git" <<<"$1"' _ "$out"
  out=$(bash /repo/install.sh --dry-run https://github.com/o/r 2>&1); rc=$?
  check "https .git eklenir" bash -c '[ "$2" -eq 0 ] && grep -q "repo: https://github.com/o/r.git (https)" <<<"$1"' _ "$out" "$rc"
  out=$(bash /repo/install.sh --dry-run /srv/kyr.git 2>&1); rc=$?
  check "yerel yol kabul" bash -c '[ "$2" -eq 0 ] && grep -q "(local)" <<<"$1" && grep -q "git clone --branch main /srv/kyr.git" <<<"$1"' _ "$out" "$rc"
  out=$(bash /repo/install.sh --dry-run file:///srv/kyr.git 2>&1); rc=$?
  check "file:// kabul" bash -c '[ "$2" -eq 0 ] && grep -q "git clone --branch main /srv/kyr.git" <<<"$1"' _ "$out" "$rc"

  out=$(bash /repo/install.sh --dry-run https://x 2>&1); rc=$?
  check "kotu URL cikis 1" test "$rc" -eq 1
  check "kotu URL mesaji" grep -q "geçersiz repo adresi" <<<"$out"
  out=$(bash /repo/install.sh --dry-run --no-docker-install 2>&1); rc=$?
  check "--no-docker-install kaldirildi" bash -c '[ "$2" -eq 1 ] && grep -q "kaldırıldı" <<<"$1"' _ "$out" "$rc"

  # Token: yazdirilmaz, yalniz https ile, karakter denetimi
  out=$(KYR_GITHUB_TOKEN=github_pat_GIZLI123abc bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "token: cikis 0" test "$rc" -eq 0
  check "token: ciktida yok" bash -c '! grep -q "GIZLI123abc" <<<"$1"' _ "$out"
  check "token: git-credentials 0600" has "$out" "/etc/kyr-analyzer/git-credentials yazılır (0600 root; token gösterilmez)"
  KYR_GITHUB_TOKEN=abc bash /repo/install.sh --dry-run git@github.com:o/r.git >/dev/null 2>&1; rc=$?
  check "token: ssh ile cikis 1" test "$rc" -eq 1
  # shellcheck disable=SC2016  # bilerek genisletilmemis
  out=$(KYR_GITHUB_TOKEN='abc$(id)' bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "token: gecersiz karakter cikis 1" bash -c '[ "$2" -eq 1 ] && ! grep -q "(id)" <<<"$1"' _ "$out" "$rc"

  printf 'ID=debian\nVERSION_ID="12"\n' > /tmp/os-release
  out=$(KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "Ubuntu olmayan OS cikis 1" test "$rc" -eq 1
  check "Ubuntu olmayan OS mesaji" grep -q "Ubuntu" <<<"$out"
  printf 'ID=ubuntu\nVERSION_ID="20.04"\n' > /tmp/os-release
  KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run >/dev/null 2>&1; rc=$?
  check "Ubuntu 20.04 reddedilir" test "$rc" -eq 1
  printf 'ID=ubuntu\nVERSION_ID="22.04"\n' > /tmp/os-release
  out=$(KYR_OS_RELEASE=/tmp/os-release bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "22.04 dry-run 0 ve jammy" bash -c '[ "$2" -eq 0 ] && grep -q "Ubuntu 22.04 (jammy" <<<"$1"' _ "$out" "$rc"

  # --- HTTPS modlari ---
  out=$(bash /repo/install.sh --dry-run --tls internal 2>&1); rc=$?
  ip1=$(hostname -I 2>/dev/null | awk '{print $1}')
  check "tls-internal-default-domain cikis 0" test "$rc" -eq 0
  check "tls-internal-default-domain: alan adi hostname -I ilk adresi" bash -c 'grep -q "KYR_TLS_DOMAIN=$2" <<<"$1" && [ -n "$2" ]' _ "$out" "$ip1"
  check "tls-internal KYR_TLS_MODE yazilir" grep -q "KYR_TLS_MODE=internal" <<<"$out"
  out=$(bash /repo/install.sh --dry-run --tls acme 2>&1); rc=$?
  check "tls-acme-requires-domain-email cikis 1" test "$rc" -eq 1
  check "tls-acme-requires-domain-email mesaji" grep -q "acme için --domain ve --email gerekli" <<<"$out"
  bash /repo/install.sh --dry-run --tls acme --domain kyr.test >/dev/null 2>&1; rc=$?
  check "acme email olmadan cikis 1" test "$rc" -eq 1
  bash /repo/install.sh --dry-run --tls acme --domain kyr.test --email a@kyr.test >/dev/null 2>&1; rc=$?
  check "acme domain+email cikis 0" test "$rc" -eq 0
  bash /repo/install.sh --dry-run --tls bogus >/dev/null 2>&1; rc=$?
  check "gecersiz tls modu cikis 1" test "$rc" -eq 1

  # --- Birim ve yapilandirma dosyalari ---
  U=/repo/deploy/systemd H=/repo/deploy/host
  check "collector: kyr kullanicisi" grep -q "^User=kyr$" "$U/kyr-collector.service"
  check "collector: 514/601 icin CAP_NET_BIND_SERVICE" bash -c 'grep -q "^AmbientCapabilities=CAP_NET_BIND_SERVICE$" "$1" && grep -q "^CapabilityBoundingSet=CAP_NET_BIND_SERVICE$" "$1"' _ "$U/kyr-collector.service"
  check "collector: sertlestirme" bash -c 'for k in NoNewPrivileges=yes ProtectSystem=strict ProtectHome=yes PrivateTmp=yes; do grep -q "^$k$" "$1" || exit 1; done' _ "$U/kyr-collector.service"
  check "collector: yazilabilir yollar" grep -q "^ReadWritePaths=/var/lib/kyr-analyzer/spool /var/lib/kyr-analyzer/agent/requests$" "$U/kyr-collector.service"
  check "collector/api/target: clickhouse Wants+After (Requires degil; ClickHouse bakimi collector'u durdurmaz)" bash -c 'for f in "$@"; do grep -q "^Wants=clickhouse-server.service$" "$f" && grep -q "^After=.*clickhouse-server.service" "$f" && ! grep -q "^Requires=clickhouse" "$f" || exit 1; done' _ "$U/kyr-collector.service" "$U/kyr-api.service" "$U/kyr-analyzer.target"
  check "collector/api: kyr.env, yeniden baslatma" bash -c 'for f in "$@"; do grep -q "^EnvironmentFile=/etc/kyr-analyzer/kyr.env$" "$f" && grep -q "^Restart=on-failure$" "$f" && grep -q "^PartOf=kyr-analyzer.target$" "$f" || exit 1; done' _ "$U/kyr-collector.service" "$U/kyr-api.service"
  check "api: yetki yok, sertlestirme" bash -c 'grep -q "^CapabilityBoundingSet=$" "$1" && grep -q "^ProtectSystem=strict$" "$1" && ! grep -q AmbientCapabilities "$1"' _ "$U/kyr-api.service"
  check "api: yazilabilir yollar" grep -q "^ReadWritePaths=/var/lib/kyr-analyzer/agent/requests /var/lib/kyr-analyzer/geoip /var/lib/kyr-analyzer/alerts$" "$U/kyr-api.service"
  check "target: iki servisi ister" grep -q "^Wants=kyr-collector.service kyr-api.service$" "$U/kyr-analyzer.target"
  check "kyr.env: api yalniz 127.0.0.1" grep -q "^KYR_API_ADDR=127.0.0.1:8080$" /repo/deploy/kyr.env.example
  check "kyr.env: syslog portlari" bash -c 'grep -q "^KYR_UDP_ADDR=:514$" "$1" && grep -q "^KYR_TCP_ADDR=:514$" "$1" && grep -q "^KYR_TCP_RELIABLE_ADDR=:601$" "$1"' _ /repo/deploy/kyr.env.example
  check "clickhouse: yalniz loopback" bash -c 'grep -q "<listen_host>127.0.0.1</listen_host>" "$1" && grep -q "<listen_host>::1</listen_host>" "$1" && ! grep -q "0.0.0.0\|<listen_host>::</listen_host>" "$1"' _ /repo/deploy/clickhouse/config.d/kyr.xml
  check "path birimi istek dizinini izler" bash -c 'grep -q "^PathChanged=/var/lib/kyr-analyzer/agent/requests$" "$1" && grep -q "^DirectoryNotEmpty=/var/lib/kyr-analyzer/agent/requests$" "$1"' _ "$H/kyr-agent.path"
  check "check zamanlayicisi 2dk/6sa" bash -c 'grep -q "^OnBootSec=2min" "$1" && grep -q "^OnUnitActiveSec=6h" "$1"' _ "$H/kyr-agent-check.timer"
  check "ajan servisi oneshot process" bash -c 'grep -q "^Type=oneshot" "$1" && grep -q "^ExecStart=<KYR_DIR>/deploy/host/kyr-agent.sh process" "$1"' _ "$H/kyr-agent.service"
  check "birimlerde docker yok" bash -c '! grep -rqi docker "$@"' _ "$U" "$H"/*.service "$H"/*.path "$H"/*.timer
  check "docker dosyalari kaldirildi" bash -c '! [ -e /repo/docker-compose.yml ] && ! [ -e /repo/backend/Dockerfile ] && ! [ -e /repo/web/Dockerfile ] && ! ls /repo/deploy/host/kyr-conntrack-fix* >/dev/null 2>&1'
  check "kyr-admin yalniz root ve uc komut" bash -c 'grep -q "id -u)\" -eq 0" "$1" && grep -q "reset-password|reset-totp" "$1" && grep -q "hash-password) \[" "$1"' _ "$H/kyr-admin"

  # --- Fonksiyonlar (kaynak olarak; gecici dizinler) ---
  apt-get update -qq >/dev/null 2>&1; apt-get install -y -qq git python3 >/dev/null 2>&1
  T=$(mktemp -d)
  mkdir -p "$T/repo/deploy/host" "$T/repo/deploy/clickhouse"
  cp /repo/deploy/kyr.env.example "$T/repo/deploy/"
  cp /repo/deploy/host/agent.env.example "$T/repo/deploy/host/"
  cp /repo/deploy/clickhouse/users.d.*.tmpl "$T/repo/deploy/clickhouse/"
  fn() { # fn <etc> <komutlar>: install.sh fonksiyonlarini gecici yollarla calistirir
    local etc=$1; shift
    KYR_DIR="$T/repo" KYR_ETC="$etc" KYR_CH_ETC="$etc/ch" bash -c 'source /repo/install.sh; '"$*" 2>&1
  }

  # configure_env: yoksa olusturur; varsa degerlere dokunmaz, yalniz eksik anahtar ekler
  E=$T/e1
  fn "$E" 'TLS_MODE=internal TLS_DOMAIN=kyr.test TLS_EMAIL=""; configure_env' >/dev/null
  pw=$(sed -n 's/^CLICKHOUSE_PASSWORD=//p' "$E/kyr.env")
  check "kyr.env olusturuldu, 32 hex parola" bash -c '[[ "$1" =~ ^[0-9a-f]{32}$ ]]' _ "$pw"
  check "kyr.env 0640" test "$(stat -c %a "$E/kyr.env")" = 640
  check "kyr.env tls degerleri" bash -c 'grep -q "^KYR_TLS_MODE=internal$" "$1" && grep -q "^KYR_TLS_DOMAIN=kyr.test$" "$1" && [ "$(grep -c "^KYR_TLS_MODE=" "$1")" -eq 1 ]' _ "$E/kyr.env"
  check "kyr.env yerel adresler" bash -c 'grep -q "^CLICKHOUSE_ADDR=127.0.0.1:9000$" "$1" && grep -q "^KYR_AGENT_DIR=/var/lib/kyr-analyzer/agent$" "$1"' _ "$E/kyr.env"
  echo 'SENTINEL=1' >> "$E/kyr.env"
  before=$(cat "$E/kyr.env")
  fn "$E" 'TLS_MODE=acme TLS_DOMAIN=baska.test TLS_EMAIL=x@y.z; configure_env' >/dev/null
  check "kyr.env yeniden calistirmada degismedi" test "$before" = "$(cat "$E/kyr.env")"
  sed -i '/^KYR_API_ADDR=/d; /^KYR_TLS_EMAIL=/d' "$E/kyr.env"
  fn "$E" 'TLS_MODE=off TLS_EMAIL=e@kyr.test; configure_env' >/dev/null
  check "kyr.env eksik anahtarlar eklendi, parola ayni" bash -c 'grep -q "^KYR_API_ADDR=127.0.0.1:8080$" "$1" && grep -q "^KYR_TLS_EMAIL=e@kyr.test$" "$1" && grep -q "^CLICKHOUSE_PASSWORD=$2$" "$1" && grep -q "^SENTINEL=1$" "$1"' _ "$E/kyr.env" "$pw"
  E2=$T/e2; mkdir -p "$E2"; printf 'DEVICE_DEFAULT_TZ=UTC\n' > "$E2/kyr.env"
  out=$(fn "$E2" 'configure_env'); rc=$?
  check "kyr.env parolasiz ise durur" bash -c '[ "$2" -ne 0 ] && grep -q "CLICKHOUSE_PASSWORD yok" <<<"$1"' _ "$out" "$rc"
  # Docker kurulumundan tasima: eski .env degerleri
  E3=$T/e3
  # shellcheck disable=SC2016  # bcrypt hash'i bilerek tek tirnakta
  printf '%s\n' 'CLICKHOUSE_PASSWORD=eskiparola' "KYR_ADMIN_PASSWORD_HASH='\$2a\$10\$abc'" 'KYR_TLS_MODE=internal' 'KYR_TLS_DOMAIN=10.0.0.5' 'DOCKER_ONLY=x' 'SYSLOG_UDP_PORT=5514' 'SYSLOG_TCP_RELIABLE_PORT="6601"' > "$T/repo/.env"
  fn "$E3" 'configure_env' >/dev/null
  # shellcheck disable=SC2016
  check "eski .env tasindi" bash -c 'grep -q "^CLICKHOUSE_PASSWORD=eskiparola$" "$1" && grep -qF "KYR_ADMIN_PASSWORD_HASH='"'"'\$2a\$10\$abc'"'"'" "$1" && grep -q "^KYR_TLS_MODE=internal$" "$1" && ! grep -q DOCKER_ONLY "$1" && [ "$(grep -c "^CLICKHOUSE_PASSWORD=" "$1")" -eq 1 ]' _ "$E3/kyr.env"
  check "eski .env syslog portlari dinleme adresine cevrildi" bash -c 'grep -q "^KYR_UDP_ADDR=:5514$" "$1" && grep -q "^KYR_TCP_ADDR=:514$" "$1" && grep -q "^KYR_TCP_RELIABLE_ADDR=:6601$" "$1"' _ "$E3/kyr.env"
  rm -f "$T/repo/.env"

  # agent.env / test.env: bir kez yazilir
  fn "$E" 'BRANCH=main; write_agent_env' >/dev/null
  check "agent.env yazildi" bash -c 'grep -q "^KYR_DIR=$2$" "$1" && grep -q "^KYR_DATA_DIR=/var/lib/kyr-analyzer$" "$1" && grep -q "^KYR_SERVICE_USER=kyr$" "$1"' _ "$E/agent.env" "$T/repo"
  echo 'SENTINEL=1' >> "$E/agent.env"; before=$(cat "$E/agent.env")
  fn "$E" 'write_agent_env' >/dev/null
  check "agent.env ezilmedi" test "$before" = "$(cat "$E/agent.env")"
  fn "$E" 'DEV=0; write_test_env' >/dev/null
  check "test.env --dev olmadan yazilmaz" test ! -e "$E/test.env"
  fn "$E" 'DEV=1; write_test_env' >/dev/null
  tpw=$(sed -n 's/^CLICKHOUSE_PASSWORD=//p' "$E/test.env")
  check "test.env --dev ile yazildi" bash -c '[[ "$2" =~ ^[0-9a-f]{32}$ ]] && grep -q "^KYR_TEST_CLICKHOUSE_USER=kyr_test$" "$1" && [ "$(stat -c %a "$1")" = 640 ]' _ "$E/test.env" "$tpw"

  # users.d: sha256(kyr.env parolasi), default yerel + rastgele; yeniden calistirmada ezilmez
  fn "$E" 'DEV=1; configure_ch_users' >/dev/null
  x=$E/ch/users.d/kyr.xml tx=$E/ch/users.d/kyr-test.xml
  want=$(printf '%s' "$pw" | sha256sum | cut -d' ' -f1)
  check "users.d kyr.xml kyr sha256" grep -q "<password_sha256_hex>$want</password_sha256_hex>" "$x"
  check "users.d yer tutucu kalmadi" bash -c '! grep -q "@[A-Z_0-9]*@" "$1" "$2"' _ "$x" "$tx"
  check "users.d default yerel ve parolali, kyr yerel" python3 - "$x" "$want" <<'PY'
import sys, xml.etree.ElementTree as ET
r = ET.parse(sys.argv[1]).getroot().find('users')
d, k = r.find('default'), r.find('kyr')
assert d.get('replace') == 'replace'
h = d.findtext('password_sha256_hex')
assert len(h) == 64 and h != sys.argv[2]
assert [i.text for i in d.find('networks')] == ['::1', '127.0.0.1']
assert [i.text for i in k.find('networks')] == ['::1', '127.0.0.1']
assert k.findtext('access_management') == '1'
PY
  check "users.d kyr.xml 0640" test "$(stat -c %a "$x")" = 640
  twant=$(printf '%s' "$tpw" | sha256sum | cut -d' ' -f1)
  check "users.d kyr-test.xml kisitli yetki" bash -c 'grep -q "<password_sha256_hex>$2</password_sha256_hex>" "$1" && grep -q "GRANT ALL ON kyr_test_\*\.\*" "$1" && ! grep -q "GRANT ALL ON \*" "$1"' _ "$tx" "$twant"
  check "XML yorumlarinda -- yok" python3 - <<'PY'
import re, glob
for f in glob.glob('/repo/deploy/clickhouse/*.tmpl') + glob.glob('/repo/deploy/clickhouse/config.d/*.xml'):
    for m in re.finditer(r'<!--(.*?)-->', open(f).read(), re.S):
        assert '--' not in m.group(1), f
PY
  before=$(cat "$x" "$tx")
  sed -i 's/^CLICKHOUSE_PASSWORD=.*/CLICKHOUSE_PASSWORD=degisti/' "$E/kyr.env"
  fn "$E" 'DEV=1; configure_ch_users' >/dev/null
  check "users.d yeniden calistirmada ezilmedi" test "$before" = "$(cat "$x" "$tx")"

  # GitHub kimligi: 0600, token ciktida yok
  E4=$T/e4
  out=$(fn "$E4" 'REPO_KIND=https; GITHUB_TOKEN=github_pat_GIZLI999; setup_https_credentials')
  check "git-credentials 0600 ve icerik" bash -c '[ "$(stat -c %a "$1")" = 600 ] && grep -qx "https://x-access-token:github_pat_GIZLI999@github.com" "$1"' _ "$E4/git-credentials"
  check "git-credentials token yazdirilmadi" bash -c '! grep -q GIZLI999 <<<"$1"' _ "$out"

  # Token istemi (/dev/tty yerine KYR_TTY dosyasi): ozel repo, kayitli kimlik yok -> sorulur, kaydedilir
  printf 'github_pat_TTY777\n' > "$T/tty"
  E5=$T/e5
  out=$(fn "$E5" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; repo_is_public() { return 1; }; KYR_TTY='"$T/tty"'; setup_https_credentials')
  check "token istemi: terminalden okunup kaydedildi" grep -qx "https://x-access-token:github_pat_TTY777@github.com" "$E5/git-credentials"
  check "token istemi: token yazdirilmadi" bash -c '! grep -q TTY777 <<<"$1" && grep -q "GitHub token (gizli" <<<"$1"' _ "$out"
  printf 'github_pat_YENI888\n' > "$T/tty"
  fn "$E5" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; repo_is_public() { return 1; }; KYR_TTY='"$T/tty"'; setup_https_credentials' >/dev/null
  check "token istemi: kayitli kimlik varken sorulmaz" grep -q TTY777 "$E5/git-credentials"
  fn "$E5" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; NEW_TOKEN=1; KYR_TTY='"$T/tty"'; setup_https_credentials' >/dev/null
  check "token istemi: --new-token ile yenilenir" bash -c 'grep -q YENI888 "$1" && [ "$(stat -c %a "$1")" = 600 ]' _ "$E5/git-credentials"
  E6=$T/e6
  out=$(fn "$E6" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; repo_is_public() { return 0; }; KYR_TTY='"$T/tty"'; setup_https_credentials')
  check "token istemi: herkese acik repoda sorulmaz" bash -c '[ ! -e "$2/git-credentials" ] && ! grep -q "GitHub token (gizli" <<<"$1"' _ "$out" "$E6"
  out=$(fn "$E6" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; repo_is_public() { return 1; }; KYR_TTY=/yok/tty; setup_https_credentials')
  check "token istemi: terminal yoksa uyari, dosya yok" bash -c '[ ! -e "$2/git-credentials" ] && grep -q "terminal yok" <<<"$1"' _ "$out" "$E6"
  # shellcheck disable=SC2016  # bilerek genisletilmemis
  printf 'abc$(id)\n' > "$T/tty"
  out=$(fn "$E6" 'REPO_KIND=https; REPO_URL=https://github.com/o/r.git; repo_is_public() { return 1; }; KYR_TTY='"$T/tty"'; setup_https_credentials'); rc=$?
  check "token istemi: gecersiz karakter reddedilir" bash -c '[ "$2" -ne 0 ] && [ ! -e "$3/git-credentials" ] && ! grep -q "(id)" <<<"$1"' _ "$out" "$rc" "$E6"

  # stdin oneki (README tek komutu): { printf "KYR_GITHUB_TOKEN=..."; cat install.sh; } | bash
  out=$({ printf 'KYR_GITHUB_TOKEN=%s\n' github_pat_STDIN555; cat /repo/install.sh; } | bash -s -- --dry-run 2>&1); rc=$?
  check "stdin oneki: token alinir, yazdirilmaz" bash -c '[ "$2" -eq 0 ] && grep -q "git-credentials yazılır" <<<"$1" && ! grep -q STDIN555 <<<"$1"' _ "$out" "$rc"
  check "README tek komutu sudo'ya token vermez" bash -c '! grep -qE "\| *sudo KYR_GITHUB_TOKEN" "$1" "$2" "$3" && grep -q "^read -rsp \"GitHub token: \" T .*| sudo bash; unset T$" "$1"' _ /repo/docs/teknik.md /repo/deploy/host/INSTALL.md /repo/install.sh

  # Dry-run kurulu sistemde: mevcut dosyalara dokunmaz
  before=$(find "$E" -type f -exec md5sum {} + | sort)
  KYR_ETC="$E" KYR_CH_ETC="$E/ch" bash /repo/install.sh --dry-run >/dev/null 2>&1
  check "dry-run mevcut kurulumda dosyalara dokunmadi" test "$before" = "$(find "$E" -type f -exec md5sum {} + | sort)"

  # mevcut klon: origin kontrolu ve sahiplik
  cl=$(mktemp -d)/kyr
  git init -q "$cl" 2>/dev/null
  git -C "$cl" -c user.email=a@b -c user.name=t commit -q --allow-empty -m x
  br=$(git -C "$cl" symbolic-ref --short HEAD)
  git -C "$cl" remote add origin git@github-kyr:o/r.git
  git -C "$cl" update-ref "refs/remotes/origin/$br" HEAD
  git -C "$cl" config "branch.$br.remote" origin
  git -C "$cl" config "branch.$br.merge" "refs/heads/$br"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "repo verilmeden mevcut klonun origin'i kullanilir" bash -c '[ "$2" -eq 0 ] && grep -q "repo: git@github.com:o/r.git (ssh)" <<<"$1"' _ "$out" "$rc"
  out=$(KYR_GITHUB_TOKEN=github_pat_SSH1 KYR_DIR=$cl bash /repo/install.sh --dry-run 2>&1); rc=$?
  check "SSH klonu + token: https'e cevrilir" bash -c '[ "$2" -eq 0 ] && grep -q "https + token erişimine çevrilecek" <<<"$1" && grep -q "remote set-url origin https://github.com/o/r.git" <<<"$1" && ! grep -q SSH1 <<<"$1"' _ "$out" "$rc"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run --new-token 2>&1); rc=$?
  check "SSH klonu + --new-token: https'e cevrilir, token sorulur" bash -c '[ "$2" -eq 0 ] && grep -q "https + token erişimine çevrilecek" <<<"$1" && grep -q "terminalden gizli sorulur" <<<"$1"' _ "$out" "$rc"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:baska/r.git 2>&1); rc=$?
  check "baska repoya ait klon reddedilir" bash -c '[ "$2" -eq 1 ] && grep -q "başka bir repoya ait" <<<"$1"' _ "$out" "$rc"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "root sahipli klonda tuzak yok" bash -c '! grep -q -- "-prune" <<<"$1"' _ "$out"
  check "mevcut klonda pull --ff-only" grep -q "pull --ff-only" <<<"$out"
  out=$(KYR_DIR=$cl/yok bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "yeni klonda tuzak yok" bash -c '! grep -q -- "-prune" <<<"$1"' _ "$out"
  chown 1234:1234 "$cl"
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1)
  check "kullanici sahipli klonda find chown" grep -q "chown -h 1234:1234" <<<"$out"
  check "data ve .env budanir" bash -c 'grep -q -- "-path $2/data -o -path $2/.env" <<<"$1" && grep -q -- "-prune" <<<"$1"' _ "$out" "$cl"
  echo kirli > "$cl/f"; git -c safe.directory="*" -C "$cl" add f
  out=$(KYR_DIR=$cl bash /repo/install.sh --dry-run git@github.com:o/r.git 2>&1); rc=$?
  check "kirli agac die cikis 1" test "$rc" -eq 1
  check "die sonrasi da geri yukleme yazdirilir" grep -q "chown -h 1234:1234" <<<"$out"

  # curl | bash: stdin'den okununca (BASH_SOURCE bos) main calisir
  out=$(bash -s -- --dry-run < /repo/install.sh 2>&1); rc=$?
  check "stdin'den (curl | bash) main calisir" bash -c '[ "$2" -eq 0 ] && grep -q "\[12/12\]" <<<"$1"' _ "$out" "$rc"

  exit "$fail"
fi

if [ "${1:-}" = "--shellcheck" ]; then
  exec docker run --rm -v "$ROOT":/m -w /m koalaman/shellcheck:stable install.sh tests/install/run.sh
fi

docker run --rm -v "$ROOT":/repo:ro ubuntu:24.04 bash /repo/tests/install/run.sh --inner
