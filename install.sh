#!/usr/bin/env bash
# kyr-analyzer tek komutla kurulum betiği (Ubuntu 22.04 / 24.04).
#
# Kullanım:
#   sudo bash install.sh git@github.com:<kullanici>/<repo>.git [--dry-run] [--no-docker-install]
#                        [--tls off|internal|acme] [--domain <ad>] [--email <eposta>]
#
# Ortam değişkenleri:
#   KYR_REPO                repo adresi ($1 yerine)
#   KYR_DIR                 kurulum dizini (varsayılan /opt/kyr-analyzer)
#   KYR_ADMIN_PASSWORD      TTY yokken yönetici parolası (yoksa rastgele üretilir)
#   KYR_OS_RELEASE          os-release dosya yolu (test için)
#   KYR_SSH_DIR             ssh dizini (varsayılan /root/.ssh)
#
# Her adım idempotenttir: kurulu sunucuda yeniden çalıştırmak yalnızca günceller/onarır,
# hiçbir şeyi silmez (git reset/clean yok, mevcut .env'e dokunulmaz).
set -euo pipefail

TOTAL_STEPS=11
KYR_DIR="${KYR_DIR:-/opt/kyr-analyzer}"
OS_RELEASE="${KYR_OS_RELEASE:-/etc/os-release}"
SSH_DIR="${KYR_SSH_DIR:-/root/.ssh}"
DEPLOY_KEY="$SSH_DIR/kyr_deploy"
SSH_ALIAS="github-kyr"
DAEMON_JSON="${KYR_DOCKER_DAEMON_JSON:-/etc/docker/daemon.json}"
AGENT_ENV_FILE="${KYR_AGENT_ENV_FILE:-/etc/kyr-analyzer/agent.env}"
API_UID=1000
APT_OPTS=(-o DPkg::Lock::Timeout=300)
# GitHub'ın yayımladığı ed25519 host anahtarı (ilk bağlantıda körü körüne güvenmemek için sabitlendi).
# Kaynak: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints
GITHUB_HOST_KEY='github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl'

DRY_RUN=0
DOCKER_INSTALL=1
REPO_URL=""
CODENAME=""
GENERATED_PASSWORD=""
TLS_MODE=off
TLS_DOMAIN=""
TLS_EMAIL=""

log()  { printf '%s\n' "$*"; }
warn() { printf '%s\n' "$*" >&2; }
die()  { warn "HATA: $*"; exit 1; }
step() { printf '\n==> [%s/%s] %s\n' "$1" "$TOTAL_STEPS" "$2"; }

# run: komutu çalıştırır; --dry-run'da yalnızca yazdırır.
run() {
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + '
    printf '%q ' "$@"
    printf '\n'
  else
    "$@"
  fi
}

# run_ok: run gibi, ama hata (ör. eşleşen kayıt yok) betiği durdurmaz.
run_ok() {
  if [ "$DRY_RUN" -eq 1 ]; then run "$@"; else "$@" || true; fi
}

# run_in <dizin> <komut...>: dizine geçerek çalıştırır.
run_in() {
  local dir=$1
  shift
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + (cd %q && ' "$dir"
    printf '%q ' "$@"
    printf ')\n'
  else
    (cd "$dir" && "$@")
  fi
}

rand_hex() { # rand_hex <bayt>
  od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'
}

usage() {
  cat <<USAGE
Kullanım: sudo bash install.sh git@github.com:<kullanici>/<repo>.git [seçenekler]

Seçenekler:
  --dry-run             Komutları çalıştırmadan yalnızca yazdırır
  --no-docker-install   Docker'ın kurulu olduğunu varsayar, kurmaz
  --tls MOD             HTTPS modu: off (varsayılan), internal (Caddy iç CA), acme (Let's Encrypt)
  --domain AD           internal/acme için alan adı (internal'da varsayılan: sunucunun ilk IP'si)
  --email EPOSTA        acme için Let's Encrypt e-postası
  -h, --help            Bu yardım

Ortam: KYR_REPO, KYR_DIR (varsayılan /opt/kyr-analyzer), KYR_ADMIN_PASSWORD
USAGE
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --dry-run) DRY_RUN=1 ;;
      --no-docker-install) DOCKER_INSTALL=0 ;;
      --tls) [ $# -ge 2 ] || die "--tls için değer gerekli"; TLS_MODE=$2; shift ;;
      --domain) [ $# -ge 2 ] || die "--domain için değer gerekli"; TLS_DOMAIN=$2; shift ;;
      --email) [ $# -ge 2 ] || die "--email için değer gerekli"; TLS_EMAIL=$2; shift ;;
      -h|--help) usage; exit 0 ;;
      -*) usage >&2; die "bilinmeyen seçenek: $1" ;;
      *)
        [ -z "$REPO_URL" ] || die "birden fazla repo adresi verildi"
        REPO_URL=$1
        ;;
    esac
    shift
  done
  [ -n "$REPO_URL" ] || REPO_URL="${KYR_REPO:-}"
  validate_tls
}

