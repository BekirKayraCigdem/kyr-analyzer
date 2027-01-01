SHELL := /bin/bash
PATH := /usr/local/lib/nodejs/bin:$(PATH):/usr/local/go/bin
Q ?=

# Üretim yolları (install.sh ile aynı). Üretim hedefleri root ister (sudo make ...): kyr.env root:kyr 0640'tır.
KYR_ENV ?= /etc/kyr-analyzer/kyr.env
KYR_LIB ?= /usr/local/lib/kyr-analyzer
CH_BACKUPS ?= /var/lib/clickhouse/backups
CH_DB ?= kyr
# clickhouse-client parolayı CLICKHOUSE_PASSWORD ortamından okur (ps'de görünmez); kyr.env WITH_ENV ile yüklenir.
CH_CLI ?= clickhouse-client --host 127.0.0.1 -u kyr
WITH_ENV = set -a; . $(KYR_ENV) || exit 1; set +a;
RELEASE = KYR_DIR=$(CURDIR) bash $(CURDIR)/deploy/host/kyr-release.sh
UNITS := kyr-collector.service kyr-api.service
NEED_ROOT = @[ "$$(id -u)" -eq 0 ] || { echo "bu hedef root ister: sudo make $@" >&2; exit 1; }

# Geliştirme ClickHouse'u (TEST_BACKEND=docker ve bench): docker-compose.test.yml, 127.0.0.1:19000.
TEST_BACKEND ?= native
TEST_CH_PASSWORD ?= kyr-test
TEST_ENV = export CLICKHOUSE_PASSWORD="$(TEST_CH_PASSWORD)";
# Yerel (Docker'sız) entegrasyon testi: install.sh --dev'in yazdığı kyr_test kimlik bilgileri.
KYR_TEST_ENV ?= /etc/kyr-analyzer/test.env

.PHONY: build install-release update rollback release-status up down restart logs ps ch admin-password \
	test test-integration replay bench-up bench-seed bench bench-ingest bench-clean bench-down \
	web-npm web-test web-build backup backups restore archive-prune

# --- Sürüm ve servisler (systemd) ---------------------------------------------
# HEAD'i /usr/local/lib/kyr-analyzer/releases/<sha>'ya derler (çalışan sürüme dokunmaz).
build:
	$(NEED_ROOT)
	$(RELEASE) build

# Derler, etkinleştirir, collector -> api yeniden başlatır, sağlık bekler; başarısızsa önceki sürüme döner.
# kyr.env'de TLS/port değiştikten sonra da çalıştırın (Caddyfile yeniden üretilir).
install-release:
	$(NEED_ROOT)
	$(RELEASE) deploy

# git pull --ff-only + install-release (panelden güncellemenin komut satırı karşılığı).
# git, deponun sahibiyle çalışır (root'a ait olmayan klonda .git'e root dosyası bırakmaz). Dağıtım başarısızsa
# (derleme 2, sağlık/geri dönüş 3/4) depo önceki commit'e döner: kurulu sürüm göstergesi çalışan sürümle
# tutarlı kalır ve bir sonraki install-release bozuk commit'i yeniden denemez (ajanın update işiyle aynı).
update:
	$(NEED_ROOT)
	@owner=$$(stat -c %U $(CURDIR)); \
	g() { if [ "$$owner" = "$$(id -un)" ]; then git -c safe.directory=$(CURDIR) -C $(CURDIR) "$$@"; \
	      else runuser -u "$$owner" -- git -C $(CURDIR) "$$@"; fi; }; \
	prev=$$(g rev-parse HEAD) || exit 1; \
	g pull --ff-only || exit 1; \
	rc=0; $(RELEASE) deploy || rc=$$?; \
	if [ $$rc -ne 0 ]; then \
		g reset -q --hard "$$prev"; \
		echo "güncelleme başarısız (çıkış $$rc); depo önceki commit'e döndü: $$prev" >&2; exit $$rc; \
	fi

# Önceki sürüme (prev) döner.
rollback:
	$(NEED_ROOT)
	$(RELEASE) rollback

