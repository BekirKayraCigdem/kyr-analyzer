#!/usr/bin/env bash
# kyr-agent.sh test harness: sahte git deposu (bare origin), sahte make/runuser/chown (PATH'te) ve
# depodaki sahte deploy/host/kyr-release.sh (derleme/dağıtım; çıkış kodu FAKE_RELEASE_RC).
# Root/sudo gerektirmez. Kullanim: bash tests/agent/run.sh   (shellcheck icin: --shellcheck)
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
AGENT="$ROOT/deploy/host/kyr-agent.sh"

if [ "${1:-}" = "--shellcheck" ]; then
  exec docker run --rm -v "$ROOT":/m -w /m koalaman/shellcheck:stable deploy/host/kyr-agent.sh tests/agent/run.sh
fi

fail=0
ok()    { echo "ok   - $1"; }
bad()   { echo "FAIL - $1"; fail=1; }
check() { local name=$1; shift; if "$@"; then ok "$name"; else bad "$name"; fi; }

REAL_GIT=$(command -v git)
REAL_MAKE=$(command -v make)
ME=$(id -un)
TMPS=()
# shellcheck disable=SC2329  # trap ile cagrilir
cleanup() { local d; for d in "${TMPS[@]}"; do rm -rf "$d"; done; }
trap cleanup EXIT

# setup: $T altinda origin.git, repo (KYR_DIR), seed (itici klon), bin/ (sahteler), agent.env
setup() {
  T=$(mktemp -d); TMPS+=("$T")
  export T
  mkdir -p "$T/bin"
  CALLS="$T/calls.log"; : > "$CALLS"
  : > "$T/git.log"; : > "$T/chown.log"
  git init -q --bare -b main "$T/origin.git"
  git clone -q "$T/origin.git" "$T/seed" 2>/dev/null
  git -C "$T/seed" config user.email t@t; git -C "$T/seed" config user.name t
  mkdir -p "$T/seed/deploy/host"
  # shellcheck disable=SC2016
  printf '#!/usr/bin/env bash\necho "release $* KYR_DIR=$KYR_DIR" >> "$KYR_FAKE_LOG"\nexit "${FAKE_RELEASE_RC:-0}"\n' > "$T/seed/deploy/host/kyr-release.sh"
  chmod +x "$T/seed/deploy/host/kyr-release.sh"
  echo base > "$T/seed/tracked.txt"
  git -C "$T/seed" add -A; git -C "$T/seed" commit -q -m "ilk commit"
  git -C "$T/seed" push -q origin HEAD:main 2>/dev/null
  git clone -q -b main "$T/origin.git" "$T/repo" 2>/dev/null
  git -C "$T/repo" config user.email t@t; git -C "$T/repo" config user.name t
  A="$T/data/agent"; mkdir -p "$A/requests"

  cat > "$T/bin/docker" <<'F'
#!/usr/bin/env bash
echo "docker $*" >> "$KYR_FAKE_LOG"
case "$*" in *"${FAKE_FAIL:-@@nomatch@@}"*) echo "sahte docker hatasi" >&2; exit 1 ;; esac
exit 0
F
  cat > "$T/bin/make" <<'F'
