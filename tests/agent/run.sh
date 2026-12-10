#!/usr/bin/env bash
# kyr-agent.sh test harness: sahte git deposu (bare origin), sahte docker/make/runuser/chown (PATH'te).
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
  printf '#!/usr/bin/env bash\necho conntrack >> "$KYR_FAKE_LOG"\n' > "$T/seed/deploy/host/kyr-conntrack-fix.sh"
  chmod +x "$T/seed/deploy/host/kyr-conntrack-fix.sh"
  echo base > "$T/seed/tracked.txt"
  git -C "$T/seed" add -A; git -C "$T/seed" commit -q -m "ilk commit"
  git -C "$T/seed" push -q origin HEAD:main 2>/dev/null
  git clone -q -b main "$T/origin.git" "$T/repo" 2>/dev/null
  git -C "$T/repo" config user.email t@t; git -C "$T/repo" config user.name t
  A="$T/repo/data/agent"; mkdir -p "$A/requests"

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
d="$2/data/clickhouse/backups"; mkdir -p "$d"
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
  chmod +x "$T/bin/"*
  cat > "$T/agent.env" <<E
KYR_DIR=$T/repo
KYR_BRANCH=main
KYR_GIT_USER=$ME
KYR_API_UID=1000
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
calls_of() { grep -E '^(docker|conntrack)' "$CALLS" || true; }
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
want=$'docker compose build api collector web\ndocker compose up -d --no-deps --force-recreate --wait collector\nconntrack\ndocker compose up -d --no-deps --force-recreate --wait api\ndocker compose up -d --no-deps --force-recreate --wait web'
check "update-ok: cagri sirasi" test "$(calls_of)" = "$want"
check "update-ok: HEAD ilerledi" test "$(head_of)" = "$(git -C "$T/origin.git" rev-parse main)"
check "update-ok: sonuc ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "update-ok: prev/new" pj_eq 's["last_jobs"][0]["prev"]+">"+s["last_jobs"][0]["new"]' "$(git -C "$T/repo" rev-parse --short "$prev")>$(git -C "$T/repo" rev-parse --short HEAD)"
check "update-ok: son denetim behind 0" pj_eq 's["behind"]' 0
check "update-ok: running null" pj_eq 's["running"]' None
check "update-ok: istek sahibi" pj_eq 's["last_jobs"][0]["requested_by"]' admin
check "ownership-unchanged: her git runuser ile" test -s "$T/git.log" -a "$(grep -vc '^1 ' "$T/git.log")" -eq 0
check "ownership-unchanged: runuser cagrildi" grep -q "^runuser -u $ME -- git -C $T/repo" "$CALLS"
check "ownership-unchanged: chown yok" test ! -s "$T/chown.log"
after=$(find "$T/repo" -path "$T/repo/.git" -prune -o -printf '%u %p\n' | grep -v "/data/agent" | sort)
check "ownership-unchanged: depo dosya sahibi ayni" test "$(grep -v '/data/agent' <<<"$before")" = "$after"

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

# --- update-build-fails-resets
setup
push_commit "bozuk surum"
prev=$(head_of)
untracked_before=1; echo u > "$T/repo/u.txt"
jreq $ID1 update
agent process FAKE_FAIL="compose build" >"$T/out" 2>&1
check "update-build-fails-resets: HEAD geri" test "$(head_of)" = "$prev"
check "update-build-fails-resets: mesaj" pj_eq 's["last_jobs"][0]["error"]' "derleme başarısız; önceki sürüme dönüldü"
check "update-build-fails-resets: failed" pj_eq 's["last_jobs"][0]["ok"]' False
check "update-build-fails-resets: up cagrilmadi" test "$(calls_of | grep -c 'up -d')" -eq 0
check "update-build-fails-resets: izlenmeyen dosya duruyor" test -f "$T/repo/u.txt" -a "$untracked_before" -eq 1

# --- update-wait-fails-no-rollback
setup
push_commit "yeni"
jreq $ID1 update
agent process FAKE_FAIL="--wait api" >"$T/out" 2>&1
check "update-wait-fails-no-rollback: HEAD yeni" test "$(head_of)" = "$(git -C "$T/origin.git" rev-parse main)"
check "update-wait-fails-no-rollback: mesaj" pj_eq 's["last_jobs"][0]["error"]' "sağlık beklemesi başarısız: api"
check "update-wait-fails-no-rollback: web denenmedi" test "$(calls_of | grep -c -- '--wait web')" -eq 0
check "update-wait-fails-no-rollback: collector+conntrack yapildi" test "$(calls_of | grep -c -E 'wait collector|conntrack')" -eq 2