release-status:
	@$(RELEASE) status

up:
	$(NEED_ROOT)
	systemctl start clickhouse-server kyr-analyzer.target caddy

down:
	$(NEED_ROOT)
	systemctl stop kyr-analyzer.target $(UNITS)

# collector -> api yeniden başlatır ve sağlık bekler (kyr.env değiştikten sonra).
restart:
	$(NEED_ROOT)
	$(RELEASE) restart

logs:
	journalctl -f -n 100 -u kyr-collector -u kyr-api

ps:
	@systemctl --no-pager status clickhouse-server $(UNITS) caddy kyr-agent.path kyr-agent-check.timer | grep -E '^(●|○|×| +(Loaded|Active):)' || true

ch:
	$(NEED_ROOT)
ifeq ($(strip $(Q)),)
	@$(WITH_ENV) $(CH_CLI) -d $(CH_DB)
else
	@$(WITH_ENV) $(CH_CLI) -d $(CH_DB) -q "$$Q"
endif

# Yonetici parolasini sorar, bcrypt hash'ini kyr.env'e tek tirnakli yazar (parola arguman/ekranda gorunmez).
# Yalniz kullanici tablosu bosken (ilk acilis) etkilidir; mevcut kullanici icin: sudo kyr-admin reset-password <ad>
admin-password:
	$(NEED_ROOT)
	@read -rs -p "Yonetici parolasi: " pw; echo; \
	[ -n "$$pw" ] || { echo "parola bos olamaz" >&2; exit 1; }; \
	hash=$$(printf '%s\n' "$$pw" | $(KYR_LIB)/current/api hash-password) || exit 1; \
	unset pw; \
	case "$$hash" in '$$2'*) ;; *) echo "beklenmeyen hash cikti" >&2; exit 1;; esac; \
	rest=$$(grep -v '^KYR_ADMIN_PASSWORD_HASH=' $(KYR_ENV) || true); \
	{ [ -z "$$rest" ] || printf '%s\n' "$$rest"; printf "KYR_ADMIN_PASSWORD_HASH='%s'\n" "$$hash"; } > $(KYR_ENV).tmp && \
	chown --reference=$(KYR_ENV) $(KYR_ENV).tmp && chmod --reference=$(KYR_ENV) $(KYR_ENV).tmp && \
	mv -f $(KYR_ENV).tmp $(KYR_ENV) && \
	echo "$(KYR_ENV) guncellendi (KYR_ADMIN_PASSWORD_HASH)"

# --- Test -----------------------------------------------------------------------
test:
	cd backend && go test ./... -race

# Varsayılan: yerel ClickHouse, kyr_test kullanıcısı (install.sh --dev; yalnız kyr_test_* veritabanları).
# TEST_BACKEND=docker: geçici docker-compose.test.yml ClickHouse'u (127.0.0.1:19000, kyr kullanıcısı).
test-integration:
ifeq ($(TEST_BACKEND),docker)
	$(TEST_ENV) \
	docker compose -f docker-compose.test.yml up -d --wait && \
	( cd backend && KYR_TEST_CLICKHOUSE=127.0.0.1:19000 KYR_TEST_CLICKHOUSE_USER=kyr go test ./... -race ); \
	rc=$$?; docker compose -f docker-compose.test.yml down -v; exit $$rc
else
	@[ -r $(KYR_TEST_ENV) ] || { echo "$(KYR_TEST_ENV) okunamadi: sunucuyu 'install.sh --dev' ile kurun ya da TEST_BACKEND=docker kullanin" >&2; exit 1; }
	set -a; . $(KYR_TEST_ENV); set +a; \
	cd backend && go test ./... -race
endif

replay:
	cd tools/replay && go run . -file ../../backend/testdata/fortigate/traffic_forward.log $(ARGS)

