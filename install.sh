#!/usr/bin/env bash
# kyr-analyzer tek komutla kurulum betiği (Ubuntu 22.04 / 24.04, amd64/arm64) — Docker kullanmaz.
#
# Tek komut (herkese açık repo, token gerekmez):
#   curl -fsSL https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh | sudo bash
#
# Özel repo (salt okunur fine-grained GitHub token ile; token gizli okunur, komut satırına,
# kabuk geçmişine ve sudo günlüğüne girmez; betiğe stdin üzerinden aktarılır):
#   read -rsp "GitHub token: " T && echo && { printf 'KYR_GITHUB_TOKEN=%s\n' "$T"; curl -fsSL \
#     -H @<(printf 'Authorization: Bearer %s\n' "$T") \
#     https://raw.githubusercontent.com/BekirKayraCigdem/kyr-analyzer/main/install.sh; } | sudo bash; unset T
# Seçenek vermek için: ... | sudo bash -s -- --tls internal
# Token verilmezse ve repo özelse betik tokenı terminalden (/dev/tty) gizli olarak sorar.
#
# Diğer kullanımlar:
#   sudo bash install.sh [REPO] [seçenekler]
#     REPO: https://github.com/<kullanici>/<repo>.git (varsayılan: BekirKayraCigdem/kyr-analyzer)
#           git@github.com:<kullanici>/<repo>.git     (deploy key akışı: anahtar üretilir, GitHub'a eklenir)
#           /yerel/yol veya file:///yerel/yol        (test: yerel bir git deposundan kurar)
#
# Ortam değişkenleri:
#   KYR_GITHUB_TOKEN    özel repo için token (yalnız root okuyabilen /etc/kyr-analyzer/git-credentials'a yazılır).
#                       DİKKAT: "sudo KYR_GITHUB_TOKEN=... bash" biçimi tokenı sudo günlüğüne (auth.log/journal)
#                       yazar; yukarıdaki stdin biçimini ya da terminal istemini kullanın.
#   KYR_REPO            repo adresi ($1 yerine)
#   KYR_BRANCH          izlenen dal (--branch yerine; varsayılan main)
#   KYR_DIR             kod dizini (varsayılan /opt/kyr-analyzer)
#   KYR_ADMIN_PASSWORD  TTY yokken yönetici parolası (yoksa rastgele üretilir ve bir kez gösterilir)
#   KYR_OS_RELEASE      os-release dosya yolu (test için)
#   KYR_SSH_DIR         ssh dizini (varsayılan /root/.ssh; deploy key akışı)
#
# Kurulan: ClickHouse 26.3 (resmi apt deposu, sürüm sabitli), Caddy 2 (resmi apt deposu), derleme için
# Go ve Node.js (SHA-256 doğrulamalı arşivler, /usr/local), kyr-collector/kyr-api systemd servisleri
# (kyr kullanıcısı), host ajanı (panelden güncelleme/yedek) ve kyr-admin komutu.
#
# Her adım idempotenttir: kurulu sunucuda yeniden çalıştırmak yalnızca günceller/onarır; veriyi silmez,
# mevcut kyr.env/agent.env/users.d parolalarını yeniden üretmez veya ezmez (git reset/clean yok).
set -euo pipefail

TOTAL_STEPS=12
KYR_DIR="${KYR_DIR:-/opt/kyr-analyzer}"
KYR_ETC="${KYR_ETC:-/etc/kyr-analyzer}"
KYR_LIB="${KYR_LIB:-/usr/local/lib/kyr-analyzer}"
KYR_DATA="${KYR_DATA:-/var/lib/kyr-analyzer}"
KYR_CACHE="${KYR_CACHE:-/var/cache/kyr-analyzer}"
CH_ETC="${KYR_CH_ETC:-/etc/clickhouse-server}"
OS_RELEASE="${KYR_OS_RELEASE:-/etc/os-release}"
SSH_DIR="${KYR_SSH_DIR:-/root/.ssh}"
ENV_FILE="$KYR_ETC/kyr.env"
AGENT_ENV_FILE="$KYR_ETC/agent.env"
TEST_ENV_FILE="$KYR_ETC/test.env"
CRED_FILE="$KYR_ETC/git-credentials"
DEPLOY_KEY="$SSH_DIR/kyr_deploy"
SSH_ALIAS="github-kyr"
SERVICE_USER=kyr
BUILD_USER=kyr-build
DEFAULT_REPO="https://github.com/BekirKayraCigdem/kyr-analyzer.git"
APT_OPTS=(-o DPkg::Lock::Timeout=300)
KEYRINGS=/etc/apt/keyrings

# --- Sabitlenmiş sürümler ve doğrulama değerleri ----------------------------------
# ClickHouse: resmi depo, 26.3.* (preferences.d ile sabit + apt-mark hold). Anahtar parmak izi doğrulanır.
CH_SERIES=26.3
CH_KEY_URL=https://packages.clickhouse.com/rpm/lts/repodata/repomd.xml.key
CH_KEY_FPR=3A9EA1193A97B548BE1457D48919F6BD2B48D754
CH_PACKAGES=(clickhouse-server clickhouse-client clickhouse-common-static)
# Caddy 2: resmi Cloudsmith deposu.
CADDY_KEY_URL=https://dl.cloudsmith.io/public/caddy/stable/gpg.key
CADDY_KEY_FPR=65760C51EDEA2017CEA2CA15155B6D79CA56EA34
# Go: backend/go.mod "go 1.27" satırının en son yaması (go.dev/dl SHA-256 değerleri).
GO_VERSION=1.27.5
GO_SHA256_amd64=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
GO_SHA256_arm64=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
# Node.js 22 LTS (yalnız web derlemesi; sürümün SHASUMS256.txt dosyasıyla doğrulanır).
NODE_VERSION=22.24.0
GOROOT_DIR=/usr/local/go
NODE_DIR=/usr/local/lib/nodejs
# GitHub'ın yayımladığı ed25519 host anahtarı (deploy key akışı; ilk bağlantıda körü körüne güvenmemek için).
# Kaynak: https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints
GITHUB_HOST_KEY='github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl'

DRY_RUN=0
DEV=0
INTERACTIVE=0
REPO_URL=""
REPO_EXPLICIT=0
REPO_KIND=""
BRANCH="${KYR_BRANCH:-main}"
CODENAME=""
ARCH=""
GITHUB_TOKEN=""
NEW_TOKEN=0
KYR_TTY="${KYR_TTY:-/dev/tty}"   # token istemi (test: dosya yolu)
GENERATED_PASSWORD=""
RELEASE_SHA=""
TLS_MODE=off
TLS_DOMAIN=""
TLS_EMAIL=""
CH_RESTART=0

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

# run_ok: run gibi, ama hata betiği durdurmaz.
run_ok() {
  if [ "$DRY_RUN" -eq 1 ]; then run "$@"; else "$@" || true; fi
}

# note: --dry-run'da yapılacak işi açıklar.
note() { printf '  + %s\n' "$*"; }

# write_file <yol> <mod> <içerik>: dosyayı atomik yazar; --dry-run'da yalnızca gösterir (sırlar için kullanmayın).
write_file() {
  if [ "$DRY_RUN" -eq 1 ]; then
    printf '  + yaz %q (%s): %s\n' "$1" "$2" "$3"
  else
    install -d -m 0755 "$(dirname "$1")"
    printf '%s\n' "$3" > "$1.tmp"
    chmod "$2" "$1.tmp"
    mv -f "$1.tmp" "$1"
  fi
}