# validate_tls: --tls/--domain/--email tutarlılığı; internal'da alan adı yoksa ilk IP.
validate_tls() {
  case "$TLS_MODE" in
    off|internal|acme) ;;
    *) die "geçersiz --tls değeri: '$TLS_MODE' (off, internal veya acme)" ;;
  esac
  if [ "$TLS_MODE" = acme ] && { [ -z "$TLS_DOMAIN" ] || [ -z "$TLS_EMAIL" ]; }; then
    die "acme için --domain ve --email gerekli"
  fi
  if [ "$TLS_MODE" = internal ] && [ -z "$TLS_DOMAIN" ]; then
    TLS_DOMAIN=$(hostname -I 2>/dev/null | awk '{print $1}')
    [ -n "$TLS_DOMAIN" ] || die "sunucu IP'si bulunamadı; internal için --domain verin"
  fi
  [[ -z "$TLS_DOMAIN" || "$TLS_DOMAIN" =~ ^[A-Za-z0-9.:-]+$ ]] || die "geçersiz --domain: '$TLS_DOMAIN'"
  [[ -z "$TLS_EMAIL" || "$TLS_EMAIL" =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$ ]] || die "geçersiz --email: '$TLS_EMAIL'"
}

# ensure_tls_env <.env>: KYR_TLS_MODE/DOMAIN/EMAIL yalnızca eksikse eklenir (mevcut değer ezilmez).
ensure_tls_env() {
  local envf=$1 key val
  for key in KYR_TLS_MODE KYR_TLS_DOMAIN KYR_TLS_EMAIL; do
    case $key in
      KYR_TLS_MODE) val=$TLS_MODE ;;
      KYR_TLS_DOMAIN) val=$TLS_DOMAIN ;;
      *) val=$TLS_EMAIL ;;
    esac
    if [ "$DRY_RUN" -eq 1 ]; then
      printf '  + .env'"'"'de yoksa eklenir: %s=%s\n' "$key" "$val"
    elif ! grep -q "^$key=" "$envf"; then
      printf '%s=%s\n' "$key" "$val" >> "$envf"
    fi
  done
}

# Adım 1: root + Ubuntu + repo adresi doğrulaması
preflight() {
  step 1 "Ön kontroller (root, Ubuntu sürümü, repo adresi)"
  if [ "$DRY_RUN" -eq 0 ] && [ "$(id -u)" -ne 0 ]; then
    die "bu betik root olarak çalıştırılmalı: sudo bash install.sh <repo>"
  fi
  [ -r "$OS_RELEASE" ] || die "$OS_RELEASE okunamadı; yalnızca Ubuntu 22.04 ve 24.04 desteklenir"
  local id version
  # shellcheck disable=SC1090
  id=$( . "$OS_RELEASE" && printf '%s' "${ID:-}" )
  # shellcheck disable=SC1090
  version=$( . "$OS_RELEASE" && printf '%s' "${VERSION_ID:-}" )
  case "$id:$version" in
    ubuntu:22.04) CODENAME=jammy ;;
    ubuntu:24.04) CODENAME=noble ;;
    *) die "desteklenmeyen sistem (${id:-?} ${version:-?}); yalnızca Ubuntu 22.04 ve 24.04 desteklenir" ;;
  esac
  [ -n "$REPO_URL" ] || { usage >&2; die "repo adresi gerekli (argüman veya KYR_REPO)"; }
  if ! [[ "$REPO_URL" =~ ^git@github\.com:[A-Za-z0-9._-]+/[A-Za-z0-9._-]+\.git$ ]]; then
    die "geçersiz repo adresi: '$REPO_URL' (beklenen biçim: git@github.com:<kullanici>/<repo>.git)"
  fi
  log "Ubuntu $version ($CODENAME), repo: $REPO_URL, dizin: $KYR_DIR"
}

