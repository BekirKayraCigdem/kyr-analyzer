#!/usr/bin/env bash
# kyr-analyzer sürüm yöneticisi: depodaki HEAD'i derler, sürümü etkinleştirir, servisleri yeniden
# başlatır ve sağlık denetimi başarısızsa önceki sürüme döner. install.sh, host ajanı (update işi)
# ve Makefile (build/install-release/update/rollback) bunu çağırır.
#
# Kullanım:
#   kyr-release.sh build           HEAD'i releases/<sha>'ya derler (varsa atlar); stdout: <sha>
#   kyr-release.sh activate <sha>  current -> <sha>, prev -> eski current; yapılandırmayı eşitler
#   kyr-release.sh restart         collector, sonra api yeniden başlatılır (sağlık beklenir); caddy reload
#   kyr-release.sh deploy          build + activate + restart; hata olursa önceki sürüme döner
#   kyr-release.sh rollback        prev sürümüne döner ve yeniden başlatır
#   kyr-release.sh sync-clickhouse [deploy-dizini]   config.d -> /etc/clickhouse-server/config.d
#                                    (çıkış 0: değişti, 10: zaten güncel, diğer: hata)
#   kyr-release.sh render-caddy [deploy-dizini]   Caddyfile'ı stdout'a üretir (kyr.env'e göre)
#   kyr-release.sh status          current/prev sürümlerini gösterir
#
# Çıkış kodları (deploy): 0 tamam, 2 derleme başarısız (hiçbir şey değişmedi),
#   3 etkinleştirme/sağlık başarısız ve önceki sürüme dönüldü, 4 geri dönüş de başarısız.
#
# Yerleşim:
#   /usr/local/lib/kyr-analyzer/releases/<sha>/{collector,api,web/,deploy/,VERSION}
#   /usr/local/lib/kyr-analyzer/current -> releases/<sha>, prev -> önceki sürüm
# Derleme root olarak değil, kyr-build sistem kullanıcısıyla /var/cache/kyr-analyzer altında yapılır
# (npm/go bağımlılıklarının betikleri root yetkisi almaz); sonuç root'a ait sürüm dizinine kopyalanır.
set -euo pipefail
umask 022

KYR_DIR="${KYR_DIR:-/opt/kyr-analyzer}"
KYR_LIB="${KYR_LIB:-/usr/local/lib/kyr-analyzer}"
KYR_ETC="${KYR_ETC:-/etc/kyr-analyzer}"
KYR_ENV_FILE="${KYR_ENV_FILE:-$KYR_ETC/kyr.env}"
KYR_CACHE="${KYR_CACHE:-/var/cache/kyr-analyzer}"
KYR_BUILD_USER="${KYR_BUILD_USER:-kyr-build}"
KYR_GOROOT="${KYR_GOROOT:-/usr/local/go}"
KYR_NODEROOT="${KYR_NODEROOT:-/usr/local/lib/nodejs}"
KYR_HEALTH_TIMEOUT="${KYR_HEALTH_TIMEOUT:-600}"
KYR_KEEP_RELEASES="${KYR_KEEP_RELEASES:-3}"
SYSTEMD_DIR="${KYR_SYSTEMD_DIR:-/etc/systemd/system}"
CADDYFILE="${KYR_CADDYFILE:-/etc/caddy/Caddyfile}"
CH_CONFIG_DIR="${KYR_CH_CONFIG_DIR:-/etc/clickhouse-server/config.d}"
ADMIN_BIN="${KYR_ADMIN_BIN:-/usr/local/bin/kyr-admin}"

SERVICE_UNITS=(kyr-collector.service kyr-api.service kyr-analyzer.target)
AGENT_UNITS=(kyr-agent.service kyr-agent.path kyr-agent-check.service kyr-agent-check.timer)

log() { printf '[kyr-release] %s\n' "$*" >&2; }
die() { log "HATA: $*"; exit 1; }