#!/usr/bin/env bash
echo "make $*" >> "$KYR_FAKE_LOG"
[ -z "${FAKE_MAKE_FAIL:-}" ] || exit 1
[ "$3" != "archive-prune" ] || exit 0
d=""; for a in "$@"; do case "$a" in CH_BACKUPS=*) d=${a#CH_BACKUPS=} ;; esac; done
[ -n "$d" ] || { echo "CH_BACKUPS verilmedi" >&2; exit 2; }
mkdir -p "$d"
echo zip > "$d/kyr-$(date +%Y%m%d-%H%M%S).zip"
F
  cat > "$T/bin/runuser" <<'F'
#!/usr/bin/env bash
echo "runuser $*" >> "$KYR_FAKE_LOG"
[ "$1" = "-u" ] && [ "$3" = "--" ] || { echo "runuser: beklenmeyen argumanlar" >&2; exit 2; }
shift 3
KYR_VIA_RUNUSER=1 exec "$@"
F
  cat > "$T/bin/git" <<F
#!/usr/bin/env bash
echo "\${KYR_VIA_RUNUSER:-direct} \$*" >> "$T/git.log"
exec "$REAL_GIT" "\$@"
F
  cat > "$T/bin/chown" <<F
#!/usr/bin/env bash
echo "chown \$*" >> "$T/chown.log"
F
  cat > "$T/bin/chgrp" <<F
#!/usr/bin/env bash
echo "chgrp \$*" >> "$T/chown.log"
F
  cat > "$T/bin/timeout" <<F
#!/usr/bin/env bash
echo "timeout \$*" >> "\$KYR_FAKE_LOG"
exec "$(command -v timeout)" "\$@"
F
  cat > "$T/bin/ln" <<F
#!/usr/bin/env bash
echo "ln \$*" >> "\$KYR_FAKE_LOG"
[ -z "\${FAKE_LN_FAIL:-}" ] || { echo "ln: sahte hata" >&2; exit 1; }
exec "$(command -v ln)" "\$@"
F
  cat > "$T/bin/df" <<F
#!/usr/bin/env bash
if [ -n "\${FAKE_DF_AVAIL:-}" ]; then printf 'Avail\\n%s\\n' "\$FAKE_DF_AVAIL"; exit 0; fi
exec "$(command -v df)" "\$@"
F
  chmod +x "$T/bin/"*
  cat > "$T/agent.env" <<E
KYR_DIR=$T/repo
KYR_BRANCH=main
KYR_GIT_USER=$ME
KYR_DATA_DIR=$T/data
KYR_SERVICE_USER=kyr
KYR_CH_BACKUPS=$T/chbackups
KYR_KEEP_JOBS=20
KYR_KEEP_EXPORTS=7
E
}

# push_commit <ad>: origin'e yeni commit iter
push_commit() {
  echo "$1" >> "$T/seed/tracked.txt"
  git -C "$T/seed" commit -q -am "$1"
  git -C "$T/seed" push -q origin HEAD:main 2>/dev/null
}

# req <id> <json>
req() { printf '%s' "$2" > "$A/requests/$1.json"; }
jreq() { req "$1" "{\"job\":\"$2\",\"requested_by\":\"admin\",\"at\":\"2026-12-10T14:00:00Z\"}"; }

agent() { # agent <mod> [ek ortam atamalari ...]
  local mode=$1; shift
  env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$@" "$AGENT" "$mode"
}

# pj <ifade>: status.json'dan python ifadesi (s degiskeni) yazdirir
# shellcheck disable=SC2329  # check ile dolayli cagrilir
pj() { python3 -I -c 'import json,sys; s=json.load(open(sys.argv[1])); print(eval(sys.argv[2]))' "$A/status.json" "$1"; }
# shellcheck disable=SC2329
pj_eq() { [ "$(pj "$1")" = "$2" ]; }
calls_of() { grep -E '^(docker|release)' "$CALLS" || true; }
head_of() { git -C "$T/repo" rev-parse HEAD; }

ID1=20261210-140000-ab12cd
ID2=20261210-140100-ab12ce

# --- check-behind-2
setup
push_commit "degisiklik bir"; push_commit "degisiklik iki"
jreq $ID1 check
agent process >"$T/out" 2>&1; rc=$?
check "check-behind-2: cikis 0" test "$rc" -eq 0
check "check-behind-2: behind=2" pj_eq 's["behind"]' 2
check "check-behind-2: commits 2" pj_eq 'len(s["commits"])' 2
check "check-behind-2: commit basligi" pj_eq 's["commits"][0]["subject"]' "degisiklik iki"
check "check-behind-2: current hash" pj_eq 's["current"]["hash"]' "$(git -C "$T/repo" rev-parse --short HEAD)"
check "check-behind-2: remote hash" pj_eq 's["remote"]["hash"]' "$(git -C "$T/seed" rev-parse --short HEAD)"
check "check-behind-2: last_check ok" pj_eq 's["last_check"]["ok"]' True
check "check-behind-2: is kaydi" pj_eq 's["last_jobs"][0]["job"]+":"+str(s["last_jobs"][0]["ok"])+":"+s["last_jobs"][0]["id"]' "check:True:$ID1"
check "check-behind-2: istek silindi" test ! -e "$A/requests/$ID1.json"
check "check-behind-2: gunluk var" test -s "$A/jobs/$ID1.log"
check "check-behind-2: status.json 0644" test "$(stat -c %a "$A/status.json")" = 644

