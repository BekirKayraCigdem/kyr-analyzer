SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin
Q ?=

.PHONY: admin-password up down logs ps test test-integration ch replay

up:
	mkdir -p data/spool data/caddy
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
