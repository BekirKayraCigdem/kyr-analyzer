#!/usr/bin/env bash
# deploy/host/kyr-release.sh test harness: gecici dizinlerde sahte go/npm (derleme), sahte systemctl ve
# sahte collector/api ikilileriyle (healthcheck FAKE_UNHEALTHY'ye gore) derleme, etkinlestirme, saglik,
# geri donus ve Caddyfile uretimi. Root/sudo/ag gerektirmez. Kullanim: bash tests/release/run.sh
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
REL="$ROOT/deploy/host/kyr-release.sh"

fail=0
ok()    { echo "ok   - $1"; }
bad()   { echo "FAIL - $1"; fail=1; }
check() { local name=$1; shift; if "$@"; then ok "$name"; else bad "$name"; fi; }

T=$(mktemp -d)
# shellcheck disable=SC2329  # trap ile cagrilir
cleanup() { rm -rf "$T"; }
trap cleanup EXIT
mkdir -p "$T/go/bin" "$T/node/bin" "$T/fakebin" "$T/etc"
LOG="$T/calls.log"; : > "$LOG"

# Sahte go: -o <cikti> icin, derleme anindaki VERSION_MARK'i tasiyan sahte ikili yazar; BREAK varsa hata.
cat > "$T/go/bin/go" <<'F'
#!/usr/bin/env bash
[ ! -e BREAK ] || { echo "sahte derleme hatasi" >&2; exit 1; }
echo "go: downloading example.com/mod v1.0.0 (stdout gurultusu)"
out=""; while [ $# -gt 0 ]; do [ "$1" = -o ] && out=$2; shift; done
mark=$(cat VERSION_MARK)
cat > "$out" <<EOF
#!/usr/bin/env bash
if [ "\$1" = healthcheck ]; then
  case " \${FAKE_UNHEALTHY:-} " in *" $mark "*) echo "sagliksiz $mark" >&2; exit 1 ;; esac
  exit 0
fi
echo "$mark \$*"
EOF
chmod +x "$out"
F
cat > "$T/node/bin/npm" <<'F'
#!/usr/bin/env bash
# Gercek npm/vite gibi stdout'a ilerleme yazar: kyr-release.sh build bunu stdout'a sizdirmamali.
echo "npm $* (stdout gurultusu)"
case "$1" in
  ci) echo "added 254 packages in 3s" ;;
  run) echo "vite v7 building for production..."; mkdir -p dist/assets && cat ../backend/VERSION_MARK > dist/index.html
       echo "dist/index.html  0.46 kB" ;;
esac
F
cat > "$T/fakebin/systemctl" <<F
#!/usr/bin/env bash
echo "systemctl \$*" >> "$LOG"
exit 0
F
chmod +x "$T/go/bin/go" "$T/node/bin/npm" "$T/fakebin/systemctl"

# Depo: gercek deploy/ dizini + isaretli sahte backend/web
R="$T/repo"
mkdir -p "$R/backend" "$R/web"
cp -R "$ROOT/deploy" "$R/deploy"
echo v1 > "$R/backend/VERSION_MARK"; echo '{}' > "$R/web/package.json"
git -C "$R" init -q -b main
git -C "$R" config user.email t@t; git -C "$R" config user.name t
git -C "$R" add -A; git -C "$R" commit -q -m v1
commit() { # commit <isaret> [BREAK]
  echo "$1" > "$R/backend/VERSION_MARK"
  if [ "${2:-}" = BREAK ]; then touch "$R/backend/BREAK"; else rm -f "$R/backend/BREAK"; fi
  git -C "$R" add -A; git -C "$R" commit -q -m "$1"
}
sha() { git -C "$R" rev-parse --short=12 HEAD; }

cat > "$T/etc/kyr.env" <<'E'
CLICKHOUSE_PASSWORD=x
KYR_TCP_ADDR=:514
KYR_TLS_MODE=off
KYR_TLS_DOMAIN=
KYR_TLS_EMAIL=
WEB_PORT=80
E

