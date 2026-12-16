SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin
Q ?=

.PHONY: admin-password up down logs ps test test-integration ch replay bench-up bench-seed bench bench-clean bench-down web-prep web-npm web-test web-build backup backups restore archive-prune

up:
	mkdir -p data/spool data/caddy data/geoip data/alerts
	docker compose up -d --build

# Yonetici parolasini sorar, bcrypt hash'ini .env'e tek tirnakli yazar (parola arguman/ekranda gorunmez).
admin-password:
	@docker image inspect kyr-backend:local >/dev/null 2>&1 || docker compose build api
	@read -rs -p "Yonetici parolasi: " pw; echo; \
	[ -n "$$pw" ] || { echo "parola bos olamaz" >&2; exit 1; }; \
	hash=$$(printf '%s\n' "$$pw" | docker compose run --rm --no-deps -T --entrypoint /api api hash-password) || exit 1; \
	unset pw; \
	case "$$hash" in '$$2'*) ;; *) echo "beklenmeyen hash cikti" >&2; exit 1;; esac; \
	touch .env; \
	rest=$$(grep -v '^KYR_ADMIN_PASSWORD_HASH=' .env || true); \
	{ [ -z "$$rest" ] || printf '%s\n' "$$rest"; printf "KYR_ADMIN_PASSWORD_HASH='%s'\n" "$$hash"; } > .env; \
	echo ".env guncellendi (KYR_ADMIN_PASSWORD_HASH)"

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

test:
	cd backend && go test ./... -race

test-integration:
	set -a; . ./.env; set +a; \
	docker compose -f docker-compose.test.yml up -d --wait && \
	( cd backend && KYR_TEST_CLICKHOUSE=127.0.0.1:19000 CLICKHOUSE_PASSWORD="$$CLICKHOUSE_PASSWORD" go test ./... -race ); \
	rc=$$?; docker compose -f docker-compose.test.yml down -v; exit $$rc

ch:
ifeq ($(strip $(Q)),)
	docker compose exec clickhouse bash -c 'clickhouse-client -u kyr -d kyr'
else
	docker compose exec -T clickhouse bash -c 'clickhouse-client -u kyr -d kyr -q "$$0"' "$(Q)"
endif

replay:
	cd tools/replay && go run . -file ../../backend/testdata/fortigate/traffic_forward.log $(ARGS)

# --- Hız doğrulaması (tools/bench) ---------------------------------------
# Yalnızca test ClickHouse'u (kyr-test, 127.0.0.1:19000, bellek tavanı 2.5 GB)
# ve ayrı kyr_bench veritabanı kullanılır; üretim verisine dokunulmaz.
BENCH_COMPOSE := docker compose -f docker-compose.test.yml -f tools/bench/docker-compose.bench.yml
BENCH_API_ADDR ?= 127.0.0.1:18080
BENCH_N ?= 50
BENCH_CHUNKS ?= 0 1 2 3 4 5 6 7 8 9
BENCH_MIN_FREE_GB ?= 30
BENCH_BIN := tools/bench/.bin

bench-up:
	set -a; . ./.env; set +a; $(BENCH_COMPOSE) up -d --wait

# 10 x 10 M satır (her parça 3 günlük dilim, son 30 gün); boş disk 30 GB altına inerse durur.
bench-seed: bench-up
	@set -a; . ./.env; set +a; \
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
	@set -a; . ./.env; set +a; \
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
	tools/bench/ingest.sh $(ARGS)

bench-clean:
	set -a; . ./.env; set +a; \
	$(BENCH_COMPOSE) exec -T clickhouse clickhouse-client -u kyr -q "DROP DATABASE IF EXISTS kyr_bench SYNC"

bench-down:
	set -a; . ./.env; set +a; $(BENCH_COMPOSE) down -v

# --- Web (React SPA) ------------------------------------------------------
# node yalnızca konteynerde; web/node_modules adlandırılmış volume'da tutulur.
# -u ile çalıştığından npm önbelleği /app/.npm-cache altındadır.
WEB_RUN = docker run --rm -u $$(id -u):$$(id -g) -e HOME=/app/.npm-cache -e npm_config_cache=/app/.npm-cache \
	-v $(CURDIR)/web:/app -v kyr-web-node-modules:/app/node_modules -w /app node:22-alpine

web-prep:
	@mkdir -p web/node_modules
	@docker run --rm -v kyr-web-node-modules:/app/node_modules node:22-alpine chown $$(id -u):$$(id -g) /app/node_modules

web-npm: web-prep
	$(WEB_RUN) npm $(ARGS)

web-test: web-prep
	$(WEB_RUN) sh -c 'npm ci && npx vitest run && npx tsc --noEmit'

web-build:
	docker compose build web

# --- Yedekleme (ClickHouse BACKUP/RESTORE) -------------------------------
# Yedekler konteyner içinde /var/lib/clickhouse/backups/ altına yazılır (host: data/clickhouse/backups/,
# uid 101 sahibi). Host kullanıcısı okuyamadığı için listeleme/budama konteyner içinden yapılır.
COMPOSE ?= docker compose
CH_CLI = $(COMPOSE) exec -T clickhouse clickhouse-client -u kyr
BACKUP_DIR := /var/lib/clickhouse/backups
KEEP ?= 7
export KEEP

