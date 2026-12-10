#!/usr/bin/env bash
# kyr-analyzer host ajanı: panelden gelen güncelleme/denetim/yedek isteklerini çalıştırır.
#
# Kullanım: kyr-agent.sh process        (kyr-agent.path tetikler; requests/*.json işler)
#           kyr-agent.sh check-timer    (kyr-agent-check.timer tetikler; denetim + kalp atışı)
#
# Yapılandırma: ${KYR_AGENT_ENV:-/etc/kyr-analyzer/agent.env}
#   KYR_DIR, KYR_BRANCH=main, KYR_GIT_USER (depo sahibi), KYR_API_UID=1000,
#   KYR_KEEP_JOBS=20, KYR_KEEP_EXPORTS=7
#
# Ajan root çalışır. Yalnızca git komutları depo sahibiyle (runuser) çalışır; docker/make root'tur.
# Sabit iş listesi dışında hiçbir şey çalıştırılmaz. Ajanın yazdığı dosyalar 0644, dizinler 0755'tir.
set -uo pipefail
umask 022

AGENT_VERSION=1
ENV_FILE="${KYR_AGENT_ENV:-/etc/kyr-analyzer/agent.env}"
ID_RE='^[0-9]{8}-[0-9]{6}-[a-z0-9]{6}$'

now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
say() { printf '[%s] %s\n' "$(now)" "$*"; }
die() { printf 'kyr-agent: %s\n' "$*" >&2; exit 1; }

load_config() {
  [ -r "$ENV_FILE" ] || die "$ENV_FILE okunamadı"
  # shellcheck disable=SC1090
  . "$ENV_FILE"
  KYR_BRANCH=${KYR_BRANCH:-main}
  KYR_API_UID=${KYR_API_UID:-1000}
  KYR_KEEP_JOBS=${KYR_KEEP_JOBS:-20}
  KYR_KEEP_EXPORTS=${KYR_KEEP_EXPORTS:-7}
  [ -n "${KYR_DIR:-}" ] && [ -d "$KYR_DIR" ] || die "KYR_DIR geçersiz: '${KYR_DIR:-}'"
  [ -n "${KYR_GIT_USER:-}" ] || die "KYR_GIT_USER boş"
  [[ "$KYR_BRANCH" =~ ^[A-Za-z0-9._/-]+$ ]] || die "KYR_BRANCH geçersiz"
  [[ "$KYR_KEEP_JOBS" =~ ^[1-9][0-9]*$ ]] || die "KYR_KEEP_JOBS pozitif tam sayı olmalı"
  [[ "$KYR_KEEP_EXPORTS" =~ ^[1-9][0-9]*$ ]] || die "KYR_KEEP_EXPORTS pozitif tam sayı olmalı"
  AGENT_DIR="$KYR_DIR/data/agent"
}

# --- status.json (python3 -I, atomik yazım) -----------------------------------
# status_set <işlem> [argümanlar]; commit satırları (check için) stdin'den gelir.
read -r -d '' STATUS_PY <<'PY'
import datetime, json, os, sys

path, keep, version = sys.argv[1], int(sys.argv[2]), sys.argv[3]
op, args = sys.argv[4], sys.argv[5:]
now = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