# env_get <anahtar>: kyr.env değerini (tırnaksız) yazar; dosya yoksa boş.
env_get() {
  local v
  v=$(grep -m1 "^$1=" "$KYR_ENV_FILE" 2>/dev/null | cut -d= -f2- || true)
  v=${v#\'}; v=${v%\'}; v=${v#\"}; v=${v%\"}
  printf '%s' "$v"
}

kgit() { git -c safe.directory="$KYR_DIR" -C "$KYR_DIR" "$@"; }

# as_builder <komut...>: root ise derleme kullanıcısıyla, değilse (test/geliştirme) doğrudan çalıştırır.
as_builder() {
  if [ "$(id -u)" -eq 0 ] && id "$KYR_BUILD_USER" >/dev/null 2>&1; then
    runuser -u "$KYR_BUILD_USER" -- "$@"
  else
    "$@"
  fi
}

current_sha() { local t; t=$(readlink "$KYR_LIB/current" 2>/dev/null || true); printf '%s' "${t##*/}"; }
prev_sha()    { local t; t=$(readlink "$KYR_LIB/prev" 2>/dev/null || true); printf '%s' "${t##*/}"; }

# --- build ---------------------------------------------------------------------
# cmd_build: stdout'a YALNIZ sürüm kimliğini (sha) yazar; derleme araçlarının (go, npm, vite) tüm çıktısı
# stderr'e gider. install.sh, ajan ve Makefile sha'yı $(... build) ile yakalar.
cmd_build() {
  build_release 3>&1 1>&2
}

# build_release: cmd_build'in gövdesi; stdout stderr'e yönlendirilmiş, sha fd 3'e yazılır.
build_release() {
  local sha rel b out
  [ -d "$KYR_DIR/.git" ] || die "$KYR_DIR bir git deposu değil"
  sha=$(kgit rev-parse --short=12 HEAD) || die "HEAD okunamadı"
  rel="$KYR_LIB/releases/$sha"
  if [ -f "$rel/.complete" ]; then
    log "sürüm zaten derlenmiş: $sha"
    printf '%s\n' "$sha" >&3
    return 0
  fi
  [ -x "$KYR_GOROOT/bin/go" ] || die "Go bulunamadı ($KYR_GOROOT/bin/go); install.sh'i yeniden çalıştırın"
  [ -x "$KYR_NODEROOT/bin/npm" ] || die "Node.js bulunamadı ($KYR_NODEROOT/bin/npm); install.sh'i yeniden çalıştırın"
  mkdir -p "$KYR_CACHE" "$KYR_LIB/releases"
  if [ "$(id -u)" -eq 0 ] && id "$KYR_BUILD_USER" >/dev/null 2>&1; then
    chown "$KYR_BUILD_USER:" "$KYR_CACHE"
  fi
  b="$KYR_CACHE/build"
  as_builder rm -rf "$b"
  as_builder mkdir -p "$b/src" "$b/out"
  log "kaynak: $sha ($(kgit log -1 --format=%s HEAD))"
  # Yalnız commit edilmiş ağaç derlenir (izlenmeyen/değişmiş dosyalar sürüme girmez).
  kgit archive --format=tar HEAD | as_builder tar -x -C "$b/src"

  log "go build (collector, api)"
  as_builder env -C "$b/src/backend" HOME="$KYR_CACHE" PATH="$KYR_GOROOT/bin:/usr/bin:/bin" \
    GOCACHE="$KYR_CACHE/go-build" GOMODCACHE="$KYR_CACHE/go-mod" GOPATH="$KYR_CACHE/go" \
    GOTOOLCHAIN=local CGO_ENABLED=0 \
    bash -c 'go build -trimpath -ldflags="-s -w" -o "$1/collector" ./cmd/collector &&
             go build -trimpath -ldflags="-s -w" -o "$1/api" ./cmd/api' _ "$b/out" \
    || die "go build başarısız"

  log "npm ci && npm run build (web)"
  as_builder env -C "$b/src/web" HOME="$KYR_CACHE" PATH="$KYR_NODEROOT/bin:/usr/bin:/bin" \
    npm_config_cache="$KYR_CACHE/npm" npm_config_update_notifier=false \
    bash -c 'npm ci --no-audit --no-fund --loglevel=error && npm run build' \
    || die "web derlemesi başarısız"

  out="$rel.tmp"
  rm -rf "$out"
  mkdir -p "$out"
  install -m 0755 "$b/out/collector" "$out/collector"
  install -m 0755 "$b/out/api" "$out/api"
  cp -R "$b/src/web/dist" "$out/web"
  cp -R "$b/src/deploy" "$out/deploy"
  kgit log -1 --format='commit=%H%nsubject=%s%ndate=%cI' HEAD > "$out/VERSION"
  printf 'built=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> "$out/VERSION"
  if [ "$(id -u)" -eq 0 ]; then chown -R root:root "$out"; fi
  chmod -R u=rwX,go=rX "$out"
  rm -rf "$rel"
  mv "$out" "$rel"
  touch "$rel/.complete"
  as_builder rm -rf "$b"
  log "derlendi: $rel"
  printf '%s\n' "$sha" >&3
}

# --- yapılandırma eşitleme --------------------------------------------------------
# install_if_changed <kaynak> <hedef> <mod>: içerik farklıysa yazar ve CHANGED=1 yapar; hata olursa 1.
CHANGED=0
install_if_changed() {
  if [ -f "$2" ] && cmp -s "$1" "$2"; then return 0; fi
  install -D -m "$3" "$1" "$2" || return 1
  log "güncellendi: $2"
  CHANGED=1
}

# render_caddy <deploy-dizini>: Caddyfile'ı kyr.env'e göre stdout'a yazar; geçersiz ayarda 1.
render_caddy() {
  local d=${1:?} mode domain email port modefile
  mode=$(env_get KYR_TLS_MODE); mode=${mode:-off}
  domain=$(env_get KYR_TLS_DOMAIN)
  email=$(env_get KYR_TLS_EMAIL)
  port=$(env_get WEB_PORT); port=${port:-80}
  case "$mode" in off|internal|acme) ;; *) log "HATA: KYR_TLS_MODE geçersiz: '$mode' (off, internal, acme)"; return 1 ;; esac
  [[ "$port" =~ ^[0-9]{1,5}$ ]] || { log "HATA: WEB_PORT geçersiz: '$port'"; return 1; }
  [[ -z "$domain" || "$domain" =~ ^[A-Za-z0-9.:-]+$ ]] || { log "HATA: KYR_TLS_DOMAIN geçersiz: '$domain'"; return 1; }
  [[ -z "$email" || "$email" =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$ ]] || { log "HATA: KYR_TLS_EMAIL geçersiz: '$email'"; return 1; }
  if [ "$mode" != off ] && [ -z "$domain" ]; then log "HATA: $mode modu için KYR_TLS_DOMAIN gerekli"; return 1; fi
  if [ "$mode" = acme ] && [ -z "$email" ]; then log "HATA: acme modu için KYR_TLS_EMAIL gerekli"; return 1; fi
  modefile="$d/caddy/modes/$mode.caddy"
  [ -f "$modefile" ] && [ -f "$d/caddy/Caddyfile" ] || { log "HATA: $d/caddy şablonları yok"; return 1; }
  awk -v modefile="$modefile" '
    $0 == "@KYR_MODE@" { while ((getline l < modefile) > 0) print l; next }
    { print }' "$d/caddy/Caddyfile" \
    | sed -e "s#@KYR_WEB_ROOT@#$KYR_LIB/current/web#g" -e "s#@KYR_TLS_DOMAIN@#$domain#g" \
          -e "s#@KYR_TLS_EMAIL@#$email#g" -e "s#@WEB_PORT@#$port#g"
}