run_rel() { # run_rel <komut> [DEGISKEN=deger...]: kyr-release.sh'i gecici yollarla calistirir
  local c=$1; shift
  env PATH="$T/fakebin:$PATH" KYR_DIR="$R" KYR_LIB="$T/lib" KYR_ETC="$T/etc" KYR_CACHE="$T/cache" \
    KYR_GOROOT="$T/go" KYR_NODEROOT="$T/node" KYR_SYSTEMD_DIR="$T/systemd" KYR_CADDYFILE="$T/caddy/Caddyfile" \
    KYR_CH_CONFIG_DIR="$T/chconf" KYR_ADMIN_BIN="$T/admin/kyr-admin" KYR_HEALTH_TIMEOUT=1 "$@" bash "$REL" "$c"
}
cur() { readlink "$T/lib/current"; }
prv() { readlink "$T/lib/prev" 2>/dev/null || true; }

# --- build
s1=$(sha)
out=$(run_rel build 2>"$T/err"); rc=$?
check "build: cikis 0, stdout YALNIZ sha (go/npm stdout'u stderr'e)" test "$rc" -eq 0 -a "$out" = "$s1"
check "build: derleme ciktisi stderr'de" grep -q "vite v7 building" "$T/err"
check "build: surum dizini tam" bash -c 'd=$1; [ -x "$d/collector" ] && [ -x "$d/api" ] && [ -f "$d/web/index.html" ] && [ -f "$d/deploy/systemd/kyr-api.service" ] && [ -f "$d/.complete" ] && grep -q "^commit=" "$d/VERSION"' _ "$T/lib/releases/$s1"
check "build: web isaretli" test "$(cat "$T/lib/releases/$s1/web/index.html")" = v1
check "build: gecici derleme dizini silindi" test ! -e "$T/cache/build"
out=$(run_rel build 2>&1 >/dev/null)
check "build: ikinci kez atlanir" grep -q "zaten derlenmiş" <<<"$out"
out=$(run_rel build 2>/dev/null)
check "build (atlanan): stdout yalniz sha" test "$out" = "$s1"
echo "kirli" >> "$R/backend/VERSION_MARK"
run_rel build >/dev/null 2>&1
check "build: yalniz commit edilmis agac derlenir" test "$(cat "$T/lib/releases/$s1/web/index.html")" = v1
git -C "$R" checkout -q -- backend/VERSION_MARK

# --- ilk deploy
: > "$LOG"
run_rel deploy >"$T/out" 2>&1; rc=$?
check "deploy-1: cikis 0" test "$rc" -eq 0
check "deploy-1: current" test "$(cur)" = "releases/$s1"
check "deploy-1: prev yok" test -z "$(prv)"
check "deploy-1: birimler kuruldu" bash -c 'for u in kyr-collector.service kyr-api.service kyr-analyzer.target kyr-agent.service kyr-agent.path kyr-agent-check.service kyr-agent-check.timer; do [ -f "$1/$u" ] || exit 1; done' _ "$T/systemd"
check "deploy-1: ajan birimi KYR_DIR" grep -q "^ExecStart=$R/deploy/host/kyr-agent.sh process$" "$T/systemd/kyr-agent.service"
check "deploy-1: kyr-admin 0750" test "$(stat -c %a "$T/admin/kyr-admin")" = 750
check "deploy-1: clickhouse config.d" test -f "$T/chconf/kyr.xml" -a -f "$T/chconf/backups.xml"
check "deploy-1: Caddyfile off modu" bash -c 'grep -q "^:80 {" "$1" && grep -q "root \* $2/current/web" "$1" && grep -q "reverse_proxy 127.0.0.1:8080" "$1" && ! grep -q "@[A-Z_]*@" "$1"' _ "$T/caddy/Caddyfile" "$T/lib"
check "deploy-1: sira (daemon-reload, collector, api, caddy)" test "$(grep -E 'daemon-reload|restart|reload caddy' "$LOG")" = "systemctl daemon-reload
systemctl restart kyr-collector.service
systemctl restart kyr-api.service
systemctl reload caddy.service"