def utc(s):
    try:
        d = datetime.datetime.fromisoformat(s.strip())
        if d.tzinfo is None:
            d = d.replace(tzinfo=datetime.timezone.utc)
        return d.astimezone(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    except Exception:
        return None

def commit(line):
    parts = line.rstrip("\n").split("|", 2)
    if len(parts) != 3 or not parts[0]:
        return None
    return {"hash": parts[0], "date": utc(parts[1]), "subject": parts[2]}

def empty():
    return {"hash": "", "date": None, "subject": ""}

try:
    s = json.load(open(path))
    if not isinstance(s, dict):
        s = {}
except Exception:
    s = {}

s.setdefault("current", empty())
s.setdefault("remote", empty())
s.setdefault("behind", 0)
s.setdefault("commits", [])
s.setdefault("last_check", {"at": None, "ok": False, "error": ""})
s.setdefault("running", None)
s.setdefault("last_jobs", [])

if op == "check":
    ok, err, behind, cur, rem = args
    s["last_check"] = {"at": now, "ok": ok == "1", "error": err}
    if ok == "1":
        s["current"] = commit(cur) or empty()
        s["remote"] = commit(rem) or empty()
        s["behind"] = int(behind)
        s["commits"] = [c for c in (commit(l) for l in sys.stdin if l.strip()) if c][:50]
elif op == "running":
    if args[0] == "none":
        s["running"] = None
    else:
        job, jid, started, rb = args
        s["running"] = {"job": job, "id": jid, "started": started, "requested_by": rb}
elif op == "job":
    jid, job, ok, started, finished, rb, prev, new, err = args
    rec = {"id": jid, "job": job, "ok": ok == "1", "started": started, "finished": finished,
           "requested_by": rb, "prev": prev, "new": new, "error": err}
    s["last_jobs"] = ([rec] + [j for j in s["last_jobs"] if j.get("id") != jid])[:keep]
elif op == "recover":
    r = s["running"]
    if isinstance(r, dict):
        rec = {"id": r.get("id", ""), "job": r.get("job", ""), "ok": False,
               "started": r.get("started"), "finished": now,
               "requested_by": r.get("requested_by", ""), "prev": "", "new": "", "error": args[0]}
        s["last_jobs"] = ([rec] + [j for j in s["last_jobs"] if j.get("id") != rec["id"]])[:keep]
    s["running"] = None
elif op != "heartbeat":
    sys.exit("bilinmeyen işlem: " + op)

s["agent_version"] = version
s["agent_heartbeat"] = now
order = ["agent_version", "agent_heartbeat", "current", "remote", "behind", "commits",
         "last_check", "running", "last_jobs"]
out = {k: s[k] for k in order}
tmp = path + ".tmp"
with open(tmp, "w") as f:
    json.dump(out, f, ensure_ascii=False, indent=1)
    f.write("\n")
os.chmod(tmp, 0o644)
os.replace(tmp, path)
PY

status_set() {
  python3 -I -c "$STATUS_PY" "$AGENT_DIR/status.json" "$KYR_KEEP_JOBS" "$AGENT_VERSION" "$@"
}

# --- git (depo sahibiyle) ------------------------------------------------------
kgit() { runuser -u "$KYR_GIT_USER" -- git -C "$KYR_DIR" "$@"; }
kcompose() { (cd "$KYR_DIR" && docker compose "$@"); }

JOB_ERR="" JOB_PREV="" JOB_NEW=""

# check_job: fetch + durum; status.json'u günceller. Başarısızsa 1.
check_job() {
  local err cur rem behind
  say "denetim: git fetch origin $KYR_BRANCH"
  if ! err=$(kgit fetch origin "$KYR_BRANCH" 2>&1); then
    printf '%s\n' "$err"
    JOB_ERR="git fetch başarısız"
    status_set check 0 "$JOB_ERR" 0 "" "" </dev/null
    return 1
  fi
  cur=$(kgit log -1 --format='%h|%cI|%s' HEAD 2>/dev/null) || cur=""
  rem=$(kgit log -1 --format='%h|%cI|%s' "origin/$KYR_BRANCH" 2>/dev/null) || rem=""
  behind=$(kgit rev-list --count "HEAD..origin/$KYR_BRANCH" 2>/dev/null) || behind=0
  kgit log -n 50 --format='%h|%cI|%s' "HEAD..origin/$KYR_BRANCH" 2>/dev/null \
    | status_set check 1 "" "$behind" "$cur" "$rem"
  say "denetim tamam: $behind yeni commit"
}

update_job() {
  local prev prev_short svc
  if [ -n "$(kgit status --porcelain --untracked-files=no)" ]; then
    JOB_ERR="çalışma ağacında kaydedilmemiş değişiklik var"; return 1
  fi
  prev=$(kgit rev-parse HEAD) || { JOB_ERR="HEAD okunamadı"; return 1; }
  prev_short=$(kgit rev-parse --short HEAD)
  JOB_PREV=$prev_short
  say "git fetch origin $KYR_BRANCH"
  kgit fetch origin "$KYR_BRANCH" || { JOB_ERR="git fetch başarısız"; return 1; }
  if ! kgit merge-base --is-ancestor HEAD "origin/$KYR_BRANCH"; then
    JOB_ERR="dal ileri sarılamıyor"; return 1
  fi
  say "git pull --ff-only (önceki: $prev_short)"
  kgit pull --ff-only origin "$KYR_BRANCH" || { JOB_ERR="git pull başarısız"; return 1; }
  JOB_NEW=$(kgit rev-parse --short HEAD)

  say "docker compose build api collector web"
  if ! kcompose build api collector web; then
    say "derleme başarısız; git reset --hard $prev_short"
    kgit reset --hard "$prev" || say "UYARI: reset --hard başarısız"
    JOB_NEW=$(kgit rev-parse --short HEAD)
    JOB_ERR="derleme başarısız; önceki sürüme dönüldü"
    return 1
  fi

  for svc in collector api web; do
    say "docker compose up -d --no-deps --force-recreate --wait $svc"
    if ! kcompose up -d --no-deps --force-recreate --wait "$svc"; then
      JOB_ERR="sağlık beklemesi başarısız: $svc"
      return 1
    fi
    if [ "$svc" = collector ]; then
      say "conntrack temizliği"
      bash "$KYR_DIR/deploy/host/kyr-conntrack-fix.sh" || say "UYARI: conntrack temizliği başarısız (yok sayıldı)"
    fi
  done
  say "güncelleme bitti: $prev_short -> $JOB_NEW"
  check_job || true
}

# drop_extra <dizin> <desen> <tutulacak>: ada göre sıralı en yeni <tutulacak> dosya dışındakileri siler.
drop_extra() {
  local dir=${1:?} pat=${2:?} keep=${3:?} f
  find "$dir" -maxdepth 1 -type f -name "$pat" | sort -r | tail -n +"$((keep + 1))" \
    | while IFS= read -r f; do [ -n "$f" ] && rm -f -- "${f:?}"; done
}

backup_job() {
  local src_dir="$KYR_DIR/data/clickhouse/backups" exp="$AGENT_DIR/exports" newest name
  say "make backup KEEP=$KYR_KEEP_EXPORTS"
  make -C "$KYR_DIR" backup KEEP="$KYR_KEEP_EXPORTS" || { JOB_ERR="yedek alınamadı"; return 1; }
  newest=$(find "$src_dir" -maxdepth 1 -type f -name 'kyr-*.zip' 2>/dev/null | sort | tail -n 1)
  name=${newest##*/}
  if [ -z "$newest" ] || ! [[ "$name" =~ ^kyr-[0-9]{8}-[0-9]{6}\.zip$ ]]; then
    JOB_ERR="yedek dosyası bulunamadı"; return 1
  fi
  mkdir -p "$exp" && chmod 0755 "$exp"
  say "kopyalanıyor: $name"
  if ! install -m 0644 "$newest" "$exp/$name.tmp" || ! mv -f "$exp/$name.tmp" "$exp/$name"; then
    JOB_ERR="yedek kopyalanamadı"; return 1
  fi
  drop_extra "$exp" 'kyr-*.zip' "$KYR_KEEP_EXPORTS"
  say "yedek hazır: $name"
}

# record_job <id> <iş> <ok> <başlama> <bitiş> <sahip>
record_job() {
  status_set job "$1" "$2" "$3" "$4" "$5" "$6" "$JOB_PREV" "$JOB_NEW" "$JOB_ERR"
  status_set running none
  drop_extra "$AGENT_DIR/jobs" '*.log' "$KYR_KEEP_JOBS"
}

# run_job <id> <iş> <istek sahibi>: günlüğe yazar, durumu ve last_jobs'u günceller.
run_job() {
  local id=$1 job=$2 rb=$3 started finished ok=1 log="$AGENT_DIR/jobs/$1.log"
  JOB_ERR="" JOB_PREV="" JOB_NEW=""
  started=$(now)
  status_set running "$job" "$id" "$started" "$rb"
  {
    say "iş başladı: $job ($id)"
    case "$job" in
      check)  check_job  || ok=0 ;;
      update) update_job || ok=0 ;;
      backup) backup_job || ok=0 ;;
    esac
    if [ "$ok" -eq 1 ]; then say "iş başarılı"; else say "iş başarısız: $JOB_ERR"; fi
  } >>"$log" 2>&1
  finished=$(now)
  record_job "$id" "$job" "$ok" "$started" "$finished" "$rb"
}