# Adım 2: Docker CE + araçlar (kurulu paketler atlanır)
install_packages() {
  step 2 "Paketler (Docker CE + compose plugin, git, make, conntrack, openssl)"
  export DEBIAN_FRONTEND=noninteractive
  local pkg missing=()
  for pkg in git make conntrack ca-certificates curl openssl openssh-client python3; do
    if ! dpkg -s "$pkg" >/dev/null 2>&1; then missing+=("$pkg"); fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    run apt-get "${APT_OPTS[@]}" update
    run apt-get "${APT_OPTS[@]}" install -y "${missing[@]}"
  else
    log "Temel paketler zaten kurulu."
  fi

  if [ "$DOCKER_INSTALL" -eq 0 ]; then
    log "--no-docker-install: Docker kurulumu atlandı."
    if [ "$DRY_RUN" -eq 0 ]; then
      if ! { command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; }; then
        die "--no-docker-install verildi ama docker veya compose plugin bulunamadı"
      fi
    fi
    configure_docker_daemon
    return 0
  fi
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    log "Docker ve compose plugin zaten kurulu."
    configure_docker_daemon
    return 0
  fi
  if dpkg -s docker.io >/dev/null 2>&1; then
    die "docker.io paketi kurulu; Docker CE ile çakışır. Kaldırın veya --no-docker-install kullanıp compose plugin'ini kendiniz kurun"
  fi
  local arch
  arch=$(dpkg --print-architecture 2>/dev/null || echo amd64)
  run install -m 0755 -d /etc/apt/keyrings
  run curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  run chmod a+r /etc/apt/keyrings/docker.asc
  write_file /etc/apt/sources.list.d/docker.list \
    "deb [arch=$arch signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $CODENAME stable"
  run apt-get "${APT_OPTS[@]}" update
  run apt-get "${APT_OPTS[@]}" install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
    run usermod -aG docker "$SUDO_USER"
  fi
  run systemctl enable --now docker
  configure_docker_daemon
}

# merge_daemon_json: daemon.json'a "userland-proxy": false birleştirir (diğer anahtarlar korunur).
# Çıkış: 0 = değişti (veya değişecek, --dry-run), 3 = değişmedi, 1 = hata (dosyaya dokunulmaz).
merge_daemon_json() {
  # --dry-run'da python3 henüz kurulmamış olabilir: değişecekmiş gibi davran.
  if [ "$DRY_RUN" -eq 1 ] && ! command -v python3 >/dev/null 2>&1; then return 0; fi
  python3 - "$DAEMON_JSON" "$DRY_RUN" <<'PY'
import json, os, shutil, sys
path, dry = sys.argv[1], sys.argv[2] == "1"
data = {}
if os.path.exists(path):
    try:
        with open(path) as f:
            text = f.read()
        data = json.loads(text) if text.strip() else {}
        if not isinstance(data, dict):
            raise ValueError("kök nesne değil")
    except ValueError as e:
        print("HATA: %s geçersiz JSON (%s); dosyaya dokunulmadı, elle düzeltin" % (path, e), file=sys.stderr)
        sys.exit(1)
if data.get("userland-proxy") is False:
    sys.exit(3)
if dry:
    sys.exit(0)
data["userland-proxy"] = False
if os.path.exists(path):
    shutil.copy2(path, path + ".bak")
os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
tmp = path + ".tmp"
with open(tmp, "w") as f:
    json.dump(data, f, indent=2)
    f.write("\n")
os.replace(tmp, path)
PY
}

