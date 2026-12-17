#!/usr/bin/env bash
# kyr-analyzer host ajanı: panelden gelen güncelleme/denetim/yedek isteklerini çalıştırır.
#
# Kullanım: kyr-agent.sh process        (kyr-agent.path tetikler; requests/*.json işler)
#           kyr-agent.sh check-timer    (kyr-agent-check.timer tetikler; denetim + kalp atışı)
#
# Yapılandırma: ${KYR_AGENT_ENV:-/etc/kyr-analyzer/agent.env}
#   KYR_DIR, KYR_BRANCH=main, KYR_GIT_USER (depo sahibi), KYR_DATA_DIR=/var/lib/kyr-analyzer,
#   KYR_SERVICE_USER=kyr, KYR_CH_BACKUPS=/var/lib/clickhouse/backups,
#   KYR_KEEP_JOBS=20, KYR_KEEP_EXPORTS=7, KYR_GIT_TIMEOUT=300 (git fetch/pull üst sınırı, sn)
#   KYR_TMP_MAX_AGE=120 (requests/ içindeki yarım *.tmp bu kadar saniyeden eskiyse silinir)
#
# Ajan root çalışır. Yalnızca git komutları depo sahibiyle (runuser) çalışır; derleme/dağıtım
# (deploy/host/kyr-release.sh, derlemeyi kendisi ayrıcalıksız kyr-build kullanıcısına yaptırır) ve make root'tur.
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
  KYR_DATA_DIR=${KYR_DATA_DIR:-/var/lib/kyr-analyzer}
  KYR_SERVICE_USER=${KYR_SERVICE_USER:-kyr}
  KYR_CH_BACKUPS=${KYR_CH_BACKUPS:-/var/lib/clickhouse/backups}
  KYR_KEEP_JOBS=${KYR_KEEP_JOBS:-20}
  KYR_KEEP_EXPORTS=${KYR_KEEP_EXPORTS:-7}
  KYR_GIT_TIMEOUT=${KYR_GIT_TIMEOUT:-300}
  KYR_TMP_MAX_AGE=${KYR_TMP_MAX_AGE:-120}
  [ -n "${KYR_DIR:-}" ] && [ -d "$KYR_DIR" ] || die "KYR_DIR geçersiz: '${KYR_DIR:-}'"
  [ -n "${KYR_GIT_USER:-}" ] || die "KYR_GIT_USER boş"
  [[ "$KYR_BRANCH" =~ ^[A-Za-z0-9._/-]+$ ]] || die "KYR_BRANCH geçersiz"
  [[ "$KYR_KEEP_JOBS" =~ ^[1-9][0-9]*$ ]] || die "KYR_KEEP_JOBS pozitif tam sayı olmalı"
  [[ "$KYR_KEEP_EXPORTS" =~ ^[1-9][0-9]*$ ]] || die "KYR_KEEP_EXPORTS pozitif tam sayı olmalı"
  [[ "$KYR_GIT_TIMEOUT" =~ ^[1-9][0-9]*$ ]] || die "KYR_GIT_TIMEOUT pozitif tam sayı olmalı"
  [[ "$KYR_TMP_MAX_AGE" =~ ^[1-9][0-9]*$ ]] || die "KYR_TMP_MAX_AGE pozitif tam sayı olmalı"
  [[ "$KYR_DATA_DIR" == /* ]] || die "KYR_DATA_DIR mutlak yol olmalı"
  [[ "$KYR_CH_BACKUPS" == /* ]] || die "KYR_CH_BACKUPS mutlak yol olmalı"
  [[ "$KYR_SERVICE_USER" =~ ^[a-z_][a-z0-9_-]*$ ]] || die "KYR_SERVICE_USER geçersiz"
  AGENT_DIR="$KYR_DATA_DIR/agent"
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
# Eski/planlanmış tmp (symlink dahil) silinir; yeni dosya symlink izlenmeden, yalnız yeni olarak açılır.
try:
    os.unlink(tmp)
except FileNotFoundError:
    pass
fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o644)
with os.fdopen(fd, "w") as f:
    os.fchmod(f.fileno(), 0o644)
    json.dump(out, f, ensure_ascii=False, indent=1)
    f.write("\n")
os.replace(tmp, path)
PY

status_set() {
  python3 -I -c "$STATUS_PY" "$AGENT_DIR/status.json" "$KYR_KEEP_JOBS" "$AGENT_VERSION" "$@"
}

# --- git (depo sahibiyle) ------------------------------------------------------
kgit() { runuser -u "$KYR_GIT_USER" -- git -C "$KYR_DIR" "$@"; }
# kgit_net: ağa çıkan git komutları (fetch/pull) asılı kalıp kilidi tutmasın diye süre sınırlıdır.
kgit_net() { runuser -u "$KYR_GIT_USER" -- timeout -k 10 "$KYR_GIT_TIMEOUT" git -C "$KYR_DIR" "$@"; }

JOB_ERR="" JOB_PREV="" JOB_NEW=""

# check_job: fetch + durum; status.json'u günceller. Başarısızsa 1.
check_job() {
  local err cur rem behind
  say "denetim: git fetch origin $KYR_BRANCH"
  if ! err=$(kgit_net fetch origin "$KYR_BRANCH" 2>&1); then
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

# update_job: ileri sarma ile çeker, deploy/host/kyr-release.sh deploy ile derler ve dağıtır.
# kyr-release.sh derleme bitmeden çalışan sürüme dokunmaz; etkinleştirme ya da sağlık denetimi
# başarısızsa önceki sürüme (current -> prev) kendisi döner. Her hata durumunda depo da önceki
# commit'e geri alınır; böylece panelin gösterdiği sürüm çalışan sürümle aynı kalır.
update_job() {
  local prev prev_short rc=0
  if [ -n "$(GIT_OPTIONAL_LOCKS=0 kgit status --porcelain --untracked-files=no)" ]; then
    JOB_ERR="çalışma ağacında kaydedilmemiş değişiklik var"; return 1
  fi
  prev=$(kgit rev-parse HEAD) || { JOB_ERR="HEAD okunamadı"; return 1; }
  prev_short=$(kgit rev-parse --short HEAD)
  JOB_PREV=$prev_short
  say "git fetch origin $KYR_BRANCH"
  kgit_net fetch origin "$KYR_BRANCH" || { JOB_ERR="git fetch başarısız"; return 1; }
  if ! kgit merge-base --is-ancestor HEAD "origin/$KYR_BRANCH"; then
    JOB_ERR="dal ileri sarılamıyor"; return 1
  fi
  say "git pull --ff-only (önceki: $prev_short)"
  kgit_net pull --ff-only origin "$KYR_BRANCH" || { JOB_ERR="git pull başarısız"; return 1; }
  JOB_NEW=$(kgit rev-parse --short HEAD)

  say "kyr-release.sh deploy (derle, etkinleştir, collector -> api yeniden başlat, sağlık bekle)"
  local script="$KYR_DIR/deploy/host/kyr-release.sh"
  env KYR_DIR="$KYR_DIR" bash "$script" deploy || rc=$?
  if [ "$rc" -ne 0 ]; then
    say "dağıtım başarısız (kod $rc); git reset --hard $prev_short"
    kgit reset --hard "$prev" || say "UYARI: reset --hard başarısız"
    JOB_NEW=$(kgit rev-parse --short HEAD)
    case "$rc" in
      2) JOB_ERR="derleme başarısız; önceki sürüm çalışmaya devam ediyor" ;;
      3) JOB_ERR="sağlık denetimi başarısız; önceki sürüme dönüldü" ;;
      *) JOB_ERR="dağıtım ve geri dönüş başarısız; elle müdahale gerekli (journalctl -u kyr-collector -u kyr-api)" ;;
    esac
    return 1
  fi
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
  local src_dir="$KYR_CH_BACKUPS" exp="$AGENT_DIR/exports" newest name
  say "make backup KEEP=$KYR_KEEP_EXPORTS"
  make -C "$KYR_DIR" backup KEEP="$KYR_KEEP_EXPORTS" CH_BACKUPS="$KYR_CH_BACKUPS" || { JOB_ERR="yedek alınamadı"; return 1; }
  newest=$(find "$src_dir" -maxdepth 1 -type f -name 'kyr-*.zip' 2>/dev/null | sort | tail -n 1)
  name=${newest##*/}
  if [ -z "$newest" ] || ! [[ "$name" =~ ^kyr-[0-9]{8}-[0-9]{6}\.zip$ ]]; then
    JOB_ERR="yedek dosyası bulunamadı"; return 1
  fi
  mkdir -p "$exp" && chmod 0750 "$exp"
  rm -f -- "$exp/$name.tmp"
  # Aynı dosya sisteminde sabit bağ: ek disk kullanmaz. Olmazsa kopya, ancak boş yer
  # zip boyutu + 1 GiB'tan fazlaysa (disk dolarsa ClickHouse yazamaz, log kaybolur).
  if ln -- "$newest" "$exp/$name.tmp" 2>/dev/null; then
    say "sabit bağ oluşturuldu: $name"
    # Yedek tüm veriyi içerir: herkese açık değil. Sahip (clickhouse) korunur, grup servis kullanıcısı
    # (API indirmeyi sunar) olur; sabit bağ aynı inode olduğundan ClickHouse kopyası da 0640 kalır.
    { chgrp "$KYR_SERVICE_USER" "$exp/$name.tmp" && chmod 0640 "$exp/$name.tmp"; } \
      || { rm -f -- "$exp/$name.tmp"; JOB_ERR="yedek izni ayarlanamadı"; return 1; }
  else
    local size free need
    size=$(stat -c %s -- "$newest") || { JOB_ERR="yedek boyutu okunamadı"; return 1; }
    free=$(df --output=avail -B1 -- "$exp" | tail -n 1 | tr -dc 0-9)
    need=$((size + 1073741824))
    if [ -z "$free" ] || [ "$free" -lt "$need" ]; then
      JOB_ERR="yedek kopyası için boş disk yetersiz (gerekli $need bayt, boş ${free:-?} bayt)"; return 1
    fi
    say "kopyalanıyor: $name"
    if ! { install -m 0640 "$newest" "$exp/$name.tmp" && chgrp "$KYR_SERVICE_USER" "$exp/$name.tmp"; }; then
      rm -f -- "$exp/$name.tmp"; JOB_ERR="yedek kopyalanamadı"; return 1
    fi
  fi
  if ! mv -f "$exp/$name.tmp" "$exp/$name"; then
    rm -f -- "$exp/$name.tmp"; JOB_ERR="yedek kopyalanamadı"; return 1
  fi
  drop_extra "$exp" 'kyr-*.zip' "$KYR_KEEP_EXPORTS"
  say "yedek hazır: $name"
}