# --- unknown-job / bad-json / bad id / ignores-tmp
setup
jreq $ID1 "rm -rf /"
req $ID2 '{bozuk json'
jreq "kotu id" check
printf '{"job":"check"}' > "$A/requests/20261210-150000-aaaaaa.json.tmp"
agent process >"$T/out" 2>&1
check "unknown-job: mesaj" pj_eq '[j["error"] for j in s["last_jobs"] if j["id"]=="'$ID1'"][0]' "bilinmeyen iş"
check "unknown-job: istek silindi" test ! -e "$A/requests/$ID1.json"
check "unknown-job: komut calismadi" test -z "$(calls_of)"
check "bad-json: failed kaydi" pj_eq '[j["ok"] for j in s["last_jobs"] if j["id"]=="'$ID2'"][0]' False
check "bad-json: istek silindi" test ! -e "$A/requests/$ID2.json"
check "bad-id: reddedildi ve silindi" test ! -e "$A/requests/kotu id.json"
check "bad-id: is kaydi yok" pj_eq 'len(s["last_jobs"])' 2
check "ignores-tmp: tmp dokunulmadi" test -e "$A/requests/20261210-150000-aaaaaa.json.tmp"

# --- busy-lock
setup
mkdir -p "$A"
jreq $ID1 check
( exec 9>"$A/.lock"; flock 9; sleep 6 ) & holder=$!
sleep 0.5
agent process >"$T/out" 2>&1; rc=$?
check "busy-lock: cikis 0" test "$rc" -eq 0
check "busy-lock: istek yerinde" test -e "$A/requests/$ID1.json"
check "busy-lock: is calismadi" test ! -e "$A/jobs/$ID1.log"
kill "$holder" 2>/dev/null; wait "$holder" 2>/dev/null
agent process >"$T/out" 2>&1
check "busy-lock: kilit acilinca islenir" test ! -e "$A/requests/$ID1.json"

# --- backup-copies-and-prunes
setup
sed -i 's/^KYR_KEEP_EXPORTS=.*/KYR_KEEP_EXPORTS=2/' "$T/agent.env"
mkdir -p "$A/exports"
for d in 20260101-000000 20260102-000000 20260103-000000; do echo old > "$A/exports/kyr-$d.zip"; done
jreq $ID1 backup
agent process >"$T/out" 2>&1
check "backup: make KEEP ile cagrildi" grep -q -- "^make -C $T/repo backup KEEP=2$" "$CALLS"
check "backup: 2 kopya kaldi" test "$(find "$A/exports" -name 'kyr-*.zip' | wc -l)" -eq 2
check "backup: eskiler silindi" test ! -e "$A/exports/kyr-20260101-000000.zip" -a ! -e "$A/exports/kyr-20260102-000000.zip"
newest=$(find "$A/exports" -name 'kyr-*.zip' | sort | tail -1)
check "backup: yeni zip kopyalandi" test "$(cat "$newest")" = zip
check "backup: mod 0644" test "$(stat -c %a "$newest")" = 644
check "backup: is ok" pj_eq 's["last_jobs"][0]["ok"]' True
check "backup: docker cagrilmadi" test -z "$(calls_of)"

# --- backup basarisiz
setup
jreq $ID1 backup
agent process FAKE_MAKE_FAIL=1 >"$T/out" 2>&1
check "backup-fails: failed" pj_eq 's["last_jobs"][0]["ok"]' False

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
check "non-regular: dizin duruyor" test -d "$A/requests/$ID1.json"
check "non-regular: uyari bir kez" test "$(grep -c "atlandı: $ID1.json" "$T/out")" -eq 1

# --- requests-created-chown-api-uid
setup
rmdir "$A/requests"
agent check-timer >"$T/out" 2>&1
check "requests-chown: yalniz requests chown" test "$(cat "$T/chown.log")" = "chown 1000 $A/requests"

exit "$fail"