# caddy_validate <dosya>: geçici bir HOME ile doğrular (root'un ev dizinine depolama açılmaz).
caddy_validate() {
  local h rc=0
  h=$(mktemp -d)
  HOME=$h XDG_DATA_HOME=$h XDG_CONFIG_HOME=$h caddy validate --adapter caddyfile --config "$1" || rc=$?
  rm -rf "$h"
  return "$rc"
}

# sync_caddy <deploy-dizini>: Caddyfile değiştiyse doğrulayıp yazar.
CADDY_CHANGED=0
sync_caddy() {
  local tmp
  tmp=$(mktemp)
  if ! render_caddy "$1" > "$tmp"; then rm -f "$tmp"; return 1; fi
  if [ -f "$CADDYFILE" ] && cmp -s "$tmp" "$CADDYFILE"; then rm -f "$tmp"; return 0; fi
  if command -v caddy >/dev/null 2>&1 && ! caddy_validate "$tmp" >/dev/null 2>&1; then
    caddy_validate "$tmp" >&2 || true
    rm -f "$tmp"
    log "üretilen Caddyfile geçersiz"
    return 1
  fi
  if [ -f "$CADDYFILE" ] && [ ! -f "$CADDYFILE.dist" ] && ! grep -q '@KYR\|kyr-analyzer' "$CADDYFILE"; then
    cp -p "$CADDYFILE" "$CADDYFILE.dist"   # paketle gelen özgün dosya bir kez saklanır
  fi
  install -D -m 0644 "$tmp" "$CADDYFILE"
  rm -f "$tmp"
  CADDY_CHANGED=1
  log "güncellendi: $CADDYFILE"
}

