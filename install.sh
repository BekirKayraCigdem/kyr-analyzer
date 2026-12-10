#!/usr/bin/env bash
# kyr-analyzer tek komutla kurulum betiği (Ubuntu 22.04 / 24.04).
#
# Kullanım:
#   sudo bash install.sh git@github.com:<kullanici>/<repo>.git [--dry-run] [--no-docker-install]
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
# GitHub'ın yayımladığı ed25519 host anahtarı (ilk bağlantıda körü körüne güvenmemek için sabitlendi).
# Kaynak: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints
GITHUB_HOST_KEY='github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl'

DRY_RUN=0
DOCKER_INSTALL=1
REPO_URL=""
CODENAME=""
GENERATED_PASSWORD=""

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
  -h, --help            Bu yardım

Ortam: KYR_REPO, KYR_DIR (varsayılan /opt/kyr-analyzer), KYR_ADMIN_PASSWORD
USAGE
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --dry-run) DRY_RUN=1 ;;
      --no-docker-install) DOCKER_INSTALL=0 ;;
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
  for pkg in git make conntrack ca-certificates curl openssl; do
    if ! dpkg -s "$pkg" >/dev/null 2>&1; then missing+=("$pkg"); fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    run apt-get update
    run apt-get install -y "${missing[@]}"
  else
    log "Temel paketler zaten kurulu."
  fi

  if [ "$DOCKER_INSTALL" -eq 0 ]; then
    log "--no-docker-install: Docker kurulumu atlandı."
    return 0
  fi
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    log "Docker ve compose plugin zaten kurulu."
    return 0
  fi
  local arch
  arch=$(dpkg --print-architecture 2>/dev/null || echo amd64)
  run install -m 0755 -d /etc/apt/keyrings
  run curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  run chmod a+r /etc/apt/keyrings/docker.asc
  write_file /etc/apt/sources.list.d/docker.list \
    "deb [arch=$arch signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $CODENAME stable"
  run apt-get update
  run apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
    run usermod -aG docker "$SUDO_USER"
  fi
  run systemctl enable --now docker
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

  if [ -f "$cfg" ] && grep -q "^Host $SSH_ALIAS\$" "$cfg"; then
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
    printf '%s\n' "$GITHUB_HOST_KEY" >> "$known"
    chmod 600 "$known"
  fi

  local url
  url=$(alias_url)
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + git ls-remote %q (başarısız olursa public key yazdırılır, Enter beklenir, en çok 3 deneme)\n' "$url"
    return 0
  fi
  local attempt
  for attempt in 1 2 3; do
    if git ls-remote "$url" >/dev/null 2>&1; then
      log "Repo erişimi doğrulandı."
      return 0
    fi
    log ""
    log "Repoya erişilemedi (deneme $attempt/3). Aşağıdaki public key'i GitHub'a ekleyin:"
    log "----------------------------------------------------------------"
    cat "$DEPLOY_KEY.pub"
    log "----------------------------------------------------------------"
    log "GitHub repo → Settings → Deploy keys → Add (yazma izni gerekmez)"
    if [ "$attempt" -lt 3 ]; then
      [ -t 0 ] || die "etkileşimli terminal yok; anahtarı ekleyip betiği yeniden çalıştırın"
      read -r -p "Eklediğinizde Enter'a basın... " _
    fi
  done
  die "repo erişimi sağlanamadı; deploy key'i ekleyip betiği yeniden çalıştırın"
}

# git@github.com:o/r.git -> git@github-kyr:o/r.git
alias_url() { printf '%s' "${REPO_URL/@github.com:/@$SSH_ALIAS:}"; }

# Adım 4: klonla veya güncelle (reset/clean yok)
clone_repo() {
  step 4 "Repo klonlama/güncelleme ($KYR_DIR)"
  local url
  url=$(alias_url)
  if [ -d "$KYR_DIR/.git" ]; then
    local current
    current=$(git -C "$KYR_DIR" remote get-url origin 2>/dev/null || true)
    if [ "$current" != "$url" ] && [ "$current" != "$REPO_URL" ]; then
      die "$KYR_DIR başka bir repoya ait (origin: ${current:-yok}); dokunulmadı"
    fi
    run git -C "$KYR_DIR" pull --ff-only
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
    log ".env zaten var; dokunulmadı."
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + cp .env.example .env; CLICKHOUSE_PASSWORD rastgele (openssl rand -hex 16 eşdeğeri) atanır; chmod 600\n'
    return 0
  fi
  local pw
  pw=$(rand_hex 16)
  ( umask 077; sed "s/^CLICKHOUSE_PASSWORD=.*/CLICKHOUSE_PASSWORD=$pw/" "$dir/.env.example" > "$dir/.env" )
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
      read -r -s -p "Yönetici parolası: " pw; echo
      read -r -s -p "Yönetici parolası (tekrar): " pw2; echo
      if [ -z "$pw" ]; then
        warn "parola boş olamaz"
      elif [ "$pw" != "$pw2" ]; then
        warn "parolalar eşleşmiyor"
        pw=""
      fi
    done
  elif [ -n "${KYR_ADMIN_PASSWORD:-}" ]; then
    pw=$KYR_ADMIN_PASSWORD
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
}

# Adım 8: veri dizinleri ve sahiplik
# clickhouse: uid 101; collector ve api: compose'ta user "1000:1000"; caddy (web) root çalışır.
prepare_data_dirs() {
  step 8 "Veri dizinleri ve sahiplik"
  local d="$KYR_DIR/data"
  run mkdir -p "$d/clickhouse" "$d/spool" "$d/caddy" "$d/logs" "$d/logs/clickhouse"
  run chown 101:101 "$d/clickhouse" "$d/logs/clickhouse"
  run chown 1000:1000 "$d/spool"
}

# Adım 9: conntrack zamanlayıcısı (birim dosyası KYR_DIR'e göre uyarlanır)
install_conntrack_timer() {
  step 9 "conntrack temizleme zamanlayıcısı"
  local src="$KYR_DIR/deploy/host"
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + %s/kyr-conntrack-fix.{service,timer} -> /etc/systemd/system/ (yol: %s)\n' "$src" "$KYR_DIR"
  else
    sed "s#/opt/kyr-analyzer#$KYR_DIR#g" "$src/kyr-conntrack-fix.service" > /etc/systemd/system/kyr-conntrack-fix.service
    cp "$src/kyr-conntrack-fix.timer" /etc/systemd/system/kyr-conntrack-fix.timer
  fi
  run systemctl daemon-reload
  run systemctl enable --now kyr-conntrack-fix.timer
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
  log "  Panel        : http://${ip:-<sunucu-ip>}:${web}"
  log "  Kullanıcı    : $user"
  if [ -n "$GENERATED_PASSWORD" ]; then
    log "  Parola       : $GENERATED_PASSWORD   (rastgele üretildi, yalnızca bir kez gösterilir; girişten sonra saklayın)"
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