# --- Hız doğrulaması (tools/bench, geliştirme) -------------------------------------
# Yalnızca test ClickHouse'u (docker-compose.test.yml: kyr-test, 127.0.0.1:19000, bellek tavanı 2.5 GB)
# ve ayrı kyr_bench veritabanı kullanılır; üretim verisine dokunulmaz.
BENCH_COMPOSE := docker compose -f docker-compose.test.yml -f tools/bench/docker-compose.bench.yml
BENCH_API_ADDR ?= 127.0.0.1:18080
BENCH_N ?= 50
BENCH_CHUNKS ?= 0 1 2 3 4 5 6 7 8 9
BENCH_MIN_FREE_GB ?= 30
BENCH_BIN := tools/bench/.bin

bench-up:
	$(TEST_ENV) $(BENCH_COMPOSE) up -d --wait

# 10 x 10 M satır (her parça 3 günlük dilim, son 30 gün); boş disk 30 GB altına inerse durur.
bench-seed: bench-up
	@$(TEST_ENV) \
	( cd tools/bench && go run . -migrate ) || exit 1; \
	anchor=$$(date +%s%3N); start=$$(date +%s); \
	mkdir -p $(BENCH_BIN) && echo $$anchor > $(BENCH_BIN)/anchor; \
	for i in $(BENCH_CHUNKS); do \
		free=$$(df --output=avail -BG / | tail -1 | tr -dc 0-9); \
		[ "$$free" -ge $(BENCH_MIN_FREE_GB) ] || { echo "boş disk $${free}G < $(BENCH_MIN_FREE_GB)G, durduruldu" >&2; exit 1; }; \
		t0=$$(date +%s); \
		$(BENCH_COMPOSE) exec -T clickhouse clickhouse-client -u kyr -d kyr_bench \
			--param_chunk=$$i --param_anchor=$$anchor < tools/bench/seed.sql || exit 1; \
		echo "parça $$i: $$(( $$(date +%s) - t0 )) sn, boş disk $$(df --output=avail -h / | tail -1)"; \
	done; \
	echo "toplam: $$(( $$(date +%s) - start )) sn"; \
	$(BENCH_COMPOSE) exec -T clickhouse clickhouse-client -u kyr -d kyr_bench -q " \
		SELECT table, sum(rows) AS rows, formatReadableSize(sum(data_compressed_bytes)) AS disk, \
			formatReadableSize(sum(data_uncompressed_bytes)) AS raw, \
			round(sum(data_uncompressed_bytes) / sum(data_compressed_bytes), 1) AS ratio, count() AS parts \
		FROM system.parts WHERE database = 'kyr_bench' AND active GROUP BY table ORDER BY table FORMAT PrettyCompact"

# Geçici bir api süreci (host'ta, kyr_bench'e bağlı) başlatır, ölçer ve kapatır.
# Parola KYR_BENCH_PASSWORD'dan okunur; hash'i anlık üretilir.
bench:
	@[ -n "$$KYR_BENCH_PASSWORD" ] || { echo "KYR_BENCH_PASSWORD gerekli" >&2; exit 1; }
	@mkdir -p $(BENCH_BIN) && ( cd backend && go build -o ../$(BENCH_BIN)/api ./cmd/api )
	@$(TEST_ENV) \
	hash=$$(printf '%s\n' "$$KYR_BENCH_PASSWORD" | $(BENCH_BIN)/api hash-password) || exit 1; \
	CLICKHOUSE_ADDR=127.0.0.1:19000 CLICKHOUSE_DB=kyr_bench KYR_API_ADDR=$(BENCH_API_ADDR) \
		KYR_ADMIN_USER=admin KYR_ADMIN_PASSWORD_HASH="$$hash" KYR_COOKIE_SECURE=false \
		$(BENCH_BIN)/api > $(BENCH_BIN)/api.log 2>&1 & pid=$$!; \
	trap 'kill $$pid 2>/dev/null; wait $$pid 2>/dev/null' EXIT; \
	for i in $$(seq 60); do curl -fs http://$(BENCH_API_ADDR)/api/health > /dev/null && break; sleep 1; done; \
	curl -fs http://$(BENCH_API_ADDR)/api/health > /dev/null || { echo "bench api hazır değil" >&2; cat $(BENCH_BIN)/api.log >&2; exit 1; }; \
	sleep 1; kill -0 $$pid 2>/dev/null || { echo "bench api süreci çıktı (port $(BENCH_API_ADDR) başka bir süreçte kullanımda olabilir; eski bench api'yi durdurun)" >&2; cat $(BENCH_BIN)/api.log >&2; exit 1; }; \
	cd tools/bench && go run . -addr http://$(BENCH_API_ADDR) -user admin -n $(BENCH_N) $(ARGS)