# sync_units <deploy-dizini>: systemd birimleri ve kyr-admin; değiştiyse daemon-reload.
sync_units() {
  local d=$1 u tmp
  CHANGED=0
  for u in "${SERVICE_UNITS[@]}"; do
    install_if_changed "$d/systemd/$u" "$SYSTEMD_DIR/$u" 0644 || return 1
  done
  tmp=$(mktemp)
  for u in "${AGENT_UNITS[@]}"; do
    sed "s#<KYR_DIR>#$KYR_DIR#g" "$d/host/$u" > "$tmp" || { rm -f "$tmp"; return 1; }
    install_if_changed "$tmp" "$SYSTEMD_DIR/$u" 0644 || { rm -f "$tmp"; return 1; }
  done
  rm -f "$tmp"
  if [ "$CHANGED" -eq 1 ] && command -v systemctl >/dev/null 2>&1; then systemctl daemon-reload || return 1; fi
  install_if_changed "$d/host/kyr-admin" "$ADMIN_BIN" 0750 || return 1
}

# sync_clickhouse [deploy-dizini]: config.d dosyalarını kopyalar; değiştiyse CHANGED=1, hata olursa 1.
sync_clickhouse() {
  local d=${1:-$KYR_DIR/deploy} f
  CHANGED=0
  for f in "$d"/clickhouse/config.d/*.xml; do
    install_if_changed "$f" "$CH_CONFIG_DIR/${f##*/}" 0644 || return 1
  done
}

# switch_links <yeni-current> <yeni-prev>: sembolik bağları atomik olarak değiştirir.
switch_links() {
  local cur=$1 prv=$2
  ln -sfn "releases/$cur" "$KYR_LIB/.current.tmp" && mv -Tf "$KYR_LIB/.current.tmp" "$KYR_LIB/current"
  if [ -n "$prv" ] && [ "$prv" != "$cur" ]; then
    ln -sfn "releases/$prv" "$KYR_LIB/.prev.tmp" && mv -Tf "$KYR_LIB/.prev.tmp" "$KYR_LIB/prev"
  fi
}

# activate_release <sha> <prev>: bağları çevirir ve yapılandırmayı o sürümün deploy/ dizininden eşitler.
activate_release() {
  local sha=$1 prv=$2 d="$KYR_LIB/releases/$1/deploy"
  [ -f "$KYR_LIB/releases/$sha/.complete" ] || { log "HATA: sürüm yok veya yarım: $sha"; return 1; }
  switch_links "$sha" "$prv"
  log "etkin sürüm: $sha${prv:+ (önceki: $prv)}"
  sync_units "$d" || return 1
  sync_clickhouse "$d" || return 1
  if [ "$CHANGED" -eq 1 ]; then
    log "UYARI: ClickHouse config.d değişti; çoğu ayar kendiliğinden yüklenir, dinleme adresi gibi ayarlar için: systemctl restart clickhouse-server"
  fi
  sync_caddy "$d" || return 1
}

cmd_activate() {
  local sha=${1:?kullanım: kyr-release.sh activate <sha>} cur
  cur=$(current_sha)
  if [ "$cur" = "$sha" ]; then activate_release "$sha" "$(prev_sha)"; else activate_release "$sha" "$cur"; fi
}

# --- servisler ve sağlık ------------------------------------------------------------
# with_env <komut...>: kyr.env yüklenmiş bir alt kabukta çalıştırır.
# shellcheck disable=SC1090
with_env() { ( set -a; . "$KYR_ENV_FILE"; set +a; "$@" ); }

# wait_healthy <ad> <komut...>: komut 0 dönene dek (en çok KYR_HEALTH_TIMEOUT sn) bekler.
wait_healthy() {
  local name=$1 start=$SECONDS
  shift
  while :; do
    if with_env "$@" >/dev/null 2>&1; then
      log "$name sağlıklı ($((SECONDS - start)) sn)"
      return 0
    fi
    if [ $((SECONDS - start)) -ge "$KYR_HEALTH_TIMEOUT" ]; then
      log "$name $KYR_HEALTH_TIMEOUT sn içinde sağlıklı olmadı"
      with_env "$@" >&2 || true
      return 1
    fi
    sleep 3
  done
}

cmd_restart() {
  log "systemctl restart kyr-collector (migration'lar collector açılırken çalışır)"
  systemctl restart kyr-collector.service
  wait_healthy collector "$KYR_LIB/current/collector" healthcheck || { FAILED_SVC=collector; return 1; }
  log "systemctl restart kyr-api"
  systemctl restart kyr-api.service
  wait_healthy api "$KYR_LIB/current/api" healthcheck || { FAILED_SVC=api; return 1; }
  if systemctl is-active --quiet caddy.service; then
    log "systemctl reload caddy"
    systemctl reload caddy.service || systemctl restart caddy.service
  else
    systemctl start caddy.service
  fi
}