# --- ikinci deploy (yeni surum)
commit v2; s2=$(sha)
: > "$LOG"
run_rel deploy >"$T/out" 2>&1; rc=$?
check "deploy-2: cikis 0" test "$rc" -eq 0
check "deploy-2: current v2, prev v1" test "$(cur) $(prv)" = "releases/$s2 releases/$s1"
check "deploy-2: birim degismedi, daemon-reload yok" bash -c '! grep -q daemon-reload "$1"' _ "$LOG"

# --- ayni surum yeniden: yeniden baslatma yok
: > "$LOG"
run_rel deploy >"$T/out" 2>&1; rc=$?
check "deploy-ayni: cikis 0, yeniden baslatma yok" bash -c '[ "$2" -eq 0 ] && ! grep -q restart "$1"' _ "$LOG" "$rc"

# --- saglik basarisiz: onceki surume donulur, prev korunur
commit v3; s3=$(sha)
: > "$LOG"
run_rel deploy FAKE_UNHEALTHY=v3 >"$T/out" 2>&1; rc=$?
check "deploy-sagliksiz: cikis 3" test "$rc" -eq 3
check "deploy-sagliksiz: current v2, prev v1" test "$(cur) $(prv)" = "releases/$s2 releases/$s1"
check "deploy-sagliksiz: yeni surum yeniden baslatildi, sonra onceki" test "$(grep -c 'restart kyr-collector' "$LOG")" -eq 2
check "deploy-sagliksiz: mesaj" grep -q "önceki sürüm çalışıyor: $s2" "$T/out"
check "deploy-sagliksiz: derlenen surum duruyor" test -f "$T/lib/releases/$s3/.complete"

# --- api sagliksiz (collector saglikli): yine geri donulur
: > "$LOG"
run_rel deploy FAKE_UNHEALTHY=v3 >"$T/out" 2>&1; rc=$?
check "deploy-sagliksiz-tekrar: cikis 3, current v2" test "$rc $(cur)" = "3 releases/$s2"

# --- derleme basarisiz: hicbir sey degismez, yeniden baslatma yok
commit v4 BREAK
: > "$LOG"
run_rel deploy >"$T/out" 2>&1; rc=$?
check "deploy-derleme-hatasi: cikis 2" test "$rc" -eq 2
check "deploy-derleme-hatasi: current/prev ayni" test "$(cur) $(prv)" = "releases/$s2 releases/$s1"
check "deploy-derleme-hatasi: systemctl cagrilmadi" test ! -s "$LOG"
check "deploy-derleme-hatasi: yarim surum yok" bash -c '! ls "$1"/releases | grep -q "$2"' _ "$T/lib" "$(sha)"

# --- geri alma ve geri donus de sagliksizsa 4
run_rel rollback >"$T/out" 2>&1; rc=$?
check "rollback: cikis 0, current v1, prev v2" test "$rc $(cur) $(prv)" = "0 releases/$s1 releases/$s2"
commit v5; s5=$(sha)
run_rel deploy FAKE_UNHEALTHY="v5 v1" >"$T/out" 2>&1; rc=$?
check "deploy-geri-donus-basarisiz: cikis 4" test "$rc" -eq 4
check "deploy-geri-donus-basarisiz: current onceki surum" test "$(cur)" = "releases/$s1"

# --- budama: current, prev ve en yeni KYR_KEEP_RELEASES dışındakiler silinir
commit v6; s6=$(sha)
run_rel deploy KYR_KEEP_RELEASES=1 >"$T/out" 2>&1; rc=$?
n=$(find "$T/lib/releases" -mindepth 1 -maxdepth 1 -type d | wc -l)
check "budama: current+prev+1 kaldi" test "$rc $n" = "0 3"
check "budama: current/prev duruyor" test -d "$T/lib/releases/$s6" -a -d "$T/lib/releases/$s1"
[ -n "$s5" ] && [ -n "$s3" ] || true