# Alım kapasitesi: geçici collector + replay, kademeli EPS (test ClickHouse, kyr_ingest DB).
bench-ingest:
	$(TEST_ENV) tools/bench/ingest.sh $(ARGS)

bench-clean:
	$(TEST_ENV) \
	$(BENCH_COMPOSE) exec -T clickhouse clickhouse-client -u kyr -q "DROP DATABASE IF EXISTS kyr_bench SYNC"

bench-down:
	$(TEST_ENV) $(BENCH_COMPOSE) down -v

# --- Web (React SPA) ------------------------------------------------------
# Yerel Node.js 22 (install.sh /usr/local/lib/nodejs'e kurar). Üretim derlemesi: sudo make build.
web-npm:
	cd web && npm $(ARGS)

web-test:
	cd web && npm ci && npx vitest run && npx tsc --noEmit

web-build:
	cd web && npm ci && npm run build

# --- Yedekleme (ClickHouse BACKUP/RESTORE) -------------------------------
# Yedekler $(CH_BACKUPS) altına (Disk('backups'), deploy/clickhouse/config.d/backups.xml)
# clickhouse kullanıcısına ait olarak yazılır; hedefler root ister.
KEEP ?= 7
export KEEP

# Yedek alır; en yeni KEEP adedi dışındakileri budar.
backup:
	$(NEED_ROOT)
	@printf '%s' "$$KEEP" | grep -Eq '^[1-9][0-9]*$$' || { echo "KEEP pozitif tam sayı olmalı (örn. 7)" >&2; exit 1; }
	@$(WITH_ENV) \
	need=$$($(CH_CLI) -q "SELECT toUInt64(sum(bytes_on_disk)) FROM system.parts WHERE database = '$(CH_DB)' AND active") || exit 1; \
	free=$$(df --output=avail -B1 $(CH_BACKUPS)/.. | tail -1 | tr -dc 0-9); \
	[ "$$free" -ge "$${need:-0}" ] || { echo "boş disk yedek için yetersiz (gerekli $$need bayt, boş $$free bayt)" >&2; exit 1; }; \
	name=kyr-$$(date +%Y%m%d-%H%M%S).zip; \
	$(CH_CLI) -q "BACKUP DATABASE $(CH_DB) EXCEPT TABLES geo_country_dict, geo_asn_dict, geo_country_stage, geo_asn_stage TO Disk('backups', '$$name')" || exit 1; \
	echo "yedek alındı: $$name"; \
	ls -1 $(CH_BACKUPS)/kyr-*.zip 2>/dev/null | sort -r | tail -n +$$((KEEP+1)) | xargs -r rm --