rand_hex() { # rand_hex <bayt>
  od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'
}

sha256_of() { printf '%s' "$1" | sha256sum | cut -d' ' -f1; }

usage() {
  cat <<USAGE
Kullanım: sudo bash install.sh [REPO] [seçenekler]
          curl ... install.sh | sudo bash -s -- [seçenekler]   (docs/teknik.md: "Kurulum (tek komut)")

REPO (varsayılan: $DEFAULT_REPO):
  https://github.com/<kullanici>/<repo>.git   (özel repo: token terminalden sorulur)
  git@github.com:<kullanici>/<repo>.git       (deploy key akışı)
  /yerel/yol | file:///yerel/yol              (test için yerel git deposu)

Seçenekler:
  --dry-run        Komutları çalıştırmadan yalnızca yazdırır (hiçbir şey yazılmaz)
  --tls MOD        HTTPS modu: off (varsayılan), internal (Caddy iç CA), acme (Let's Encrypt)
  --domain AD      internal/acme için alan adı (internal'da varsayılan: sunucunun ilk IP'si)
  --email EPOSTA   acme için Let's Encrypt e-postası
  --branch DAL     izlenecek dal (varsayılan: main)
  --new-token      kayıtlı GitHub tokenını yenisiyle değiştirir (terminalden sorulur; süresi dolan token
                   için). Mevcut SSH klonunu https + token erişimine çevirir.
  --dev            Geliştirici kurulumu: kyr_test ClickHouse kullanıcısı (make test-integration),
                   gcc (go test -race) ve Go/Node PATH'e eklenir
  -h, --help       Bu yardım

Ortam: KYR_GITHUB_TOKEN, KYR_REPO, KYR_BRANCH, KYR_DIR (varsayılan /opt/kyr-analyzer), KYR_ADMIN_PASSWORD
USAGE
}

parse_args() {
  while [ $# -gt 0 ]; do
    case "$1" in
      --dry-run) DRY_RUN=1 ;;
      --dev) DEV=1 ;;
      --new-token) NEW_TOKEN=1 ;;
      --tls) [ $# -ge 2 ] || die "--tls için değer gerekli"; TLS_MODE=$2; shift ;;
      --domain) [ $# -ge 2 ] || die "--domain için değer gerekli"; TLS_DOMAIN=$2; shift ;;
      --email) [ $# -ge 2 ] || die "--email için değer gerekli"; TLS_EMAIL=$2; shift ;;
      --branch) [ $# -ge 2 ] || die "--branch için değer gerekli"; BRANCH=$2; shift ;;
      --no-docker-install) die "--no-docker-install kaldırıldı: kurulum artık Docker kullanmıyor" ;;
      -h|--help) usage; exit 0 ;;
      -*) usage >&2; die "bilinmeyen seçenek: $1" ;;
      *)
        [ -z "$REPO_URL" ] || die "birden fazla repo adresi verildi"
        REPO_URL=$1
        ;;
    esac
    shift
  done
  if [ -z "$REPO_URL" ] && [ -n "${KYR_REPO:-}" ]; then REPO_URL=$KYR_REPO; fi
  if [ -n "$REPO_URL" ]; then REPO_EXPLICIT=1; fi
  [[ "$BRANCH" =~ ^[A-Za-z0-9._/-]+$ ]] || die "geçersiz dal adı: '$BRANCH'"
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