FAILED_SVC=""

# rollback_to <sha> <prev>: verilen sürüme döner ve yeniden başlatır.
rollback_to() {
  log "önceki sürüme dönülüyor: $1"
  # Bağlar önce çevrilir; yapılandırma eşitlemesi (ör. bozuk kyr.env TLS ayarı) başarısız olsa da
  # servisler önceki ikililerle yeniden başlatılır.
  activate_release "$1" "$2" || log "UYARI: önceki sürümün yapılandırması tam eşitlenemedi"
  [ "$(current_sha)" = "$1" ] || return 1
  cmd_restart
}

cmd_deploy() {
  local sha old oldprev
  # Derleme ayrı bir süreçte (set -e etkin) çalışır; hata ilk adımda durdurur.
  if ! sha=$(bash "${BASH_SOURCE[0]}" build); then
    log "derleme başarısız; çalışan sürüm değişmedi"
    return 2
  fi
  old=$(current_sha)
  oldprev=$(prev_sha)
  if [ "$sha" = "$old" ]; then
    log "sürüm zaten etkin ($sha); yapılandırma eşitleniyor"
    activate_release "$sha" "$oldprev" || return 3
    if [ "$CADDY_CHANGED" -eq 1 ]; then systemctl reload caddy.service || systemctl restart caddy.service; fi
    prune_releases
    return 0
  fi
  if activate_release "$sha" "$old" && cmd_restart; then
    log "dağıtım tamam: ${old:-yok} -> $sha"
    prune_releases
    return 0
  fi
  log "dağıtım başarısız${FAILED_SVC:+ (sağlıksız: $FAILED_SVC)}"
  if [ -z "$old" ]; then
    log "önceki sürüm yok (ilk kurulum); geri dönülemiyor"
    return 4
  fi
  if rollback_to "$old" "$oldprev"; then
    log "önceki sürüm çalışıyor: $old"
    return 3
  fi
  log "geri dönüş de başarısız; elle müdahale gerekli (journalctl -u kyr-collector -u kyr-api)"
  return 4
}

cmd_rollback() {
  local cur prv
  cur=$(current_sha); prv=$(prev_sha)
  [ -n "$prv" ] && [ "$prv" != "$cur" ] || die "geri dönülecek önceki sürüm yok"
  rollback_to "$prv" "$cur"
}

# prune_releases: current, prev ve en yeni KYR_KEEP_RELEASES sürüm dışındakileri siler.
prune_releases() {
  local cur prv d n=0
  cur=$(current_sha); prv=$(prev_sha)
  while IFS= read -r d; do
    [ -n "$d" ] || continue
    d=${d##*/}
    if [ "$d" = "$cur" ] || [ "$d" = "$prv" ]; then continue; fi
    n=$((n + 1))
    if [ "$n" -gt "$KYR_KEEP_RELEASES" ]; then
      rm -rf -- "${KYR_LIB:?}/releases/$d"
      log "eski sürüm silindi: $d"
    fi
  done < <(find "$KYR_LIB/releases" -mindepth 1 -maxdepth 1 -type d ! -name '*.tmp' -printf '%T@ %p\n' 2>/dev/null | sort -rn | cut -d' ' -f2-)
}

cmd_status() {
  local s
  for s in current prev; do
    if [ -L "$KYR_LIB/$s" ]; then
      printf '%-8s %s\n' "$s" "$(readlink "$KYR_LIB/$s")"
      sed 's/^/         /' "$KYR_LIB/$s/VERSION" 2>/dev/null || true
    else
      printf '%-8s yok\n' "$s"
    fi
  done
}

main() {
  local c=${1:-}
  shift || true
  case "$c" in
    build) cmd_build ;;
    activate) cmd_activate "$@" ;;
    restart) cmd_restart ;;
    deploy) cmd_deploy ;;
    rollback) cmd_rollback ;;
    sync-clickhouse)
      sync_clickhouse "$@" || exit 1
      if [ "$CHANGED" -eq 1 ]; then exit 0; else exit 10; fi ;;
    render-caddy) render_caddy "${1:-$KYR_DIR/deploy}" || exit 1 ;;
    status) cmd_status ;;
    *) die "kullanım: kyr-release.sh <build|activate <sha>|restart|deploy|rollback|sync-clickhouse|render-caddy|status>" ;;
  esac
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  main "$@"
fi