# archive_prune_job: silinmiş (archives.deleted=1) arşivlerin dosyalarını kaldırır (make archive-prune).
archive_prune_job() {
  say "make archive-prune"
  make -C "$KYR_DIR" archive-prune CH_BACKUPS="$KYR_CH_BACKUPS" || { JOB_ERR="arşiv dosyaları silinemedi"; return 1; }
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
      archive-prune) archive_prune_job || ok=0 ;;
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

# process_requests: requests/ boşalana dek işler. Hiçbir girdi requests/'te kalıcı olarak
# bırakılmaz (path birimi DirectoryNotEmpty ile yeniden tetikler, kalan girdi döngü yaratır):
#  - *.tmp (API yazıyor): KYR_TMP_MAX_AGE sn'den gençse beklenir (servis açık kalır), eskiyse silinir;
#  - symlink, düzenli olmayan girdi (dizin, FIFO…), geçersiz ad: silinir;
#  - <id>.json: okunur, silinir, iş çalıştırılır veya reddedildi kaydı yazılır.
process_requests() {
  local f base id parsed job rb t found waiting age
  shopt -s nullglob dotglob
  while :; do
    found=0 waiting=0
    for f in "$AGENT_DIR"/requests/*; do
      base=${f##*/}
      if [ -L "$f" ]; then
        say "symlink istek reddedildi: $base" >&2
        rm -f -- "${f:?}"; found=1
        continue
      fi
      if [ ! -f "$f" ]; then
        say "düzenli dosya olmayan girdi kaldırıldı: $base" >&2
        rm -rf -- "${f:?}"; found=1
        continue
      fi
      if [[ "$base" == *.tmp ]]; then
        age=$(( $(date +%s) - $(stat -c %Y -- "$f" 2>/dev/null || echo 0) ))
        if [ "$age" -lt "$KYR_TMP_MAX_AGE" ]; then
          waiting=1
        else
          say "yarım kalmış geçici dosya silindi: $base" >&2
          rm -f -- "${f:?}"; found=1
        fi
        continue
      fi
      found=1
      id=${base%.json}
      if [[ "$base" != *.json ]] || ! [[ "$id" =~ $ID_RE ]]; then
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
        check|update|backup|archive-prune) run_job "$id" "$job" "$rb" ;;
        *) reject_job "$id" "$t" "$rb" "bilinmeyen iş" ;;
      esac
    done
    if [ "$found" -eq 1 ]; then continue; fi
    [ "$waiting" -eq 1 ] || break
    sleep 1
  done
  shopt -u nullglob dotglob
}