# classify_repo: REPO_URL'i doğrular, REPO_KIND'ı (ssh|https|local) belirler, https'i .git ile normalleştirir.
classify_repo() {
  local u=$REPO_URL
  if [[ "$u" =~ ^git@github\.com:[A-Za-z0-9._-]+/[A-Za-z0-9._-]+\.git$ ]]; then
    REPO_KIND=ssh
  elif [[ "$u" =~ ^https://github\.com/[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]]; then
    REPO_KIND=https
    [[ "$u" == *.git ]] || REPO_URL="$u.git"
  elif [[ "$u" =~ ^(file://)?/[A-Za-z0-9._/-]+$ ]]; then
    REPO_KIND=local
  else
    die "geçersiz repo adresi: '$u' (beklenen: https://github.com/<kullanici>/<repo>.git, git@github.com:<kullanici>/<repo>.git veya yerel yol)"
  fi
}

# Adım 1: root, Ubuntu sürümü, mimari, systemd, repo adresi, token
preflight() {
  step 1 "Ön kontroller (root, Ubuntu sürümü, mimari, repo)"
  if [ "$DRY_RUN" -eq 0 ] && [ "$(id -u)" -ne 0 ]; then
    die "bu betik root olarak çalıştırılmalı: sudo bash install.sh"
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
  ARCH=$(dpkg --print-architecture 2>/dev/null || echo unknown)
  case "$ARCH" in
    amd64|arm64) ;;
    *) die "desteklenmeyen mimari: $ARCH (amd64 veya arm64)" ;;
  esac
  if [ "$DRY_RUN" -eq 0 ] && [ ! -d /run/systemd/system ]; then
    die "systemd çalışmıyor; kurulum systemd servisleri gerektirir"
  fi

  # Repo verilmediyse ve kod dizini zaten bir klonsa onun origin'i kullanılır (yeniden çalıştırma).
  if [ "$REPO_EXPLICIT" -eq 0 ]; then
    local origin=""
    if [ -d "$KYR_DIR/.git" ]; then origin=$(kgit remote get-url origin 2>/dev/null || true); fi
    if [ -n "$origin" ]; then
      REPO_URL=${origin/@$SSH_ALIAS:/@github.com:}
    else
      REPO_URL=$DEFAULT_REPO
    fi
  fi
  classify_repo

  # Token: ortamdan/stdin önekinden alınır, alt süreçlere aktarılmaz, asla yazdırılmaz.
  GITHUB_TOKEN=${KYR_GITHUB_TOKEN:-}
  unset KYR_GITHUB_TOKEN
  # Mevcut klon SSH ile bağlıysa (ör. eski kurulumun git@github-kyr: takma adı) ve token verildiyse
  # ya da --new-token istendiyse, klon https + token erişimine çevrilir (deploy key gerekmez).
  if [ "$REPO_EXPLICIT" -eq 0 ] && [ "$REPO_KIND" = ssh ] && { [ -n "$GITHUB_TOKEN" ] || [ "$NEW_TOKEN" -eq 1 ]; }; then
    REPO_URL="https://github.com/${REPO_URL#git@github.com:}"
    log "Mevcut SSH klonu https + token erişimine çevrilecek: $REPO_URL"
    classify_repo
  fi
  if [ -n "$GITHUB_TOKEN" ]; then
    validate_token
  elif [ "$NEW_TOKEN" -eq 1 ] && [ "$REPO_KIND" != https ]; then
    die "--new-token yalnız https://github.com/... repo adresiyle kullanılır"
  fi
  log "Ubuntu $version ($CODENAME, $ARCH), repo: $REPO_URL ($REPO_KIND), dal: $BRANCH, dizin: $KYR_DIR"
  [ "$DEV" -eq 0 ] || log "Geliştirici kurulumu (--dev)"
  [ "$DRY_RUN" -eq 1 ] || check_ports
}

# check_ports: 80/514/601 başka bir süreçteyse (ör. eski Docker yığını) uyarır.
check_ports() {
  command -v ss >/dev/null 2>&1 || return 0
  local line
  while IFS= read -r line; do
    case "$line" in
      *'"caddy"'*|*'"collector"'*) ;;
      *) warn "UYARI: port kullanımda: $line"
         warn "       Eski Docker kurulumu çalışıyorsa önce durdurun (docs/teknik.md: 'Docker kurulumundan geçiş')." ;;
    esac
  done < <(ss -Hlntup 2>/dev/null | awk '$5 ~ /:(80|443|514|601)$/' || true)
}

# Adım 2: temel paketler (kurulu olanlar atlanır)
install_base_packages() {
  step 2 "Temel paketler (git, make, curl, gnupg, python3 ...)"
  export DEBIAN_FRONTEND=noninteractive
  local pkg missing=() pkgs=(git make ca-certificates curl gnupg openssl openssh-client python3 tar xz-utils iproute2)
  [ "$DEV" -eq 0 ] || pkgs+=(gcc)
  for pkg in "${pkgs[@]}"; do
    if ! dpkg -s "$pkg" >/dev/null 2>&1; then missing+=("$pkg"); fi
  done
  if [ "${#missing[@]}" -gt 0 ]; then
    run apt-get "${APT_OPTS[@]}" update
    run apt-get "${APT_OPTS[@]}" install -y --no-install-recommends "${missing[@]}"
  else
    log "Temel paketler zaten kurulu."
  fi
}

# add_apt_key <url> <parmak-izi> <keyring>: anahtarı indirir, parmak izini doğrular, keyring'e yazar.
add_apt_key() {
  local url=$1 fpr=$2 keyring=$3 tmp got
  if [ -s "$keyring" ]; then
    log "Anahtar mevcut: $keyring"
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "curl $url -> parmak izi $fpr doğrulanır -> gpg --dearmor > $keyring"
    return 0
  fi
  tmp=$(mktemp)
  curl -fsSL --retry 3 "$url" -o "$tmp" || { rm -f "$tmp"; die "anahtar indirilemedi: $url"; }
  got=$(gpg --show-keys --with-colons "$tmp" 2>/dev/null | awk -F: '$1=="fpr"{print $10}')
  if ! grep -qx "$fpr" <<<"$got"; then
    rm -f "$tmp"
    die "anahtar parmak izi uyuşmuyor ($url): beklenen $fpr"
  fi
  install -d -m 0755 "$KEYRINGS"
  gpg --dearmor < "$tmp" > "$keyring.tmp"
  chmod 0644 "$keyring.tmp"
  mv -f "$keyring.tmp" "$keyring"
  rm -f "$tmp"
  log "Anahtar doğrulandı: $keyring ($fpr)"
}

# Adım 3: ClickHouse 26.3 (sabitli) ve Caddy depoları + paketleri
install_server_packages() {
  step 3 "ClickHouse $CH_SERIES ve Caddy (resmi apt depoları)"
  add_apt_key "$CH_KEY_URL" "$CH_KEY_FPR" "$KEYRINGS/clickhouse.gpg"
  add_apt_key "$CADDY_KEY_URL" "$CADDY_KEY_FPR" "$KEYRINGS/caddy-stable.gpg"
  local changed=0
  if ensure_file /etc/apt/sources.list.d/clickhouse.list 0644 \
      "deb [arch=$ARCH signed-by=$KEYRINGS/clickhouse.gpg] https://packages.clickhouse.com/deb stable main"; then changed=1; fi
  if ensure_file /etc/apt/sources.list.d/caddy-stable.list 0644 \
      "deb [signed-by=$KEYRINGS/caddy-stable.gpg] https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main"; then changed=1; fi
  if ensure_file /etc/apt/preferences.d/kyr-clickhouse 0644 "$(printf 'Package: %s\nPin: version %s.*\nPin-Priority: 1001' "${CH_PACKAGES[*]}" "$CH_SERIES")"; then changed=1; fi

  local ver need=()
  ver=$(dpkg-query -W -f='${Version}' clickhouse-server 2>/dev/null || true)
  if [ -n "$ver" ] && [[ "$ver" != "$CH_SERIES".* ]]; then
    die "clickhouse-server $ver kurulu; bu sürüm $CH_SERIES.* ister. Elle yükseltme/düşürme kararı verin, betik dokunmadı"
  fi
  local pkg
  for pkg in "${CH_PACKAGES[@]}" caddy; do
    dpkg -s "$pkg" >/dev/null 2>&1 || need+=("$pkg")
  done
  if [ "${#need[@]}" -gt 0 ]; then
    run apt-get "${APT_OPTS[@]}" update
    run apt-get "${APT_OPTS[@]}" install -y "${need[@]}" </dev/null   # postinst istemleri (default parolası) açılmaz
  elif [ "$changed" -eq 1 ]; then
    run apt-get "${APT_OPTS[@]}" update
  else
    log "ClickHouse ve Caddy zaten kurulu."
  fi
  run apt-mark hold "${CH_PACKAGES[@]}"
}

# ensure_file <yol> <mod> <içerik>: içerik farklıysa yazar; değiştiyse 0, aynıysa 1.
ensure_file() {
  if [ -f "$1" ] && [ "$(cat "$1")" = "$3" ]; then return 1; fi
  write_file "$1" "$2" "$3"
  return 0
}

# Adım 4: Go ve Node.js (derleme araçları; doğrulanmış arşivler)
install_toolchains() {
  step 4 "Derleme araçları (Go $GO_VERSION, Node.js $NODE_VERSION)"
  install_go
  install_node
  if [ "$DEV" -eq 1 ]; then
    write_file /etc/profile.d/kyr-dev.sh 0644 "export PATH=\"\$PATH:$GOROOT_DIR/bin:$NODE_DIR/bin\""
  fi
}

install_go() {
  local cur want="go$GO_VERSION" sha tmp
  cur=$("$GOROOT_DIR/bin/go" env GOVERSION 2>/dev/null || true)
  if [ "$cur" = "$want" ]; then log "Go zaten kurulu: $cur"; return 0; fi
  if [ "$ARCH" = arm64 ]; then sha=$GO_SHA256_arm64; else sha=$GO_SHA256_amd64; fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "https://go.dev/dl/$want.linux-$ARCH.tar.gz indirilir, SHA-256 $sha doğrulanır, $GOROOT_DIR'e açılır"
    return 0
  fi
  tmp=$(mktemp -d)
  curl -fsSL --retry 3 "https://go.dev/dl/$want.linux-$ARCH.tar.gz" -o "$tmp/go.tgz" || die "Go indirilemedi"
  printf '%s  %s\n' "$sha" "$tmp/go.tgz" | sha256sum -c --quiet - || die "Go arşivi SHA-256 doğrulaması başarısız"
  tar -C "$tmp" -xzf "$tmp/go.tgz"
  rm -rf "$GOROOT_DIR.old"
  if [ -d "$GOROOT_DIR" ]; then mv "$GOROOT_DIR" "$GOROOT_DIR.old"; fi
  mv "$tmp/go" "$GOROOT_DIR"
  rm -rf "$GOROOT_DIR.old" "$tmp"
  log "Go kuruldu: $("$GOROOT_DIR/bin/go" env GOVERSION)${cur:+ (önceki: $cur)}"
}

install_node() {
  local cur want="v$NODE_VERSION" narch file base tmp
  cur=$("$NODE_DIR/bin/node" --version 2>/dev/null || true)
  if [ "$cur" = "$want" ]; then log "Node.js zaten kurulu: $cur"; return 0; fi
  if [ "$ARCH" = arm64 ]; then narch=arm64; else narch=x64; fi
  file="node-$want-linux-$narch.tar.xz"
  base="https://nodejs.org/dist/$want"
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$base/$file indirilir, $base/SHASUMS256.txt ile doğrulanır, $NODE_DIR'e açılır"
    return 0
  fi
  tmp=$(mktemp -d)
  curl -fsSL --retry 3 "$base/SHASUMS256.txt" -o "$tmp/SHASUMS256.txt" || die "Node.js SHASUMS256.txt indirilemedi"
  curl -fsSL --retry 3 "$base/$file" -o "$tmp/$file" || die "Node.js indirilemedi"
  grep -E "^[0-9a-f]{64}  $file\$" "$tmp/SHASUMS256.txt" > "$tmp/sum" || die "SHASUMS256.txt'de $file yok"
  (cd "$tmp" && sha256sum -c --quiet sum) || die "Node.js arşivi SHA-256 doğrulaması başarısız"
  mkdir -p "$tmp/node"
  tar -C "$tmp/node" --strip-components=1 -xJf "$tmp/$file"
  install -d -m 0755 "$(dirname "$NODE_DIR")"
  rm -rf "$NODE_DIR.old"
  if [ -d "$NODE_DIR" ]; then mv "$NODE_DIR" "$NODE_DIR.old"; fi
  mv "$tmp/node" "$NODE_DIR"
  chown -R root:root "$NODE_DIR"
  rm -rf "$NODE_DIR.old" "$tmp"
  log "Node.js kuruldu: $("$NODE_DIR/bin/node" --version)${cur:+ (önceki: $cur)}"
}

# Adım 5: sistem kullanıcıları ve dizinler
prepare_users_dirs() {
  step 5 "Sistem kullanıcıları ($SERVICE_USER, $BUILD_USER) ve dizinler"
  if id "$SERVICE_USER" >/dev/null 2>&1; then
    log "Kullanıcı mevcut: $SERVICE_USER"
  else
    run useradd --system --user-group --home-dir "$KYR_DATA" --no-create-home --shell /usr/sbin/nologin "$SERVICE_USER"
  fi
  if id "$BUILD_USER" >/dev/null 2>&1; then
    log "Kullanıcı mevcut: $BUILD_USER"
  else
    run useradd --system --user-group --home-dir "$KYR_CACHE" --no-create-home --shell /usr/sbin/nologin "$BUILD_USER"
  fi
  local d="$KYR_DATA"
  # Ajan dizini: requests/ yalnız servis kullanıcısına yazılabilir; status.json, jobs/, exports/ ajanındır (root).
  run install -d -m 0755 -o root -g root "$d" "$d/agent" "$d/agent/jobs"
  # exports/: indirilebilir tam veritabanı yedekleri; yalnız root ve servis grubu (API indirmeyi sunar).
  run install -d -m 0750 -o root -g "$SERVICE_USER" "$d/agent/exports"
  run install -d -m 0755 -o "$SERVICE_USER" -g "$SERVICE_USER" "$d/agent/requests"
  # spool: yazılmamış satırlar; geoip: DB-IP dosyaları; alerts: uyarı ayarları (sırlar, 0700).
  run install -d -m 0750 -o "$SERVICE_USER" -g "$SERVICE_USER" "$d/spool" "$d/geoip"
  run install -d -m 0700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$d/alerts"
  run install -d -m 0755 -o root -g root "$KYR_ETC" "$KYR_LIB" "$KYR_LIB/releases"
  run install -d -m 0755 -o "$BUILD_USER" -g "$BUILD_USER" "$KYR_CACHE"
}

# --- Repo erişimi -----------------------------------------------------------------------
kgit() { git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" "$@"; }

# git@github.com:o/r.git -> git@github-kyr:o/r.git
alias_url() { printf '%s' "${REPO_URL/@github.com:/@$SSH_ALIAS:}"; }

# clone_url: klonda kullanılacak adres (ssh'te takma ad, yerelde yol).
clone_url() {
  case "$REPO_KIND" in
    ssh) alias_url ;;
    local) printf '%s' "${REPO_URL#file://}" ;;
    *) printf '%s' "$REPO_URL" ;;
  esac
}