# parse_request <dosya>: dosyayı bir kez açar (symlink izlenmez, engellenmez), düzenli dosya değilse
# veya JSON geçersizse 1 döner; stdout'a "J<iş>" ve "R<istek sahibi>" satırlarını yazar.
parse_request() {
  python3 -I -c '
import json, os, re, stat, sys
fd = os.open(sys.argv[1], os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
if not stat.S_ISREG(os.fstat(fd).st_mode):
    sys.exit(1)
with os.fdopen(fd, "rb") as f:
    raw = f.read(65536)
d = json.loads(raw)
if not isinstance(d, dict):
    sys.exit(1)
def clean(v, n):
    v = v if isinstance(v, str) else ""
    return re.sub(r"[\x00-\x1f\x7f]", "", v)[:n]
print("J" + clean(d.get("job"), 32))
print("R" + clean(d.get("requested_by"), 64))
' "$1"
}

# reject_job <id> <başlama> <sahip> <mesaj>: başarısız iş kaydı (komut çalıştırılmaz).
reject_job() {
  say "$4" >"$AGENT_DIR/jobs/$1.log" 2>&1
  JOB_ERR=$4 JOB_PREV="" JOB_NEW=""
  record_job "$1" unknown 0 "$2" "$(now)" "$3"
}

# Yalnızca düzenli dosyalar işlenir. Dizin, FIFO vb. bir kez uyarıyla atlanır; yeniden taranmaz.
process_requests() {
  local f base id parsed job rb t found
  local -A warned=()
  while :; do
    found=0
    for f in "$AGENT_DIR"/requests/*.json; do
      [ -e "$f" ] || [ -L "$f" ] || continue
      base=${f##*/}; id=${base%.json}
      if [ -L "$f" ]; then
        say "symlink istek reddedildi: $base" >&2
        rm -f -- "${f:?}" && found=1
        continue
      fi
      if [ ! -f "$f" ]; then
        if [ -z "${warned[$base]:-}" ]; then
          warned[$base]=1
          say "düzenli dosya olmayan girdi atlandı: $base" >&2
        fi
        continue
      fi
      found=1
      if ! [[ "$id" =~ $ID_RE ]]; then
        say "geçersiz istek reddedildi: $base" >&2
        rm -f -- "${f:?}"
        continue
      fi
      t=$(now)
      if parsed=$(parse_request "$f" 2>/dev/null); then
        job=${parsed%%$'\n'*}; job=${job#J}; rb=${parsed#*$'\n'}; rb=${rb#R}
      else
        parsed=""
      fi
      rm -f -- "${f:?}"
      if [ -z "$parsed" ]; then
        reject_job "$id" "$t" "" "geçersiz istek dosyası"
        continue
      fi
      case "$job" in
        check|update|backup) run_job "$id" "$job" "$rb" ;;
        *) reject_job "$id" "$t" "$rb" "bilinmeyen iş" ;;
      esac
    done
    [ "$found" -eq 1 ] || break
  done
}

main() {
  local mode=${1:-}
  case "$mode" in process|check-timer) ;; *) die "kullanım: kyr-agent.sh <process|check-timer>" ;; esac
  load_config
  mkdir -p "$AGENT_DIR/jobs" "$AGENT_DIR/exports"
  if [ ! -d "$AGENT_DIR/requests" ]; then
    # requests/ API'nin UID'ine yazılabilir olmalı (yalnızca bu dizin; depo dosyalarına dokunulmaz).
    mkdir -p "$AGENT_DIR/requests" && chown "$KYR_API_UID" "$AGENT_DIR/requests"
  fi
  chmod 0755 "$AGENT_DIR/jobs" "$AGENT_DIR/exports"
  exec 9>"$AGENT_DIR/.lock"
  flock -n 9 || { say "başka bir iş çalışıyor; çıkılıyor (path birimi yeniden tetikler)"; exit 0; }
  # Kilit alındıysa canlı iş yoktur: çökme/yeniden başlatmadan kalan "running" temizlenir.
  status_set recover "ajan yeniden başlatıldı; iş yarıda kaldı"
  case "$mode" in
    process) process_requests ;;
    check-timer) check_job || say "denetim başarısız: $JOB_ERR" ;;
  esac
}

main "$@"
exit $?