# Docker userland proxy kapatma (gerçek kaynak IP için; INSTALL.md §5). Yalnızca değiştiyse docker yeniden başlatılır.
configure_docker_daemon() {
  local rc=0
  merge_daemon_json || rc=$?
  case "$rc" in
    0)
      if [ "$DRY_RUN" -eq 1 ]; then
        log "  + $DAEMON_JSON: \"userland-proxy\": false birleştirilir (mevcut anahtarlar korunur, .bak yedeği alınır)"
      else
        log "$DAEMON_JSON güncellendi (userland-proxy: false)."
      fi
      run systemctl restart docker
      run_ok conntrack -D -p udp --dport 514
      ;;
    3) log "$DAEMON_JSON: userland-proxy zaten kapalı, değişmedi." ;;
    *) exit 1 ;;
  esac
}

# write_file <yol> <içerik>: dosyayı (üzerine yazarak) yazar; --dry-run'da yalnızca gösterir.
write_file() {
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + yaz %q: %s\n' "$1" "$2"
  else
    printf '%s\n' "$2" > "$1"
  fi
}

# Adım 3: deploy key, ssh config, sabitlenmiş known_hosts, git ls-remote
setup_repo_access() {
  step 3 "Repo erişimi (deploy key, ssh config, GitHub host anahtarı)"
  local cfg="$SSH_DIR/config" known="$SSH_DIR/known_hosts"
  run install -d -m 0700 "$SSH_DIR"

  if [ -f "$DEPLOY_KEY" ]; then
    log "Deploy key mevcut: $DEPLOY_KEY"
  else
    run ssh-keygen -t ed25519 -N '' -C "kyr-analyzer-deploy@$(hostname)" -f "$DEPLOY_KEY"
  fi

  if [ -f "$cfg" ] && grep -Eq "^[[:space:]]*Host[[:space:]]+(.*[[:space:]])?$SSH_ALIAS([[:space:]]|\$)" "$cfg"; then
    log "ssh config'te Host $SSH_ALIAS zaten var."
  elif [ "$DRY_RUN" -eq 1 ]; then
    printf '  + %s dosyasına Host %s bloğu eklenir (IdentityFile %s)\n' "$cfg" "$SSH_ALIAS" "$DEPLOY_KEY"
  else
    {
      printf '\nHost %s\n' "$SSH_ALIAS"
      printf '    HostName github.com\n'
      printf '    User git\n'
      printf '    IdentityFile %s\n' "$DEPLOY_KEY"
      printf '    IdentitiesOnly yes\n'
      printf '    StrictHostKeyChecking yes\n'
    } >> "$cfg"
    chmod 600 "$cfg"
  fi

  if [ -f "$known" ] && grep -qxF "$GITHUB_HOST_KEY" "$known"; then
    log "GitHub host anahtarı known_hosts'ta zaten var."
  elif [ "$DRY_RUN" -eq 1 ]; then
    printf '  + %s dosyasına sabitlenmiş GitHub ed25519 host anahtarı eklenir\n' "$known"
  else
    printf '\n%s\n' "$GITHUB_HOST_KEY" >> "$known"
    chmod 600 "$known"
  fi

  local url
  url=$(alias_url)
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + git ls-remote %q (başarısız olursa public key yazdırılır, Enter beklenir, en çok 3 deneme)\n' "$url"
    return 0
  fi
  [ -f "$DEPLOY_KEY.pub" ] || ssh-keygen -y -f "$DEPLOY_KEY" > "$DEPLOY_KEY.pub"
  local attempt err
  for attempt in 1 2 3; do
    if err=$(GIT_SSH_COMMAND='ssh -o BatchMode=yes -o ConnectTimeout=10' timeout 30 git ls-remote "$url" 2>&1 >/dev/null); then
      log "Repo erişimi doğrulandı."
      return 0
    fi
    if grep -q "Host key verification failed" <<<"$err"; then
      warn "$err"
      die "GitHub host anahtarı doğrulanamadı. Anahtar değişmiş olabilir; $known dosyasındaki github.com satırını GitHub'ın yayımladığı güncel anahtarla karşılaştırın"
    elif ! grep -q "Permission denied" <<<"$err"; then
      warn "$err"
      die "repoya bağlanılamadı (ağ/DNS/ssh hatası olabilir); yukarıdaki hatayı inceleyin"
    fi
    log ""
    log "Repoya erişilemedi (deneme $attempt/3). Aşağıdaki public key'i GitHub'a ekleyin:"
    log "----------------------------------------------------------------"
    cat "$DEPLOY_KEY.pub"
    log "----------------------------------------------------------------"
    log "GitHub repo → Settings → Deploy keys → Add (yazma izni gerekmez)"
    if [ "$attempt" -lt 3 ]; then
      [ -t 0 ] || die "etkileşimli terminal yok; anahtarı ekleyip betiği yeniden çalıştırın"
      read -r -p "Eklediğinizde Enter'a basın... " _ || die "girdi alınamadı"
    fi
  done
  die "repo erişimi sağlanamadı; deploy key'i ekleyip betiği yeniden çalıştırın"
}