# same_origin <origin>: klonun origin'i istenen repo mu (ssh/https, ssh takma adı ve .git farkı yok sayılır).
same_origin() {
  local o=${1/@$SSH_ALIAS:/@github.com:} want=$REPO_URL
  o=${o%.git}; want=${want%.git}
  o=${o#file://}; want=${want#file://}
  # SSH ve https aynı GitHub reposudur (SSH klonu token erişimine çevrilebilir).
  o=${o/#git@github.com:/https:\/\/github.com\/}; want=${want/#git@github.com:/https:\/\/github.com\/}
  [ "$o" = "$want" ]
}

# validate_token: token karakter kümesi ve repo türü (token içeriği hiçbir mesajda yazdırılmaz).
validate_token() {
  [[ "$GITHUB_TOKEN" =~ ^[A-Za-z0-9_]+$ ]] || { GITHUB_TOKEN=""; die "GitHub token beklenmeyen karakter içeriyor"; }
  [ "$REPO_KIND" = https ] || { GITHUB_TOKEN=""; die "GitHub token yalnız https://github.com/... repo adresiyle kullanılır"; }
}

# repo_is_public: repo kimliksiz okunabiliyor mu (istem yok, sistem kimlik yardımcıları devre dışı).
repo_is_public() {
  GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=/bin/false timeout 60 \
    git -c credential.helper= ls-remote --heads "$(clone_url)" >/dev/null 2>&1
}

# obtain_token: token yoksa, kayıtlı kimlik yoksa (ya da --new-token) ve repo kimliksiz okunamıyorsa
# tokenı terminalden gizli olarak sorar. curl | sudo bash altında da çalışır (stdin boru, /dev/tty terminal).
obtain_token() {
  [ "$REPO_KIND" = https ] || return 0
  [ -z "$GITHUB_TOKEN" ] || return 0
  if [ -f "$CRED_FILE" ] && [ "$NEW_TOKEN" -eq 0 ]; then return 0; fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "repo özelse GitHub token terminalden gizli sorulur (komut satırına ve günlüklere girmez)"
    return 0
  fi
  if [ "$NEW_TOKEN" -eq 0 ] && repo_is_public; then
    log "Repo kimliksiz okunabiliyor; token gerekmiyor."
    return 0
  fi
  if ! { : <"$KYR_TTY"; } 2>/dev/null; then
    warn "UYARI: repo özel görünüyor ama token için terminal yok (docs/teknik.md: 'Kurulum (tek komut)')."
    return 0
  fi
  printf 'GitHub token (gizli; fine-grained, Contents: Read-only): ' >&2
  IFS= read -rs GITHUB_TOKEN <"$KYR_TTY" || GITHUB_TOKEN=""
  printf '\n' >&2
  [ -n "$GITHUB_TOKEN" ] || die "token girilmedi"
  validate_token
}

# setup_https_credentials: token verildiyse root'a özel kimlik dosyasına yazar (yazdırılmaz, argümana girmez).
setup_https_credentials() {
  [ "$REPO_KIND" = https ] || return 0
  obtain_token
  if [ -z "$GITHUB_TOKEN" ]; then
    if [ -f "$CRED_FILE" ]; then log "Kayıtlı GitHub kimliği kullanılacak: $CRED_FILE"; else log "Token verilmedi; repo herkese açık varsayılıyor."; fi
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$CRED_FILE yazılır (0600 root; token gösterilmez), git credential.helper=store ile kullanılır"
    return 0
  fi
  install -d -m 0755 "$KYR_ETC"
  ( umask 077; printf 'https://x-access-token:%s@github.com\n' "$GITHUB_TOKEN" > "$CRED_FILE.tmp" )
  chown root:root "$CRED_FILE.tmp"
  chmod 0600 "$CRED_FILE.tmp"
  mv -f "$CRED_FILE.tmp" "$CRED_FILE"
  GITHUB_TOKEN=""
  log "GitHub kimliği kaydedildi: $CRED_FILE (0600 root)"
}

# git_https: kimlik dosyası varsa onu kullanan git (sistem yardımcıları devre dışı, etkileşimli istem yok).
git_https() {
  if [ "$REPO_KIND" = https ] && [ -f "$CRED_FILE" ]; then
    GIT_TERMINAL_PROMPT=0 git -c credential.helper= -c credential.helper="store --file=$CRED_FILE" "$@"
  else
    GIT_TERMINAL_PROMPT=0 git "$@"
  fi
}

# Deploy key akışı: anahtar, ssh config, sabitlenmiş known_hosts, git ls-remote
setup_ssh_access() {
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
    note "$cfg dosyasına Host $SSH_ALIAS bloğu eklenir (IdentityFile $DEPLOY_KEY)"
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
    note "$known dosyasına sabitlenmiş GitHub ed25519 host anahtarı eklenir"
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
      [ "$INTERACTIVE" -eq 1 ] || die "etkileşimli terminal yok; anahtarı ekleyip betiği yeniden çalıştırın"
      read -r -p "Eklediğinizde Enter'a basın... " _ || die "girdi alınamadı"
    fi
  done
  die "repo erişimi sağlanamadı; deploy key'i ekleyip betiği yeniden çalıştırın"
}

# Klonun üst dizini root'a ait değilse (örn. geliştirici makinesinde kullanıcıya ait), root'un git
# işlemleri (başarılı ya da hatalı çıkış fark etmez) sahipliği bozmasın diye çıkışta sahibine geri verilir.
# data/ ve .env (eski Docker kurulumundan kalan) budanır: hiçbir zaman chown edilmez.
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

# Adım 6: repo erişimi ve klonlama/güncelleme (reset/clean yok)
clone_repo() {
  step 6 "Repo erişimi ve klonlama/güncelleme ($KYR_DIR)"
  case "$REPO_KIND" in
    ssh) setup_ssh_access ;;
    https) setup_https_credentials ;;
    local) log "Yerel repo: ${REPO_URL#file://}" ;;
  esac
  local url
  url=$(clone_url)
  if [ -d "$KYR_DIR/.git" ]; then
    local current
    current=$(kgit remote get-url origin 2>/dev/null || true)
    same_origin "$current" || die "$KYR_DIR başka bir repoya ait (origin: ${current:-yok}); dokunulmadı"
    register_ownership_trap
    if [ -n "$(GIT_OPTIONAL_LOCKS=0 kgit status --porcelain --untracked-files=no)" ]; then
      die "$KYR_DIR içinde commit edilmemiş değişiklikler var; güncelleme yapılmadı. Değişiklikleri commit/stash edip betiği yeniden çalıştırın"
    fi
    kgit rev-parse --abbrev-ref '@{u}' >/dev/null 2>&1 \
      || die "$KYR_DIR içindeki dalın upstream'i yok; güncelleme yapılmadı ('git branch --set-upstream-to=origin/<dal>' ile ayarlayın)"
    if [ "$current" != "$url" ]; then
      run git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" remote set-url origin "$url"
    fi
    if [ "$REPO_KIND" = https ] && { [ -f "$CRED_FILE" ] || [ "$DRY_RUN" -eq 1 ]; }; then
      run git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" config credential.helper "store --file=$CRED_FILE"
    fi
    if [ "$DRY_RUN" -eq 1 ]; then
      run git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" pull --ff-only
    else
      git_https -c safe.directory="$KYR_DIR" -C "$KYR_DIR" pull --ff-only \
        || die "git pull başarısız (ağ, kimlik veya ileri sarılamayan dal)"
    fi
  elif [ -e "$KYR_DIR" ] && [ -n "$(ls -A "$KYR_DIR" 2>/dev/null || true)" ]; then
    die "$KYR_DIR boş değil ve bir git reposu değil; dokunulmadı"
  else
    if [ "$DRY_RUN" -eq 1 ]; then
      run git clone --branch "$BRANCH" "$url" "$KYR_DIR"
    else
      if ! git_https clone --branch "$BRANCH" "$url" "$KYR_DIR"; then
        if [ "$REPO_KIND" = https ] && [ ! -f "$CRED_FILE" ]; then
          die "klonlanamadı. Repo özelse betiği terminalden çalıştırın (token sorulur) ya da docs/teknik.md 'Kurulum (tek komut)' komutunu kullanın"
        fi
        die "klonlanamadı ($REPO_URL, dal $BRANCH)"
      fi
      if [ "$REPO_KIND" = https ] && [ -f "$CRED_FILE" ]; then
        kgit config credential.helper "store --file=$CRED_FILE"
      fi
    fi
  fi
}