# --- update-ok + ownership-unchanged
setup
before=$(find "$T/repo" -path "$T/repo/.git" -prune -o -printf '%u %p\n' | sort)
push_commit "yeni ozellik"
prev=$(head_of)
jreq $ID1 update
agent process >"$T/out" 2>&1
check "update-ok: yalniz kyr-release.sh deploy (docker yok)" test "$(calls_of)" = "release deploy KYR_DIR=$T/repo"
check "update-ok: HEAD ilerledi" test "$(head_of)" = "$(git -C "$T/origin.git" rev-parse main)"
check "update-ok: sonuc ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "update-ok: prev/new" pj_eq 's["last_jobs"][0]["prev"]+">"+s["last_jobs"][0]["new"]' "$(git -C "$T/repo" rev-parse --short "$prev")>$(git -C "$T/repo" rev-parse --short HEAD)"
check "update-ok: son denetim behind 0" pj_eq 's["behind"]' 0
check "update-ok: running null" pj_eq 's["running"]' None
check "update-ok: istek sahibi" pj_eq 's["last_jobs"][0]["requested_by"]' admin
check "update-ok: docker cagrilmadi" bash -c '! grep -q "^docker" "$1"' _ "$CALLS"
check "update-ok: git fetch/pull timeout ile" test "$(grep -cE '^timeout .* git -C .* (fetch|pull) ' "$CALLS")" -ge 3
check "ownership-unchanged: her git runuser ile" test -s "$T/git.log" -a "$(grep -vc '^1 ' "$T/git.log")" -eq 0
check "ownership-unchanged: runuser cagrildi" grep -q "^runuser -u $ME -- git -C $T/repo" "$CALLS"
check "ownership-unchanged: yalniz ajan dizinleri" test "$(cat "$T/chown.log")" = "chown kyr: $T/data/alerts
chown root:root $A $A/jobs
chown root:kyr $A/exports"
after=$(find "$T/repo" -path "$T/repo/.git" -prune -o -printf '%u %p\n' | sort)
check "ownership-unchanged: depo dosya sahibi ayni" test "$before" = "$after"

# --- update-dirty-refused
setup
push_commit "x"
echo kirli >> "$T/repo/tracked.txt"
prev=$(head_of)
jreq $ID1 update
agent process >"$T/out" 2>&1
check "update-dirty-refused: failed" pj_eq 's["last_jobs"][0]["ok"]' False
check "update-dirty-refused: mesaj" pj_eq 's["last_jobs"][0]["error"]' "çalışma ağacında kaydedilmemiş değişiklik var"
check "update-dirty-refused: docker yok" test -z "$(calls_of)"
check "update-dirty-refused: HEAD ayni" test "$(head_of)" = "$prev"

# --- update-untracked-allowed
setup
push_commit "x"
echo yeni > "$T/repo/izlenmeyen.txt"
jreq $ID1 update
agent process >"$T/out" 2>&1
check "update-untracked-allowed: ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "update-untracked-allowed: dosya duruyor" test -f "$T/repo/izlenmeyen.txt"

# --- update-not-ff-refused
setup
push_commit "uzak"
echo yerel > "$T/repo/yerel.txt"; git -C "$T/repo" add yerel.txt; git -C "$T/repo" commit -q -m yerel
jreq $ID1 update
agent process >"$T/out" 2>&1
check "update-not-ff-refused: mesaj" pj_eq 's["last_jobs"][0]["error"]' "dal ileri sarılamıyor"
check "update-not-ff-refused: docker yok" test -z "$(calls_of)"