# Yedek alır; en yeni KEEP adedi dışındakileri budar.
backup:
	@printf '%s' "$$KEEP" | grep -Eq '^[1-9][0-9]*$$' || { echo "KEEP pozitif tam sayı olmalı (örn. 7)" >&2; exit 1; }
	@mkdir -p data
	@need=$$($(CH_CLI) -q "SELECT toUInt64(sum(bytes_on_disk)) FROM system.parts WHERE database = 'kyr' AND active") || exit 1; \
	free=$$(df --output=avail -B1 data | tail -1 | tr -dc 0-9); \
	[ "$$free" -ge "$${need:-0}" ] || { echo "boş disk yedek için yetersiz (gerekli $$need bayt, boş $$free bayt)" >&2; exit 1; }
	@name=kyr-$$(date +%Y%m%d-%H%M%S).zip; \
	$(CH_CLI) -q "BACKUP DATABASE kyr EXCEPT TABLES geo_country_dict, geo_asn_dict, geo_country_stage, geo_asn_stage TO Disk('backups', '$$name')" || exit 1; \
	echo "yedek alındı: $$name"; \
	$(COMPOSE) exec -T clickhouse sh -c 'ls -1 $(BACKUP_DIR)/kyr-*.zip 2>/dev/null | sort -r | tail -n +$$(($$1+1)) | xargs -r rm --' sh "$$KEEP"

# Silinmiş (archives.deleted=1) logs arşivlerinin dosyalarını kaldırır. Yalnız ^[0-9]{8}$ kimlikleri için
# data/clickhouse/backups/archive/logs-<id>.zip silinir; symlink ve başka hiçbir yol izlenmez/silinmez
# (data/clickhouse/backups'ın gerçek yolu beklenen yola eşit olmalı). Idempotent: dosya yoksa sessizce geçer.
# Dosyası kalkan (ya da zaten olmayan) kimlikler archives'te deleted=2 (temizlendi) işaretlenir; janitor
# deleted=1 satır kaldığı sürece bu işi yeniden ister. Host ajanı `archive-prune` işiyle root olarak çalıştırır.
# Sorgular kyr veritabanını açıkça belirtir (kyr kullanıcısının varsayılan veritabanı default'tur).
archive-prune:
	@ids=$$($(CH_CLI) -q "SELECT partition FROM kyr.archives FINAL WHERE deleted = 1 ORDER BY partition") || exit 1; \
	dir=data/clickhouse/backups/archive; rc=0; have=0; \
	if [ -d data/clickhouse/backups ]; then \
		[ "$$(cd data/clickhouse/backups && pwd -P)" = "$$(pwd -P)/data/clickhouse/backups" ] || { echo "data/clickhouse/backups gerçek yol değil (symlink?); işlem iptal" >&2; exit 1; }; \
		if [ -d "$$dir" ] && [ ! -L "$$dir" ]; then have=1; \
		elif [ -e "$$dir" ] || [ -L "$$dir" ]; then echo "arşiv dizini güvenli değil; işlem iptal" >&2; exit 1; fi; \
	fi; \
	for id in $$ids; do \
		printf '%s' "$$id" | grep -Eq '^[0-9]{8}$$' || { echo "geçersiz kimlik atlandı: $$id" >&2; continue; }; \
		f="$$dir/logs-$$id.zip"; \
		if [ -L "$$f" ]; then echo "symlink atlandı: $$f" >&2; rc=1; continue; fi; \
		if [ "$$have" = 1 ] && [ -f "$$f" ]; then unlink "$$f" && echo "arşiv silindi: logs-$$id.zip" || { rc=1; continue; }; fi; \
		$(CH_CLI) -q "INSERT INTO kyr.archives (partition, created_at, bytes, deleted) VALUES ('$$id', now64(3), 0, 2)" || rc=1; \
	done; exit $$rc

# Mevcut yedekleri listeler (en yeni en altta).
backups:
	@$(COMPOSE) exec -T clickhouse sh -c 'ls -lhtr $(BACKUP_DIR)/ 2>/dev/null || echo "yedek yok"'

# Kullanım: make restore NAME=kyr-YYYYMMDD-HHMMSS.zip CONFIRM=yes
# NAME/CONFIRM make tarafından komut metnine açılmaz; komut satırı değişkenleri ortam olarak gelir
# ve kabukta "$$NAME" ile okunur. Önce regex ile doğrulanır.
# Başarısızlıkta servisler bilerek yeniden BAŞLATILMAZ (bkz. docs/backup.md).
restore:
	@[ -n "$$NAME" ] || { echo "NAME gerekli (örn. make restore NAME=kyr-20260101-030000.zip CONFIRM=yes; liste: make backups)" >&2; exit 1; }
	@printf '%s' "$$NAME" | grep -Eq '^kyr-[0-9]{8}-[0-9]{6}\.zip$$' || { echo "geçersiz yedek adı (kyr-YYYYMMDD-HHMMSS.zip bekleniyor)" >&2; exit 1; }
	@[ "$$CONFIRM" = "yes" ] || { echo "geri yükleme mevcut kyr veritabanını siler; CONFIRM=yes ekleyin" >&2; exit 1; }
	@$(COMPOSE) exec -T clickhouse test -f "$(BACKUP_DIR)/$$NAME" || { echo "yedek bulunamadı veya clickhouse erişilemiyor: $$NAME (liste: make backups)" >&2; exit 1; }
	@{ $(COMPOSE) stop collector api \
	&& $(CH_CLI) -q "DROP DATABASE kyr SYNC" \
	&& $(CH_CLI) -q "RESTORE DATABASE kyr FROM Disk('backups', '$$NAME')" \
	&& $(COMPOSE) up -d collector api; } || { \
		echo "geri yükleme başarısız: kyr veritabanı silinmiş olabilir; collector/api durduruldu (otomatik başlatılmadı)." >&2; \
		echo "UDP logları servis kapalıyken kaybolur; TCP gönderenler cihazda birikir." >&2; \
		echo "Düzeltmek için: make restore NAME=<başka yedek> CONFIRM=yes veya docker compose up -d collector api (boş şema migration ile yeniden kurulur)" >&2; \
		exit 1; }