# --- Yapılandırma ------------------------------------------------------------------------
# env_get <dosya> <anahtar>: değeri (tek/çift tırnaksız) yazar.
env_get() {
  local v
  v=$(grep -m1 "^$2=" "$1" 2>/dev/null | cut -d= -f2- || true)
  v=${v#\'}; v=${v%\'}; v=${v#\"}; v=${v%\"}
  printf '%s' "$v"
}

env_has() { grep -q "^$2=" "$1" 2>/dev/null; }

# Docker kurulumundan (KYR_DIR/.env) taşınan anahtarlar.
IMPORT_KEYS=(CLICKHOUSE_PASSWORD DEVICE_DEFAULT_TZ KYR_ADMIN_USER KYR_ADMIN_PASSWORD_HASH KYR_TLS_MODE KYR_TLS_DOMAIN
  KYR_TLS_EMAIL KYR_SESSION_TTL KYR_COOKIE_SECURE KYR_QUERY_TIMEOUT KYR_BATCH_MAX_ROWS KYR_BATCH_MAX_WAIT
  KYR_QUEUE_SIZE KYR_SPOOL_MAX_BYTES KYR_STATS_INTERVAL WEB_PORT)

# set_env_key <dosya> <anahtar> <değer>: anahtarı değiştirir ya da ekler (sırlar yazdırılmaz).
set_env_key() {
  local f=$1 k=$2 v=$3 rest
  rest=$(grep -v "^$k=" "$f" || true)
  { [ -z "$rest" ] || printf '%s\n' "$rest"; printf '%s=%s\n' "$k" "$v"; } > "$f.tmp"
  chmod --reference="$f" "$f.tmp" 2>/dev/null || true
  chown --reference="$f" "$f.tmp" 2>/dev/null || true
  mv -f "$f.tmp" "$f"
}

# configure_env [örnek]: kyr.env yoksa örnekten üretir (rastgele CLICKHOUSE_PASSWORD, --tls değerleri,
# varsa eski .env'den taşınan değerler); varsa yalnız eksik anahtarları ekler. Mevcut değer asla ezilmez.
configure_env() {
  local example=${1:-$KYR_DIR/deploy/kyr.env.example} key line val old="$KYR_DIR/.env"
  if [ "$DRY_RUN" -eq 1 ]; then
    if [ -f "$ENV_FILE" ]; then
      note "$ENV_FILE mevcut; yalnız eksik anahtarlar eklenir (mevcut değerlere dokunulmaz)"
    else
      note "$ENV_FILE oluşturulur (root:$SERVICE_USER 0640): CLICKHOUSE_PASSWORD rastgele (32 hex), KYR_TLS_MODE=$TLS_MODE KYR_TLS_DOMAIN=$TLS_DOMAIN KYR_TLS_EMAIL=$TLS_EMAIL"
      note "eski Docker kurulumunun $old dosyası varsa CLICKHOUSE_PASSWORD, yönetici hash'i ve TLS ayarları taşınır"
    fi
    return 0
  fi
  [ -f "$example" ] || die "$example yok"
  if [ ! -f "$ENV_FILE" ]; then
    install -d -m 0755 "$(dirname "$ENV_FILE")"
    ( umask 077; cp "$example" "$ENV_FILE.tmp" )
    set_env_key "$ENV_FILE.tmp" CLICKHOUSE_PASSWORD "$(rand_hex 16)"
    set_env_key "$ENV_FILE.tmp" KYR_TLS_MODE "$TLS_MODE"
    set_env_key "$ENV_FILE.tmp" KYR_TLS_DOMAIN "$TLS_DOMAIN"
    set_env_key "$ENV_FILE.tmp" KYR_TLS_EMAIL "$TLS_EMAIL"
    if [ -f "$old" ]; then
      for key in "${IMPORT_KEYS[@]}"; do
        line=$(grep -m1 "^$key=" "$old" || true)
        [ -n "$line" ] || continue
        val=${line#*=}
        [ -n "$val" ] && [ "$val" != "''" ] || continue
        set_env_key "$ENV_FILE.tmp" "$key" "$val"
      done
      # Compose'un host port eşlemeleri (SYSLOG_*_PORT) doğrudan dinleme adreslerine çevrilir.
      local pk ak
      for pk in SYSLOG_UDP_PORT:KYR_UDP_ADDR SYSLOG_TCP_PORT:KYR_TCP_ADDR SYSLOG_TCP_RELIABLE_PORT:KYR_TCP_RELIABLE_ADDR; do
        ak=${pk#*:}; pk=${pk%%:*}
        val=$(grep -m1 "^$pk=" "$old" | cut -d= -f2- | tr -d "\"' " || true)
        [ -n "$val" ] || continue
        if [[ "$val" =~ ^[0-9]{1,5}$ ]]; then
          set_env_key "$ENV_FILE.tmp" "$ak" ":$val"
          log "Eski $pk=$val -> $ak=:$val"
        else
          warn "UYARI: eski $pk değeri anlaşılamadı ('$val'); $ak varsayılan kaldı"
        fi
      done
      log "Eski Docker kurulumunun $old değerleri taşındı (CLICKHOUSE_PASSWORD, yönetici, TLS, syslog portları)."
    fi
    mv -f "$ENV_FILE.tmp" "$ENV_FILE"
    log "$ENV_FILE oluşturuldu (CLICKHOUSE_PASSWORD rastgele üretildi veya taşındı)."
  else
    log "$ENV_FILE zaten var; mevcut değerlere dokunulmadı."
    [ -n "$(env_get "$ENV_FILE" CLICKHOUSE_PASSWORD)" ] || die "$ENV_FILE içinde CLICKHOUSE_PASSWORD yok; elle düzeltin"
    local cur
    cur=$(env_get "$ENV_FILE" KYR_TLS_MODE)
    if [ -n "$cur" ] && [ "$cur" != "$TLS_MODE" ] && [ "$TLS_MODE" != off ]; then
      warn "UYARI: kyr.env'de KYR_TLS_MODE=$cur; --tls $TLS_MODE uygulanmadı (değiştirmek için kyr.env'i düzenleyip: sudo make -C $KYR_DIR install-release)"
    fi
    # Eksik anahtarlar örnekten (TLS için bayraklardan) eklenir.
    while IFS= read -r line; do
      key=${line%%=*}
      env_has "$ENV_FILE" "$key" && continue
      case "$key" in
        KYR_TLS_MODE) val=$TLS_MODE ;;
        KYR_TLS_DOMAIN) val=$TLS_DOMAIN ;;
        KYR_TLS_EMAIL) val=$TLS_EMAIL ;;
        *) val=${line#*=} ;;
      esac
      printf '%s=%s\n' "$key" "$val" >> "$ENV_FILE"
      log "kyr.env'e eklendi: $key"
    done < <(grep -E '^[A-Z_]+=' "$example")
  fi
  if getent group "$SERVICE_USER" >/dev/null 2>&1; then chown root:"$SERVICE_USER" "$ENV_FILE"; fi
  chmod 0640 "$ENV_FILE"
}