# --- update-build-fails-resets: kyr-release.sh 2 (derleme) -> HEAD geri, calisan surum degismedi
setup
push_commit "bozuk surum"
prev=$(head_of)
untracked_before=1; echo u > "$T/repo/u.txt"
jreq $ID1 update
agent process FAKE_RELEASE_RC=2 >"$T/out" 2>&1
check "update-build-fails-resets: HEAD geri" test "$(head_of)" = "$prev"
check "update-build-fails-resets: mesaj" pj_eq 's["last_jobs"][0]["error"]' "derleme başarısız; önceki sürüm çalışmaya devam ediyor"
check "update-build-fails-resets: failed" pj_eq 's["last_jobs"][0]["ok"]' False
check "update-build-fails-resets: new = prev" pj_eq 's["last_jobs"][0]["new"]' "$(git -C "$T/repo" rev-parse --short "$prev")"
check "update-build-fails-resets: izlenmeyen dosya duruyor" test -f "$T/repo/u.txt" -a "$untracked_before" -eq 1

# --- update-health-fails-rolls-back: kyr-release.sh 3 (saglik; onceki surume donuldu) -> HEAD geri
setup
push_commit "sagliksiz surum"
prev=$(head_of)
jreq $ID1 update
agent process FAKE_RELEASE_RC=3 >"$T/out" 2>&1
check "update-health-fails: HEAD geri" test "$(head_of)" = "$prev"
check "update-health-fails: mesaj" pj_eq 's["last_jobs"][0]["error"]' "sağlık denetimi başarısız; önceki sürüme dönüldü"
check "update-health-fails: tek deploy cagrisi" test "$(calls_of)" = "release deploy KYR_DIR=$T/repo"

# --- update-rollback-fails: kyr-release.sh 4 -> elle mudahale mesaji
setup
push_commit "x"
jreq $ID1 update
agent process FAKE_RELEASE_RC=4 >"$T/out" 2>&1
check "update-rollback-fails: mesaj" pj_eq 's["last_jobs"][0]["error"].startswith("dağıtım ve geri dönüş başarısız")' True

# --- unknown-job / bad-json / bad id / ignores-tmp
setup
jreq $ID1 "rm -rf /"
req $ID2 '{bozuk json'
jreq "kotu id" check
agent process >"$T/out" 2>&1
check "unknown-job: mesaj" pj_eq '[j["error"] for j in s["last_jobs"] if j["id"]=="'$ID1'"][0]' "bilinmeyen iş"
check "unknown-job: istek silindi" test ! -e "$A/requests/$ID1.json"
check "unknown-job: komut calismadi" test -z "$(calls_of)"
check "bad-json: failed kaydi" pj_eq '[j["ok"] for j in s["last_jobs"] if j["id"]=="'$ID2'"][0]' False
check "bad-json: istek silindi" test ! -e "$A/requests/$ID2.json"
check "bad-id: reddedildi ve silindi" test ! -e "$A/requests/kotu id.json"
check "bad-id: is kaydi yok" pj_eq 'len(s["last_jobs"])' 2

# --- stale-tmp-deleted: 120 sn'den eski .tmp silinir, servis donmez
setup
printf '{"job":"check"}' > "$A/requests/20261210-150000-aaaaaa.json.tmp"
touch -d '-5 minutes' "$A/requests/20261210-150000-aaaaaa.json.tmp"
start=$SECONDS
timeout 20 env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$AGENT" process >"$T/out" 2>&1; rc=$?
check "stale-tmp: cikis 0" test "$rc" -eq 0
check "stale-tmp: hizli" test $((SECONDS - start)) -lt 10
check "stale-tmp: silindi" test ! -e "$A/requests/20261210-150000-aaaaaa.json.tmp"
check "stale-tmp: requests bos" test -z "$(ls -A "$A/requests")"

