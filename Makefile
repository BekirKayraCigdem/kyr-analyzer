SHELL := /bin/bash
PATH := $(PATH):/usr/local/go/bin
Q ?=

.PHONY: up down logs ps test test-integration ch replay

up:
	mkdir -p data/spool
	docker compose up -d --build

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
	docker compose exec clickhouse bash -c 'clickhouse-client -u kyr -d kyr --password "$$CLICKHOUSE_PASSWORD"'
else
	docker compose exec -T clickhouse bash -c 'clickhouse-client -u kyr -d kyr --password "$$CLICKHOUSE_PASSWORD" -q "$$0"' "$(Q)"
endif

replay:
	cd tools/replay && go run . -file ../../backend/testdata/fortigate/traffic_forward.log $(ARGS)