# write_agent_env: agent.env yazar (mevcut olana dokunulmaz). Git kullanıcısı = klonun sahibi.
write_agent_env() {
  if [ -f "$AGENT_ENV_FILE" ]; then
    log "$AGENT_ENV_FILE zaten var; dokunulmadı."
    return 0
  fi
  local git_user=root
  if [ "$DRY_RUN" -eq 0 ] && [ -d "$KYR_DIR" ]; then git_user=$(stat -c %U "$KYR_DIR"); fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$AGENT_ENV_FILE yazılır (KYR_DIR=$KYR_DIR, KYR_BRANCH=$BRANCH, KYR_GIT_USER=klon sahibi, KYR_DATA_DIR=$KYR_DATA)"
    return 0
  fi
  install -d -m 0755 "$(dirname "$AGENT_ENV_FILE")"
  sed -e "s#^KYR_DIR=.*#KYR_DIR=$KYR_DIR#" \
      -e "s#^KYR_BRANCH=.*#KYR_BRANCH=$BRANCH#" \
      -e "s#^KYR_GIT_USER=.*#KYR_GIT_USER=$git_user#" \
      -e "s#^KYR_DATA_DIR=.*#KYR_DATA_DIR=$KYR_DATA#" \
      -e "s#^KYR_SERVICE_USER=.*#KYR_SERVICE_USER=$SERVICE_USER#" \
      "$KYR_DIR/deploy/host/agent.env.example" > "$AGENT_ENV_FILE.tmp"
  chmod 0644 "$AGENT_ENV_FILE.tmp"
  mv -f "$AGENT_ENV_FILE.tmp" "$AGENT_ENV_FILE"
  log "$AGENT_ENV_FILE yazıldı (git kullanıcısı: $git_user)."
}