# git@github.com:o/r.git -> git@github-kyr:o/r.git
alias_url() { printf '%s' "${REPO_URL/@github.com:/@$SSH_ALIAS:}"; }

# Klonun üst dizini root'a ait değilse (örn. canlı sunucuda kullanıcıya ait), root'un git işlemleri
# (başarılı ya da hatalı çıkış fark etmez) sahipliği bozmasın diye çıkışta sahibine geri verilir.
# data/ ve .env budanır: hiçbir zaman chown edilmez (data/ altında servis bazlı sahipler var).
CLONE_UID="" CLONE_GID=""
restore_clone_ownership() {
  local rc=$?
  trap - EXIT
  run find "$KYR_DIR" -mindepth 1 \( -path "$KYR_DIR/data" -o -path "$KYR_DIR/.env" \) -prune \
    -o -exec chown -h "$CLONE_UID:$CLONE_GID" '{}' + || true
  exit "$rc"
}

register_ownership_trap() {
  CLONE_UID=$(stat -c %u "$KYR_DIR") CLONE_GID=$(stat -c %g "$KYR_DIR")
  [ "$CLONE_UID" -ne 0 ] || return 0
  trap restore_clone_ownership EXIT
}

kgit() { git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" "$@"; }

# Adım 4: klonla veya güncelle (reset/clean yok)
clone_repo() {
  step 4 "Repo klonlama/güncelleme ($KYR_DIR)"
  local url
  url=$(alias_url)
  if [ -d "$KYR_DIR/.git" ]; then
    # root olarak, sahip farkı için safe.directory ile (deploy key root'un ~/.ssh'ında olduğundan sahip kullanıcıya geçilmez).
    local current
    current=$(kgit remote get-url origin 2>/dev/null || true)
    if [ "${current/@$SSH_ALIAS:/@github.com:}" != "$REPO_URL" ]; then
      die "$KYR_DIR başka bir repoya ait (origin: ${current:-yok}); dokunulmadı"
    fi
    register_ownership_trap
    if [ -n "$(kgit status --porcelain)" ]; then
      die "$KYR_DIR içinde commit edilmemiş değişiklikler var; güncelleme yapılmadı. Değişiklikleri commit/stash edip betiği yeniden çalıştırın"
    fi
    kgit rev-parse --abbrev-ref '@{u}' >/dev/null 2>&1 \
      || die "$KYR_DIR içindeki dalın upstream'i yok; güncelleme yapılmadı ('git branch --set-upstream-to=origin/<dal>' ile ayarlayın)"
    if [ "$current" != "$url" ]; then
      run git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" remote set-url origin "$url"
    fi
    run git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" pull --ff-only
  elif [ -e "$KYR_DIR" ] && [ -n "$(ls -A "$KYR_DIR" 2>/dev/null || true)" ]; then
    die "$KYR_DIR boş değil ve bir git reposu değil; dokunulmadı"
  else
    run git clone "$url" "$KYR_DIR"
  fi
}

# Adım 5: sysctl
install_sysctl() {
  step 5 "UDP tampon ayarları (sysctl)"
  run ln -sf "$KYR_DIR/deploy/host/99-kyr-analyzer.conf" /etc/sysctl.d/99-kyr-analyzer.conf
  run sysctl --system
}

# env_get <dosya> <anahtar>: .env değerini (tek/çift tırnaksız) yazar.
env_get() {
  local v
  v=$(grep -m1 "^$2=" "$1" 2>/dev/null | cut -d= -f2- || true)
  v=${v#\'}; v=${v%\'}; v=${v#\"}; v=${v%\"}
  printf '%s' "$v"
}

# Adım 6: .env (mevcut olana asla dokunulmaz, sırlar yazdırılmaz)
configure_env() {
  local dir=${1:-$KYR_DIR}
  step 6 ".env yapılandırması"
  if [ -f "$dir/.env" ]; then
    log ".env zaten var; mevcut değerlere dokunulmadı."
    ensure_tls_env "$dir/.env"
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + cp .env.example .env; CLICKHOUSE_PASSWORD rastgele (openssl rand -hex 16 eşdeğeri) atanır; chmod 600\n'
    ensure_tls_env "$dir/.env"
    return 0
  fi
  if [ -n "$(ls -A "$dir/data/clickhouse" 2>/dev/null || true)" ]; then
    warn "UYARI: data/clickhouse dolu ama .env yok; yeni CLICKHOUSE_PASSWORD mevcut veritabanıyla uyuşmayabilir (eski .env'i geri yükleyin)."
  fi
  local pw
  pw=$(rand_hex 16)
  ( umask 077; sed "s/^CLICKHOUSE_PASSWORD=.*/CLICKHOUSE_PASSWORD=$pw/" "$dir/.env.example" > "$dir/.env" )
  if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then chown "$SUDO_USER": "$dir/.env"; fi
  ensure_tls_env "$dir/.env"
  log ".env oluşturuldu (CLICKHOUSE_PASSWORD rastgele üretildi)."
}

# Adım 7: yönetici parolası → bcrypt hash → .env (make admin-password ile aynı yöntem)
set_admin_password() {
  step 7 "Yönetici parolası"
  local envf="$KYR_DIR/.env"
  if [ "$DRY_RUN" -eq 0 ] && [ -n "$(env_get "$envf" KYR_ADMIN_PASSWORD_HASH)" ]; then
    log "KYR_ADMIN_PASSWORD_HASH zaten ayarlı; dokunulmadı."
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    log "  + parola: TTY varsa iki kez sorulur (read -s); yoksa KYR_ADMIN_PASSWORD veya rastgele üretilir"
    run_in "$KYR_DIR" docker compose build api
    log "  + parola stdin'den: docker compose run --rm --no-deps -T --entrypoint /api api hash-password"
    log "  + hash .env'e KYR_ADMIN_PASSWORD_HASH='...' (tek tırnaklı) olarak yazılır"
    return 0
  fi

  local pw="" pw2=""
  if [ -t 0 ]; then
    while [ -z "$pw" ]; do
      read -r -s -p "Yönetici parolası: " pw || die "girdi alınamadı"; echo
      read -r -s -p "Yönetici parolası (tekrar): " pw2 || die "girdi alınamadı"; echo
      if [ -z "$pw" ]; then
        warn "parola boş olamaz"
      elif [ "$pw" != "$pw2" ]; then
        warn "parolalar eşleşmiyor"
        pw=""
      fi
    done
  elif [ -n "${KYR_ADMIN_PASSWORD:-}" ]; then
    pw=$KYR_ADMIN_PASSWORD
    unset KYR_ADMIN_PASSWORD
  else
    pw=$(rand_hex 10)
    GENERATED_PASSWORD=$pw
  fi

  (cd "$KYR_DIR" && docker compose build api)
  local hash
  hash=$(cd "$KYR_DIR" && printf '%s\n' "$pw" | docker compose run --rm --no-deps -T --entrypoint /api api hash-password) \
    || die "parola hash'lenemedi"
  pw="" pw2=""
  [[ "$hash" == \$2* ]] || die "beklenmeyen hash çıktısı"
  local rest
  rest=$(grep -v '^KYR_ADMIN_PASSWORD_HASH=' "$envf" || true)
  {
    [ -z "$rest" ] || printf '%s\n' "$rest"
    printf "KYR_ADMIN_PASSWORD_HASH='%s'\n" "$hash"
  } > "$envf"
  log ".env güncellendi (KYR_ADMIN_PASSWORD_HASH)."
  if [ -n "$GENERATED_PASSWORD" ]; then
    log ""
    log "################################################################"
    log "BU PAROLAYI ŞİMDİ KAYDEDİN (yalnızca hash saklanır, kurtarılamaz)"
    log "  Kullanıcı: $(env_get "$envf" KYR_ADMIN_USER)"
    log "  Parola   : $GENERATED_PASSWORD"
    log "################################################################"
  fi
}

# Adım 8: veri dizinleri ve sahiplik
# clickhouse: uid 101; collector ve api: compose'ta user "1000:1000"; caddy (web) root çalışır.
prepare_data_dirs() {
  step 8 "Veri dizinleri ve sahiplik"
  local d="$KYR_DIR/data"
  run mkdir -p "$d/clickhouse" "$d/spool" "$d/caddy" "$d/logs" "$d/logs/clickhouse"
  run chown 101:101 "$d/clickhouse" "$d/logs/clickhouse"
  run chown 1000:1000 "$d/spool"
  # Ajan dizini: requests/ yalnızca API'nin UID'ine yazılabilir; status.json, jobs/, exports/ ajanındır (root).
  run mkdir -p "$d/agent/requests" "$d/agent/jobs" "$d/agent/exports"
  run chmod 0755 "$d/agent" "$d/agent/requests" "$d/agent/jobs" "$d/agent/exports"
  run chown "$API_UID:$API_UID" "$d/agent/requests"
  # IP veritabanı (DB-IP Lite) dosyaları: yalnız API yazar.
  run mkdir -p "$d/geoip"
  run chown "$API_UID:$API_UID" "$d/geoip"
  # Uyarı ayarları (config.json, sırlar içerir): yalnız API okur/yazar.
  run mkdir -p "$d/alerts"
  run chown "$API_UID:$API_UID" "$d/alerts"
  run chmod 0700 "$d/alerts"
}

# agent.env yazar (mevcut olana dokunulmaz). Git kullanıcısı = klonun sahibi (root'a ait klonda root).
write_agent_env() {
  if [ -f "$AGENT_ENV_FILE" ]; then
    log "$AGENT_ENV_FILE zaten var; dokunulmadı."
    return 0
  fi
  local git_user=root
  if [ "$DRY_RUN" -eq 0 ] && [ -d "$KYR_DIR" ]; then git_user=$(stat -c %U "$KYR_DIR"); fi
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + %s yazılır (KYR_DIR=%s, KYR_BRANCH=main, KYR_GIT_USER=klon sahibi, KYR_API_UID=%s)\n' "$AGENT_ENV_FILE" "$KYR_DIR" "$API_UID"
    return 0
  fi
  install -d -m 0755 "$(dirname "$AGENT_ENV_FILE")"
  sed -e "s#^KYR_DIR=.*#KYR_DIR=$KYR_DIR#" \
      -e "s#^KYR_GIT_USER=.*#KYR_GIT_USER=$git_user#" \
      -e "s#^KYR_API_UID=.*#KYR_API_UID=$API_UID#" \
      "$KYR_DIR/deploy/host/agent.env.example" > "$AGENT_ENV_FILE"
  chmod 0644 "$AGENT_ENV_FILE"
  log "$AGENT_ENV_FILE yazıldı (git kullanıcısı: $git_user)."
}

# Adım 9: conntrack zamanlayıcısı ve host ajanı (birim dosyaları KYR_DIR'e göre uyarlanır)
install_conntrack_timer() {
  step 9 "conntrack temizleme zamanlayıcısı ve host ajanı"
  local src="$KYR_DIR/deploy/host" u
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + %s/kyr-conntrack-fix.{service,timer} -> /etc/systemd/system/ (yol: %s)\n' "$src" "$KYR_DIR"
    printf '  + %s/kyr-agent{.service,.path} ve kyr-agent-check.{service,timer} -> /etc/systemd/system/ (<KYR_DIR> -> %s)\n' "$src" "$KYR_DIR"
  else
    sed "s#/opt/kyr-analyzer#$KYR_DIR#g" "$src/kyr-conntrack-fix.service" > /etc/systemd/system/kyr-conntrack-fix.service
    cp "$src/kyr-conntrack-fix.timer" /etc/systemd/system/kyr-conntrack-fix.timer
    for u in kyr-agent.service kyr-agent.path kyr-agent-check.service kyr-agent-check.timer; do
      sed "s#<KYR_DIR>#$KYR_DIR#g" "$src/$u" > "/etc/systemd/system/$u"
    done
  fi
  write_agent_env
  run systemctl daemon-reload
  run systemctl enable --now kyr-conntrack-fix.timer
  run systemctl enable --now kyr-agent.path kyr-agent-check.timer
}

# Adım 10: build + up + conntrack temizliği
start_stack() {
  step 10 "İmajları derle ve yığını başlat"
  run_in "$KYR_DIR" docker compose build
  run_in "$KYR_DIR" docker compose up -d --wait
  if [ "$DRY_RUN" -eq 1 ]; then
    run bash "$KYR_DIR/deploy/host/kyr-conntrack-fix.sh"
  else
    bash "$KYR_DIR/deploy/host/kyr-conntrack-fix.sh" || true
  fi
}

# Adım 11: özet
print_summary() {
  step 11 "Özet"
  local envf="$KYR_DIR/.env" ip web user udp tcp rel
  ip=$(hostname -I 2>/dev/null | awk '{print $1}')
  web=$(env_get "$envf" WEB_PORT);                 web=${web:-80}
  user=$(env_get "$envf" KYR_ADMIN_USER);          user=${user:-admin}
  udp=$(env_get "$envf" SYSLOG_UDP_PORT);          udp=${udp:-514}
  tcp=$(env_get "$envf" SYSLOG_TCP_PORT);          tcp=${tcp:-514}
  rel=$(env_get "$envf" SYSLOG_TCP_RELIABLE_PORT); rel=${rel:-601}
  log "Kurulum tamamlandı."
  local tls tlsdom tlsport
  tls=$(env_get "$envf" KYR_TLS_MODE); tls=${tls:-off}
  tlsdom=$(env_get "$envf" KYR_TLS_DOMAIN)
  tlsport=$(env_get "$envf" WEB_TLS_PORT); tlsport=${tlsport:-443}
  if [ "$tls" = off ]; then
    log "  Panel        : http://${ip:-<sunucu-ip>}:${web}"
  else
    log "  Panel        : https://${tlsdom:-${ip:-<sunucu-ip>}}$([ "$tlsport" = 443 ] || printf ':%s' "$tlsport")  (TLS: $tls)"
  fi
  log "  Kullanıcı    : $user"
  if [ -n "$GENERATED_PASSWORD" ]; then
    log "  Parola       : $GENERATED_PASSWORD   (rastgele üretildi; adım 7'de de gösterilmişti, kaydedin)"
  fi
  log "  Syslog       : UDP $udp, TCP $tcp, TCP reliable $rel"
  log "  FortiGate ayarı: $KYR_DIR/docs/fortigate-setup.md"
}

main() {
  parse_args "$@"
  preflight
  install_packages
  setup_repo_access
  clone_repo
  install_sysctl
  configure_env
  set_admin_password
  prepare_data_dirs
  install_conntrack_timer
  start_stack
  print_summary
}

# Kaynak olarak yüklendiğinde (test) main çalışmaz.
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  main "$@"
fi