# --- fresh-tmp-waited: taze .tmp silinmez; API yeniden adlandirinca islenir
setup
printf '{"job":"check","requested_by":"admin"}' > "$A/requests/$ID1.json.tmp"
start=$SECONDS
( timeout 30 env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$AGENT" process >"$T/out" 2>&1; echo $? > "$T/rc" ) & runner=$!
sleep 2
mv "$A/requests/$ID1.json.tmp" "$A/requests/$ID1.json"; mvrc=$?
wait "$runner"
check "fresh-tmp: taze tmp silinmedi" test "$mvrc" -eq 0
check "fresh-tmp: cikis 0" test "$(cat "$T/rc")" -eq 0
check "fresh-tmp: istek islendi" pj_eq 's["last_jobs"][0]["id"]+":"+str(s["last_jobs"][0]["ok"])' "$ID1:True"
check "fresh-tmp: requests bos" test -z "$(ls -A "$A/requests")"
check "fresh-tmp: sinirli sure" test $((SECONDS - start)) -lt 20

# --- held-lock: process kilidi bekler (cikip path birimini dongüye sokmaz); check-timer beklemez
setup
mkdir -p "$A"
jreq $ID1 check
( exec 9>"$A/.lock"; flock 9; sleep 3 ) & holder=$!
sleep 0.5
start=$SECONDS
agent check-timer >"$T/out" 2>&1; rc=$?
check "held-lock: check-timer hemen cikar" test "$rc" -eq 0 -a $((SECONDS - start)) -lt 2
check "held-lock: check-timer istegi islemez" test -e "$A/requests/$ID1.json"
timeout 30 env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$AGENT" process >"$T/out" 2>&1; rc=$?
wait "$holder" 2>/dev/null
check "held-lock: process cikis 0" test "$rc" -eq 0
check "held-lock: kilidi bekledi" test $((SECONDS - start)) -ge 2
check "held-lock: istek islendi" test ! -e "$A/requests/$ID1.json"
check "held-lock: is kaydi" pj_eq 's["last_jobs"][0]["id"]+":"+str(s["last_jobs"][0]["ok"])' "$ID1:True"

# --- backup-copies-and-prunes
setup
sed -i 's/^KYR_KEEP_EXPORTS=.*/KYR_KEEP_EXPORTS=2/' "$T/agent.env"
mkdir -p "$A/exports"
for d in 20260101-000000 20260102-000000 20260103-000000; do echo old > "$A/exports/kyr-$d.zip"; done
jreq $ID1 backup
agent process >"$T/out" 2>&1
check "backup: make KEEP ve CH_BACKUPS ile cagrildi" grep -q -- "^make -C $T/repo backup KEEP=2 CH_BACKUPS=$T/chbackups$" "$CALLS"
check "backup: 2 kopya kaldi" test "$(find "$A/exports" -name 'kyr-*.zip' | wc -l)" -eq 2
check "backup: eskiler silindi" test ! -e "$A/exports/kyr-20260101-000000.zip" -a ! -e "$A/exports/kyr-20260102-000000.zip"
newest=$(find "$A/exports" -name 'kyr-*.zip' | sort | tail -1)
check "backup: yeni zip kopyalandi" test "$(cat "$newest")" = zip
check "backup: mod 0640 (herkese acik degil)" test "$(stat -c %a "$newest")" = 640
check "backup: grup servis kullanicisi" grep -q "^chgrp kyr $A/exports/kyr-.*\.zip\.tmp$" "$T/chown.log"
check "backup: exports 0750" test "$(stat -c %a "$A/exports")" = 750
check "backup: is ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "backup: docker cagrilmadi" test -z "$(calls_of)"
src=$(find "$T/chbackups" -name 'kyr-*.zip' | sort | tail -1)
check "backup: sabit bag (ayni inode, kopya yok)" test "$(stat -c %i "$newest")" = "$(stat -c %i "$src")"

# --- backup-copy-fallback: ln basarisiz, yer yeterli -> kopya
setup
jreq $ID1 backup
agent process FAKE_LN_FAIL=1 FAKE_DF_AVAIL=$((5 * 1024 * 1024 * 1024)) >"$T/out" 2>&1
newest=$(find "$A/exports" -name 'kyr-*.zip' | sort | tail -1)
src=$(find "$T/chbackups" -name 'kyr-*.zip' | sort | tail -1)
check "backup-fallback: is ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "backup-fallback: kopya var" test -n "$newest" -a "$(cat "$newest" 2>/dev/null)" = zip
check "backup-fallback: ayri inode" test "$(stat -c %i "$newest")" != "$(stat -c %i "$src")"
check "backup-fallback: mod 0640" test "$(stat -c %a "$newest")" = 640

# --- backup-no-space: ln basarisiz, bos yer < zip + 1 GiB -> is basarisiz, kopya yok
setup
jreq $ID1 backup
agent process FAKE_LN_FAIL=1 FAKE_DF_AVAIL=$((512 * 1024 * 1024)) >"$T/out" 2>&1
check "backup-no-space: failed" pj_eq 's["last_jobs"][0]["ok"]' False
check "backup-no-space: Turkce hata" pj_eq 's["last_jobs"][0]["error"].startswith("yedek kopyası için boş disk yetersiz")' True
check "backup-no-space: exports bos" test -z "$(find "$A/exports" -name 'kyr-*' 2>/dev/null)"

# --- backup basarisiz
setup
jreq $ID1 backup
agent process FAKE_MAKE_FAIL=1 >"$T/out" 2>&1
check "backup-fails: failed" pj_eq 's["last_jobs"][0]["ok"]' False

# --- archive-prune: kabul edilir, make archive-prune calisir
setup
jreq $ID1 archive-prune
agent process >"$T/out" 2>&1; rc=$?
check "archive-prune: cikis 0" test "$rc" -eq 0
check "archive-prune: make archive-prune cagrildi" grep -q -- "^make -C $T/repo archive-prune CH_BACKUPS=$T/chbackups$" "$CALLS"
check "archive-prune: is ok" pj_eq 's["last_jobs"][0]["job"]+":"+str(s["last_jobs"][0]["ok"])' "archive-prune:True"
check "archive-prune: istek silindi" test ! -e "$A/requests/$ID1.json"
check "archive-prune: docker/yedek yok" test -z "$(calls_of)" -a -z "$(find "$A/exports" -name 'kyr-*' 2>/dev/null)"

# --- archive-prune basarisiz: is basarisiz kaydedilir
setup
jreq $ID1 archive-prune
agent process FAKE_MAKE_FAIL=1 >"$T/out" 2>&1
check "archive-prune-fails: failed" pj_eq 's["last_jobs"][0]["ok"]' False
check "archive-prune-fails: hata" pj_eq 's["last_jobs"][0]["error"]' "arşiv dosyaları silinemedi"

# --- gecersiz isler (arguman/kimlik enjeksiyonu dahil) reddedilir, make calismaz
setup
req $ID1 '{"job":"archive-prune 20261201","requested_by":"admin"}'
req $ID2 '{"job":"archive-prune;id","requested_by":"admin"}'
agent process >"$T/out" 2>&1
check "archive-prune-invalid: ikisi de reddedildi" pj_eq 'str([j["ok"] for j in s["last_jobs"]])' "[False, False]"
check "archive-prune-invalid: bilinmeyen is" pj_eq 'str({j["error"] for j in s["last_jobs"]})' "{'bilinmeyen iş'}"
check "archive-prune-invalid: make cagrilmadi" test ! -s "$CALLS"

# --- Makefile archive-prune hedefi: yalniz ^[0-9]{8}$ kimlikleri, yalniz archive/logs-<id>.zip, symlink izlenmez
setup
mp="$T/mk"; bd="$T/chb"; mkdir -p "$bd/archive" "$mp"
cp "$ROOT/Makefile" "$mp/Makefile"
cat > "$T/fakech" <<'F'
#!/usr/bin/env bash
# clickhouse-client -q <sql>: SELECT icin silinmis kimlikleri basar; INSERT'i kaydeder
case "$*" in
  *SELECT*) printf '%s\n' 20261201 20261202 ../etc 2026120 20261203 20261204 20261299x ;;
  *INSERT*) echo "$*" >> "$KYR_FAKE_LOG" ;;