main() {
  local mode=${1:-}
  case "$mode" in process|check-timer) ;; *) die "kullanım: kyr-agent.sh <process|check-timer>" ;; esac
  load_config
  mkdir -p "$AGENT_DIR/jobs" "$AGENT_DIR/exports"
  if [ ! -d "$AGENT_DIR/requests" ]; then
    # requests/ servis kullanıcısına yazılabilir olmalı (yalnızca bu dizin).
    mkdir -p "$AGENT_DIR/requests" && chown "$KYR_SERVICE_USER:" "$AGENT_DIR/requests"
  fi
  # alerts: uyarı ayarları; servis kullanıcısına ait olmalı (aksi halde kayıt 503 verir).
  if mkdir -p "$KYR_DATA_DIR/alerts"; then
    if ! { chown "$KYR_SERVICE_USER:" "$KYR_DATA_DIR/alerts" && chmod 0700 "$KYR_DATA_DIR/alerts"; }; then
      say "UYARI: alerts dizini servis kullanıcısına verilemedi" >&2
    fi
  fi
  # Root'un yazdığı dizinler root'a ait olmalı (requests/ hariç: onu API yazar); aksi halde
  # dizin sahibi .lock/günlük yerine symlink koyup root'a başka dosya yazdırabilir.
  # exports/ tam veritabanı yedekleri tutar: yalnız root ve servis grubu (API indirmeyi sunar) girebilir.
  chown root:root "$AGENT_DIR" "$AGENT_DIR/jobs" || say "UYARI: ajan dizinleri root'a verilemedi" >&2
  chown "root:$KYR_SERVICE_USER" "$AGENT_DIR/exports" || say "UYARI: exports dizini root:$KYR_SERVICE_USER yapılamadı" >&2
  chmod 0755 "$AGENT_DIR" "$AGENT_DIR/jobs"
  chmod 0750 "$AGENT_DIR/exports"
  if [ -L "$AGENT_DIR/.lock" ] || { [ -e "$AGENT_DIR/.lock" ] && [ ! -f "$AGENT_DIR/.lock" ]; }; then
    rm -rf -- "${AGENT_DIR:?}/.lock"
  fi
  exec 9>"$AGENT_DIR/.lock"
  if [ "$mode" = process ]; then
    # Bekle: hemen çıkmak path birimini yeniden tetikler ve başlatma sınırına düşürür.
    flock -w 900 9 || { say "kilit 900 sn içinde alınamadı; çıkılıyor" >&2; exit 1; }
  else
    flock -n 9 || { say "başka bir iş çalışıyor; denetim atlandı"; exit 0; }
  fi
  # Kilit alındıysa canlı iş yoktur: çökme/yeniden başlatmadan kalan "running" temizlenir.
  status_set recover "ajan yeniden başlatıldı; iş yarıda kaldı"
  case "$mode" in
    process) process_requests ;;
    check-timer) check_job || say "denetim başarısız: $JOB_ERR" ;;
  esac
}

main "$@"
exit $?