# Silinmiş (archives.deleted=1) logs arşivlerinin dosyalarını kaldırır. Yalnız ^[0-9]{8}$ kimlikleri için
# $(CH_BACKUPS)/archive/logs-<id>.zip silinir; symlink ve başka hiçbir yol izlenmez/silinmez
# ($(CH_BACKUPS)'ın gerçek yolu kendisine eşit olmalı). Idempotent: dosya yoksa sessizce geçer.
# Dosyası kalkan (ya da zaten olmayan) kimlikler archives'te deleted=2 (temizlendi) işaretlenir; janitor
# deleted=1 satır kaldığı sürece bu işi yeniden ister. Host ajanı `archive-prune` işiyle root olarak çalıştırır.
# Sorgular veritabanını açıkça belirtir (kyr kullanıcısının varsayılan veritabanı default'tur).
archive-prune:
	@$(WITH_ENV) \
	ids=$$($(CH_CLI) -q "SELECT partition FROM $(CH_DB).archives FINAL WHERE deleted = 1 ORDER BY partition") || exit 1; \
	bdir="$(CH_BACKUPS)"; dir="$$bdir/archive"; rc=0; have=0; \
	if [ -d "$$bdir" ]; then \
		[ "$$(cd "$$bdir" && pwd -P)" = "$$bdir" ] || { echo "$$bdir gerçek yol değil (symlink?); işlem iptal" >&2; exit 1; }; \
		if [ -d "$$dir" ] && [ ! -L "$$dir" ]; then have=1; \
		elif [ -e "$$dir" ] || [ -L "$$dir" ]; then echo "arşiv dizini güvenli değil; işlem iptal" >&2; exit 1; fi; \
	fi; \
	for id in $$ids; do \
		printf '%s' "$$id" | grep -Eq '^[0-9]{8}$$' || { echo "geçersiz kimlik atlandı: $$id" >&2; continue; }; \
		f="$$dir/logs-$$id.zip"; \
		if [ -L "$$f" ]; then echo "symlink atlandı: $$f" >&2; rc=1; continue; fi; \
		if [ "$$have" = 1 ] && [ -f "$$f" ]; then unlink "$$f" && echo "arşiv silindi: logs-$$id.zip" || { rc=1; continue; }; fi; \
		$(CH_CLI) -q "INSERT INTO $(CH_DB).archives (partition, created_at, bytes, deleted) VALUES ('$$id', now64(3), 0, 2)" || rc=1; \
	done; exit $$rc

# Mevcut yedekleri listeler (en yeni en altta).
backups:
	$(NEED_ROOT)
	@ls -lhtr $(CH_BACKUPS)/ 2>/dev/null || echo "yedek yok"

# Kullanım: sudo make restore NAME=kyr-YYYYMMDD-HHMMSS.zip CONFIRM=yes
# NAME/CONFIRM make tarafından komut metnine açılmaz; komut satırı değişkenleri ortam olarak gelir
# ve kabukta "$$NAME" ile okunur. Önce regex ile doğrulanır.
# Yedekteki panel oturumları silinir: yedekten sonra kapatılmış bir oturum yeniden açılmaz, herkes yeniden girer.
# Başarısızlıkta servisler bilerek yeniden BAŞLATILMAZ (bkz. docs/backup.md).
restore:
	$(NEED_ROOT)
	@[ -n "$$NAME" ] || { echo "NAME gerekli (örn. sudo make restore NAME=kyr-20260101-030000.zip CONFIRM=yes; liste: sudo make backups)" >&2; exit 1; }
	@printf '%s' "$$NAME" | grep -Eq '^kyr-[0-9]{8}-[0-9]{6}\.zip$$' || { echo "geçersiz yedek adı (kyr-YYYYMMDD-HHMMSS.zip bekleniyor)" >&2; exit 1; }
	@[ "$$CONFIRM" = "yes" ] || { echo "geri yükleme mevcut kyr veritabanını siler; CONFIRM=yes ekleyin" >&2; exit 1; }
	@test -f "$(CH_BACKUPS)/$$NAME" || { echo "yedek bulunamadı: $$NAME (liste: sudo make backups)" >&2; exit 1; }
	@$(WITH_ENV) \
	{ systemctl stop $(UNITS) \
	&& $(CH_CLI) -q "DROP DATABASE $(CH_DB) SYNC" \
	&& $(CH_CLI) -q "RESTORE DATABASE $(CH_DB) FROM Disk('backups', '$$NAME')" \
	&& $(CH_CLI) -q "TRUNCATE TABLE IF EXISTS $(CH_DB).sessions" \
	&& systemctl start $(UNITS); } || { \
		echo "geri yükleme başarısız: kyr veritabanı silinmiş olabilir; collector/api durduruldu (otomatik başlatılmadı)." >&2; \
		echo "UDP logları servis kapalıyken kaybolur; TCP gönderenler cihazda birikir." >&2; \
		echo "Düzeltmek için: sudo make restore NAME=<başka yedek> CONFIRM=yes veya sudo systemctl start kyr-collector kyr-api (boş şema migration ile yeniden kurulur)" >&2; \
		exit 1; }