# --- Caddyfile modlari
set_env() { sed -i "s|^$1=.*|$1=$2|" "$T/etc/kyr.env"; }
set_env KYR_TLS_MODE internal; set_env KYR_TLS_DOMAIN 10.1.1.181
out=$(run_rel render-caddy 2>&1); rc=$?
check "caddy internal: tls internal + yonlendirme" bash -c '[ "$2" -eq 0 ] && grep -q "^10.1.1.181 {" <<<"$1" && grep -q "tls internal" <<<"$1" && grep -q "redir https://10.1.1.181{uri}" <<<"$1"' _ "$out" "$rc"
set_env KYR_TLS_MODE acme; set_env KYR_TLS_DOMAIN kyr.test
run_rel render-caddy >/dev/null 2>&1; rc=$?
check "caddy acme e-postasiz: hata" test "$rc" -ne 0
set_env KYR_TLS_EMAIL a@kyr.test
out=$(run_rel render-caddy 2>&1); rc=$?
check "caddy acme: tls e-posta" bash -c '[ "$2" -eq 0 ] && grep -q "^kyr.test {" <<<"$1" && grep -q "tls a@kyr.test" <<<"$1"' _ "$out" "$rc"
set_env KYR_TLS_MODE Internal
run_rel render-caddy >/dev/null 2>&1; rc=$?
check "caddy gecersiz mod: hata" test "$rc" -ne 0
set_env KYR_TLS_MODE off; set_env WEB_PORT 8081
out=$(run_rel render-caddy 2>&1)
check "caddy off: WEB_PORT" grep -q "^:8081 {" <<<"$out"
set_env WEB_PORT '80;x'
run_rel render-caddy >/dev/null 2>&1; rc=$?
check "caddy gecersiz port: hata" test "$rc" -ne 0
# Gecersiz TLS ayariyla dagitim: etkinlestirme basarisiz -> onceki surume donulur
set_env WEB_PORT 80; set_env KYR_TLS_MODE bozuk
commit v7
run_rel deploy >"$T/out" 2>&1; rc=$?
check "deploy gecersiz Caddy ayari: geri donus (3)" test "$rc $(cur)" = "3 releases/$s6"

# --- make update: basarisiz dagitimda depo onceki commit'e doner (ajanin update isiyle ayni)
U="$T/upd"; git clone -q --bare "$R" "$U/origin.git"; git clone -q "$U/origin.git" "$U/w"
cp "$ROOT/Makefile" "$U/w/Makefile"
git -C "$U/w" add Makefile; git -C "$U/w" -c user.email=t@t -c user.name=t commit -qm mk
git -C "$U/w" push -q origin HEAD
uprev=$(git -C "$U/w" rev-parse HEAD)
git clone -q "$U/origin.git" "$U/x"; echo yeni > "$U/x/yeni.txt"; git -C "$U/x" add yeni.txt
git -C "$U/x" -c user.email=t@t -c user.name=t commit -qm yeni; git -C "$U/x" push -q origin HEAD
make -s -C "$U/w" update NEED_ROOT=: RELEASE="bash -c 'exit 3' _" >"$T/out" 2>&1; rc=$?
check "make update basarisiz: hata, HEAD geri" bash -c '[ "$1" -ne 0 ] && [ "$2" = "$3" ] && grep -q "Error 3" "$4"' _ "$rc" "$(git -C "$U/w" rev-parse HEAD)" "$uprev" "$T/out"
check "make update basarisiz: mesaj" grep -q "depo önceki commit'e döndü" "$T/out"
make -s -C "$U/w" update NEED_ROOT=: RELEASE="bash -c 'exit 0' _" >"$T/out" 2>&1; rc=$?
check "make update basarili: yeni commit" test "$rc $(git -C "$U/w" rev-parse HEAD)" = "0 $(git -C "$U/x" rev-parse HEAD)"

check "kyr-release.sh 0755" test "$(git -C "$ROOT" ls-files -s deploy/host/kyr-release.sh | cut -d' ' -f1)" = 100755
check "kyr-admin 0755" test "$(git -C "$ROOT" ls-files -s deploy/host/kyr-admin | cut -d' ' -f1)" = 100755

exit "$fail"