# write_test_env: --dev için kyr_test kimlik bilgileri (mevcut olana dokunulmaz).
write_test_env() {
  [ "$DEV" -eq 1 ] || return 0
  if [ -f "$TEST_ENV_FILE" ]; then
    log "$TEST_ENV_FILE zaten var; dokunulmadı."
    return 0
  fi
  local grp=root
  if [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then grp=$(id -gn "$SUDO_USER" 2>/dev/null || echo root); fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$TEST_ENV_FILE yazılır (root:$grp 0640): KYR_TEST_CLICKHOUSE=127.0.0.1:9000, KYR_TEST_CLICKHOUSE_USER=kyr_test, rastgele parola"
    return 0
  fi
  ( umask 077
    printf '# make test-integration (yerel ClickHouse, yalnız kyr_test_* veritabanları). install.sh --dev yazdı.\n'
    printf 'KYR_TEST_CLICKHOUSE=127.0.0.1:9000\nKYR_TEST_CLICKHOUSE_USER=kyr_test\nCLICKHOUSE_PASSWORD=%s\n' "$(rand_hex 16)"
  ) > "$TEST_ENV_FILE.tmp"
  chown root:"$grp" "$TEST_ENV_FILE.tmp"
  chmod 0640 "$TEST_ENV_FILE.tmp"
  mv -f "$TEST_ENV_FILE.tmp" "$TEST_ENV_FILE"
  log "$TEST_ENV_FILE yazıldı (grup: $grp)."
}

# Adım 7: kyr.env, agent.env, test.env (--dev), sysctl
configure_host() {
  step 7 "Yapılandırma (kyr.env, agent.env, sysctl)"
  configure_env
  write_agent_env
  write_test_env
  local src="$KYR_DIR/deploy/host/99-kyr-analyzer.conf" dst=/etc/sysctl.d/99-kyr-analyzer.conf
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$src -> $dst (UDP tamponları), sysctl --load"
  elif [ -f "$dst" ] && [ ! -L "$dst" ] && cmp -s "$src" "$dst"; then
    log "sysctl ayarları güncel."
  else
    rm -f "$dst"
    install -m 0644 "$src" "$dst"
    sysctl --load="$dst" >/dev/null || warn "UYARI: sysctl uygulanamadı (konteyner olabilir); yeniden başlatmada uygulanır"
  fi
}

# render_users_xml <şablon> <hedef> <anahtar=değer>...: @ANAHTAR@ yer tutucularını doldurur.
render_users_xml() {
  local tmpl=$1 dst=$2 kv args=()
  shift 2
  for kv in "$@"; do args+=(-e "s#@${kv%%=*}@#${kv#*=}#g"); done
  ( umask 077; sed "${args[@]}" "$tmpl" > "$dst.tmp" )
  if getent group clickhouse >/dev/null 2>&1; then chown root:clickhouse "$dst.tmp"; fi
  chmod 0640 "$dst.tmp"
  mv -f "$dst.tmp" "$dst"
}

# configure_ch_users: users.d/kyr.xml (ve --dev'de kyr-test.xml) yoksa üretir; varsa dokunmaz.
configure_ch_users() {
  local ud="$CH_ETC/users.d" tmpl="$KYR_DIR/deploy/clickhouse"
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$ud/kyr.xml yoksa üretilir (root:clickhouse 0640): kyr = sha256(kyr.env CLICKHOUSE_PASSWORD), access_management; default = yalnız localhost, rastgele parola"
    [ "$DEV" -eq 0 ] || note "$ud/kyr-test.xml yoksa üretilir: kyr_test, yalnız kyr_test_* veritabanları"
    return 0
  fi
  install -d -m 0755 "$ud"
  if [ -f "$ud/kyr.xml" ]; then
    log "$ud/kyr.xml zaten var; dokunulmadı."
  else
    render_users_xml "$tmpl/users.d.kyr.xml.tmpl" "$ud/kyr.xml" \
      "KYR_SHA256=$(sha256_of "$(env_get "$ENV_FILE" CLICKHOUSE_PASSWORD)")" \
      "DEFAULT_SHA256=$(sha256_of "$(rand_hex 24)")"
    CH_RESTART=1
    log "$ud/kyr.xml yazıldı."
  fi
  if [ "$DEV" -eq 1 ]; then
    if [ -f "$ud/kyr-test.xml" ]; then
      log "$ud/kyr-test.xml zaten var; dokunulmadı."
    else
      render_users_xml "$tmpl/users.d.kyr-test.xml.tmpl" "$ud/kyr-test.xml" \
        "KYR_TEST_SHA256=$(sha256_of "$(env_get "$TEST_ENV_FILE" CLICKHOUSE_PASSWORD)")"
      CH_RESTART=1
      log "$ud/kyr-test.xml yazıldı."
    fi
  fi
}

# ch_query <sql>: kyr kullanıcısıyla yerel ClickHouse'a sorgu (parola ortamdan; argümanda görünmez).
ch_query() {
  CLICKHOUSE_PASSWORD=$(env_get "$ENV_FILE" CLICKHOUSE_PASSWORD) clickhouse-client --host 127.0.0.1 -u kyr -q "$1"
}

# Adım 8: ClickHouse yapılandırması, kullanıcılar, servis ve kyr veritabanı
configure_clickhouse() {
  step 8 "ClickHouse yapılandırması (yalnız 127.0.0.1), kullanıcılar ve kyr veritabanı"
  if [ "$DRY_RUN" -eq 1 ]; then
    note "$KYR_DIR/deploy/clickhouse/config.d/*.xml -> $CH_ETC/config.d/ (kopya)"
  else
    local rc=0
    KYR_CH_CONFIG_DIR="$CH_ETC/config.d" release_cmd sync-clickhouse "$KYR_DIR/deploy" || rc=$?
    case "$rc" in
      0) CH_RESTART=1 ;;
      10) log "ClickHouse config.d güncel." ;;
      *) die "ClickHouse yapılandırması kopyalanamadı" ;;
    esac
  fi
  configure_ch_users
  run systemctl enable clickhouse-server.service
  if [ "$DRY_RUN" -eq 1 ]; then
    note "yapılandırma değiştiyse veya servis kapalıysa: systemctl restart clickhouse-server; hazır olması beklenir"
    note "CREATE DATABASE IF NOT EXISTS kyr"
    return 0
  fi
  if [ "$CH_RESTART" -eq 1 ] || ! systemctl is-active --quiet clickhouse-server.service; then
    log "clickhouse-server yeniden başlatılıyor"
    systemctl restart clickhouse-server.service
  fi
  local i
  for i in $(seq 120); do
    if ch_query "SELECT 1" >/dev/null 2>&1; then break; fi
    [ "$i" -lt 120 ] || { ch_query "SELECT 1" || true; die "ClickHouse 120 sn içinde kyr kullanıcısıyla yanıt vermedi (journalctl -u clickhouse-server; kyr.env parolası users.d/kyr.xml ile uyuşmuyor olabilir)"; }
    sleep 1
  done
  ch_query "CREATE DATABASE IF NOT EXISTS kyr" || die "kyr veritabanı oluşturulamadı"
  # Yedek diski (tam veritabanı zip'leri): diğer kullanıcılara kapalı.
  install -d -m 0750 -o clickhouse -g clickhouse /var/lib/clickhouse/backups
  log "ClickHouse hazır: $(ch_query 'SELECT version()')"
}