esac
F
chmod +x "$T/fakech"
mkargs=(CH_CLI="$T/fakech" CH_BACKUPS="$bd" KYR_ENV=/dev/null)
for f in 20261201 20261202 20261205; do echo z > "$bd/archive/logs-$f.zip"; done  # 20261205 silinmis degil
echo secret > "$T/outside.zip"; ln -s "$T/outside.zip" "$bd/archive/logs-20261203.zip"
echo keep > "$bd/kyr-20261201-000000.zip"; echo keep > "$bd/archive/other.zip"
KYR_FAKE_LOG="$CALLS" "$REAL_MAKE" -C "$mp" archive-prune "${mkargs[@]}" >"$T/out" 2>&1; rc=$?
check "make archive-prune: symlink nedeniyle basarisiz cikis" test "$rc" -ne 0
check "make archive-prune: silinmis kimlikler kalkti" test ! -e "$bd/archive/logs-20261201.zip" -a ! -e "$bd/archive/logs-20261202.zip"
check "make archive-prune: silinmemis arsiv durdu" test -f "$bd/archive/logs-20261205.zip"
check "make archive-prune: symlink izlenmedi, hedef durdu" test -L "$bd/archive/logs-20261203.zip" -a "$(cat "$T/outside.zip")" = secret
check "make archive-prune: yedek ve baska dosyalar durdu" test -f "$bd/kyr-20261201-000000.zip" -a -f "$bd/archive/other.zip"
check "make archive-prune: kyr.archives deleted=2 isaretlendi" grep -q "INSERT INTO kyr.archives (partition, created_at, bytes, deleted) VALUES ('20261201', now64(3), 0, 2)" "$CALLS"
check "make archive-prune: gecersiz kimlik uyarisi" grep -q "geçersiz kimlik atlandı: ../etc" "$T/out"
KYR_FAKE_LOG="$CALLS" "$REAL_MAKE" -C "$mp" archive-prune "${mkargs[@]}" >"$T/out" 2>&1
check "make archive-prune: tekrar calisma idempotent (yalniz symlink hatasi)" test ! -e "$bd/archive/logs-20261201.zip" -a -f "$bd/archive/logs-20261205.zip"
rm -rf "$bd/archive" 2>/dev/null; true
KYR_FAKE_LOG="$CALLS" "$REAL_MAKE" -C "$mp" archive-prune "${mkargs[@]}" >"$T/out" 2>&1
check "make archive-prune: dizin yoksa basarili" test $? -eq 0

# --- check-timer
setup
agent check-timer >"$T/out" 2>&1; rc=$?
check "check-timer: cikis 0" test "$rc" -eq 0
check "check-timer: heartbeat" pj_eq 'bool(s["agent_heartbeat"])' True
check "check-timer: last_check ok" pj_eq 's["last_check"]["ok"]' True
check "check-timer: last_jobs bos" pj_eq 'len(s["last_jobs"])' 0

# --- status-json-valid
setup
push_commit a
jreq $ID1 check
agent process >"$T/out" 2>&1
check "status-json-valid: anahtarlar" python3 -I - "$A/status.json" <<'PY'
import json, sys
s = json.load(open(sys.argv[1]))
want = {"agent_version","agent_heartbeat","current","remote","behind","commits","last_check","running","last_jobs"}
assert set(s) == want, set(s) ^ want
assert set(s["current"]) == {"hash","date","subject"}
assert set(s["remote"]) == {"hash","date","subject"}
assert set(s["last_check"]) == {"at","ok","error"}
assert set(s["commits"][0]) == {"hash","date","subject"}
assert set(s["last_jobs"][0]) == {"id","job","ok","started","finished","requested_by","prev","new","error"}
assert s["current"]["date"].endswith("Z") and s["last_check"]["at"].endswith("Z")
assert s["agent_heartbeat"].endswith("Z")
PY

# --- jobs-pruned-to-20
setup
for i in $(seq 0 24); do jreq "$(printf '20261210-%06d-abcdef' $((140000 + i)))" check; done
agent process >"$T/out" 2>&1
check "jobs-pruned-to-20: 20 gunluk" test "$(find "$A/jobs" -name '*.log' | wc -l)" -eq 20
check "jobs-pruned-to-20: last_jobs 20" pj_eq 'len(s["last_jobs"])' 20
check "jobs-pruned-to-20: en yeni basta" pj_eq 's["last_jobs"][0]["id"]' 20261210-140024-abcdef
check "jobs-pruned-to-20: en eski gunluk silindi" test ! -e "$A/jobs/20261210-140000-abcdef.log"

# --- git-mode-755 (ajan dogrudan calistirilir: agent() artik "$AGENT" ile)
check "git-mode-755: kyr-agent.sh" test "$(git -C "$ROOT" ls-files -s deploy/host/kyr-agent.sh | cut -d' ' -f1)" = 100755