# release_cmd <komut...>: depodaki deploy/host/kyr-release.sh'i bu kurulumun yollarıyla çalıştırır.
release_cmd() {
  local script="$KYR_DIR/deploy/host/kyr-release.sh"
  env KYR_DIR="$KYR_DIR" KYR_LIB="$KYR_LIB" KYR_ETC="$KYR_ETC" KYR_CACHE="$KYR_CACHE" \
    KYR_BUILD_USER="$BUILD_USER" KYR_GOROOT="$GOROOT_DIR" KYR_NODEROOT="$NODE_DIR" bash "$script" "$@"
}

# Adım 9: HEAD'i derle (kyr-build kullanıcısıyla; çalışan sürüme dokunmaz)
build_release() {
  step 9 "Sürüm derleme (Go collector/api, React web) -> $KYR_LIB/releases/<sha>"
  if [ "$DRY_RUN" -eq 1 ]; then
    note "KYR_DIR=$KYR_DIR bash $KYR_DIR/deploy/host/kyr-release.sh build"
    return 0
  fi
  RELEASE_SHA=$(release_cmd build) || die "derleme başarısız"
  [[ "$RELEASE_SHA" =~ ^[0-9a-f]{7,40}$ ]] || die "derleme beklenmeyen çıktı verdi (sürüm kimliği değil): ${RELEASE_SHA:0:200}"
  log "Derlenen sürüm: $RELEASE_SHA"
}

# Adım 10: yönetici parolası → bcrypt hash → kyr.env
set_admin_password() {
  step 10 "Yönetici parolası"
  if [ "$DRY_RUN" -eq 0 ] && [ -n "$(env_get "$ENV_FILE" KYR_ADMIN_PASSWORD_HASH)" ]; then
    log "KYR_ADMIN_PASSWORD_HASH zaten ayarlı; dokunulmadı."
    return 0
  fi
  if [ "$DRY_RUN" -eq 1 ]; then
    note "parola: TTY varsa iki kez sorulur (read -s); yoksa KYR_ADMIN_PASSWORD veya rastgele üretilip bir kez gösterilir"
    note "parola stdin'den: $KYR_LIB/releases/<sha>/api hash-password"
    note "hash kyr.env'e KYR_ADMIN_PASSWORD_HASH='...' (tek tırnaklı) olarak yazılır"
    return 0
  fi
  local pw="" pw2=""
  if [ "$INTERACTIVE" -eq 1 ]; then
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
  local hash
  hash=$(printf '%s\n' "$pw" | "$KYR_LIB/releases/$RELEASE_SHA/api" hash-password) || die "parola hash'lenemedi"
  pw="" pw2=""
  [[ "$hash" == \$2* ]] || die "beklenmeyen hash çıktısı"
  set_env_key "$ENV_FILE" KYR_ADMIN_PASSWORD_HASH "'$hash'"
  log "kyr.env güncellendi (KYR_ADMIN_PASSWORD_HASH)."
  if [ -n "$GENERATED_PASSWORD" ]; then
    log ""
    log "################################################################"
    log "BU PAROLAYI ŞİMDİ KAYDEDİN (yalnızca hash saklanır, kurtarılamaz)"
    log "  Kullanıcı: $(env_get "$ENV_FILE" KYR_ADMIN_USER)"
    log "  Parola   : $GENERATED_PASSWORD"
    log "################################################################"
  fi
}

# Adım 11: sürümü etkinleştir, servisleri başlat (sağlık beklenir), ajanı etkinleştir
start_services() {
  step 11 "Servisler (kyr-collector, kyr-api, caddy) ve host ajanı"
  if [ "$DRY_RUN" -eq 1 ]; then
    note "KYR_DIR=$KYR_DIR bash $KYR_DIR/deploy/host/kyr-release.sh deploy"
    note "  current -> releases/<sha>; deploy/systemd birimleri, ajan birimleri (<KYR_DIR> -> $KYR_DIR), /usr/local/bin/kyr-admin ve /etc/caddy/Caddyfile eşitlenir"
    note "  collector yeniden başlatılır -> sağlık (en çok 10 dk, migration) -> api -> sağlık -> caddy reload"
  else
    local rc=0
    release_cmd deploy || rc=$?
    case "$rc" in
      0) ;;
      3) die "yeni sürüm sağlıklı açılmadı; önceki sürüm çalışmaya devam ediyor (journalctl -u kyr-collector -u kyr-api)" ;;
      *) die "servisler başlatılamadı (kod $rc; journalctl -u kyr-collector -u kyr-api -u caddy)" ;;
    esac
  fi
  run systemctl enable clickhouse-server.service caddy.service kyr-analyzer.target kyr-collector.service kyr-api.service
  run systemctl start kyr-analyzer.target caddy.service
  run systemctl enable --now kyr-agent.path kyr-agent-check.timer
}

# Adım 12: özet
print_summary() {
  step 12 "Özet"
  local ip web user tls tlsdom
  ip=$(hostname -I 2>/dev/null | awk '{print $1}')
  web=$(env_get "$ENV_FILE" WEB_PORT);         web=${web:-80}
  user=$(env_get "$ENV_FILE" KYR_ADMIN_USER);  user=${user:-admin}
  tls=$(env_get "$ENV_FILE" KYR_TLS_MODE);     tls=${tls:-$TLS_MODE}
  tlsdom=$(env_get "$ENV_FILE" KYR_TLS_DOMAIN); tlsdom=${tlsdom:-$TLS_DOMAIN}
  if [ "$DRY_RUN" -eq 1 ]; then log "Kuru çalışma bitti; hiçbir şey değiştirilmedi."; return 0; fi
  log "Kurulum tamamlandı."
  if [ "$tls" = off ]; then
    log "  Panel        : http://${ip:-<sunucu-ip>}$([ "$web" = 80 ] || printf ':%s' "$web")"
  else
    log "  Panel        : https://${tlsdom:-${ip:-<sunucu-ip>}}  (TLS: $tls)"
  fi
  log "  Kullanıcı    : $user"
  if [ -n "$GENERATED_PASSWORD" ]; then
    log "  Parola       : $GENERATED_PASSWORD   (rastgele üretildi; adım 10'da da gösterildi, kaydedin)"
  fi
  log "  Syslog       : UDP $(env_get "$ENV_FILE" KYR_UDP_ADDR), TCP $(env_get "$ENV_FILE" KYR_TCP_ADDR), TCP reliable $(env_get "$ENV_FILE" KYR_TCP_RELIABLE_ADDR)"
  log "  Sürüm        : $(readlink "$KYR_LIB/current" 2>/dev/null || echo '?')"
  log "  Durum        : systemctl status kyr-collector kyr-api caddy clickhouse-server"
  log "  Loglar       : journalctl -u kyr-collector -f"
  log "  Parola sıfırla: sudo kyr-admin reset-password <kullanıcı>"
  log "  FortiGate ayarı: $KYR_DIR/docs/fortigate-setup.md"
}

main() {
  if [ -t 0 ]; then INTERACTIVE=1; else exec </dev/null; fi
  parse_args "$@"
  preflight
  install_base_packages
  install_server_packages
  install_toolchains
  prepare_users_dirs
  clone_repo
  configure_host
  configure_clickhouse
  build_release
  set_admin_password
  start_services
  print_summary
}

# Kaynak olarak yüklendiğinde (test) main çalışmaz. "curl ... | bash" ile BASH_SOURCE boştur.
if [ -z "${BASH_SOURCE[0]:-}" ] || [ "${BASH_SOURCE[0]}" = "$0" ]; then
  main "$@"
fi