# --- stale-running-cleared
setup
mkdir -p "$A"
cat > "$A/status.json" <<J
{"agent_version":1,"agent_heartbeat":null,"current":{"hash":"","date":null,"subject":""},"remote":{"hash":"","date":null,"subject":""},"behind":0,"commits":[],"last_check":{"at":null,"ok":false,"error":""},"running":{"job":"update","id":"$ID1","started":"2026-12-10T14:00:00Z","requested_by":"admin"},"last_jobs":[]}
J
agent check-timer >"$T/out" 2>&1
check "stale-running: running null" pj_eq 's["running"]' None
check "stale-running: yarida kalan is failed" pj_eq 's["last_jobs"][0]["id"]+":"+str(s["last_jobs"][0]["ok"])+":"+s["last_jobs"][0]["error"]' "$ID1:False:ajan yeniden başlatıldı; iş yarıda kaldı"

# --- non-regular-entries-no-spin
setup
mkdir "$A/requests/$ID1.json"
mkfifo "$A/requests/$ID2.json"
jreq 20261210-140200-aaaaaa check
start=$SECONDS
timeout 20 env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$AGENT" process >"$T/out" 2>&1; rc=$?
check "non-regular: bitti (timeout yok)" test "$rc" -eq 0
check "non-regular: hizli" test $((SECONDS - start)) -lt 10
check "non-regular: gecerli istek islendi" pj_eq 's["last_jobs"][0]["id"]' 20261210-140200-aaaaaa
check "non-regular: dizin kaldirildi" test ! -e "$A/requests/$ID1.json"
check "non-regular: fifo kaldirildi" test ! -e "$A/requests/$ID2.json"
check "non-regular: requests bos" test -z "$(ls -A "$A/requests")"

# --- invalid-names-removed: .json olmayan duzenli dosya, gizli dosya ve symlink requests/'te kalmaz
setup
echo x > "$A/requests/notlar.txt"
echo x > "$A/requests/.gizli"
ln -s /etc/passwd "$A/requests/$ID1.json"
timeout 20 env PATH="$T/bin:$PATH" KYR_AGENT_ENV="$T/agent.env" KYR_FAKE_LOG="$CALLS" "$AGENT" process >"$T/out" 2>&1; rc=$?
check "invalid-names: cikis 0" test "$rc" -eq 0
check "invalid-names: requests bos" test -z "$(ls -A "$A/requests")"

# --- alerts-dir-owned-by-api-uid
setup
agent check-timer >"$T/out" 2>&1
check "alerts-dir: alerts olusturuldu 0700" test "$(stat -c %a "$T/data/alerts")" = "700"
check "alerts-dir: servis kullanicisina verildi" grep -q "^chown kyr: $T/data/alerts\$" "$T/chown.log"

# --- requests-created-chown-api-uid
setup
rmdir "$A/requests"
agent check-timer >"$T/out" 2>&1
check "requests-chown: requests servis kullanicisina, ajan dizinleri root'a" test "$(cat "$T/chown.log")" = "chown kyr: $A/requests
chown kyr: $T/data/alerts
chown root:root $A $A/jobs
chown root:kyr $A/exports"

# --- status-tmp-symlink: status.json.tmp symlink'i izlenmez (hedef dosya degismez)
setup
mkdir -p "$A"
echo hedef > "$T/hedef.txt"; chmod 0600 "$T/hedef.txt"
ln -s "$T/hedef.txt" "$A/status.json.tmp"
agent check-timer >"$T/out" 2>&1
check "status-tmp-symlink: hedef degismedi" test "$(cat "$T/hedef.txt")" = hedef -a "$(stat -c %a "$T/hedef.txt")" = 600
check "status-tmp-symlink: status yazildi" pj_eq 'bool(s["agent_heartbeat"])' True

# --- lock-symlink: .lock symlink'i izlenmez
setup
mkdir -p "$A"
echo hedef > "$T/hedef2.txt"
ln -s "$T/hedef2.txt" "$A/.lock"
agent check-timer >"$T/out" 2>&1
check "lock-symlink: hedef kesilmedi" test "$(cat "$T/hedef2.txt")" = hedef

# --- systemd: baslatma siniri kapali (path birimi start-limit-hit'e dusmez)
check "units: servis StartLimitIntervalSec=0" grep -q '^StartLimitIntervalSec=0' "$ROOT/deploy/host/kyr-agent.service"
check "units: path StartLimitIntervalSec=0" grep -q '^StartLimitIntervalSec=0' "$ROOT/deploy/host/kyr-agent.path"

exit "$fail"
