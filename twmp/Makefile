# twmp local development. Run from twmp/ (or `make -C twmp <target>`).
# The Go module lives at the repository root, so go commands run there.

.PHONY: help up down db db-reset serve serve-debug test live-ai vet fmt docker-build

ROOT := ..
PG_PORT ?= $(or $(TWMP_PG_PORT),5491)
LOCAL_DB := postgres://twmp:twmp@localhost:$(PG_PORT)/twmp?sslmode=disable
# Tests have their own database: settings changed in the dev site's admin
# (limits, say) would fail them.
TEST_DB := postgres://twmp:twmp@localhost:$(PG_PORT)/twmp_test?sslmode=disable
# ENV loads the repository's .env (game keys, a Claude key), if there is
# one, into a recipe's shell without echoing it.
ENV := set -a; [ -f .env ] && . ./.env; set +a
# DEV_SECRET seals players' Claude keys in the local database only.
DEV_SECRET := twmp-local-dev-secret-not-for-production

help: ## Show this help
	@grep -h -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*## "}; {printf "  %-12s %s\n", $$1, $$2}'

up: ## Start the local Postgres (docker compose) and wait for it
	@docker compose up -d
	@for i in $$(seq 1 30); do docker compose exec postgres pg_isready -U twmp -q && exit 0; sleep 1; done; \
		echo "Postgres not ready after 30s (see: docker compose logs postgres)"; exit 1

down: ## Stop the local Postgres (keeps data)
	@docker compose down

db: ## Open psql on the local database
	@docker compose exec postgres psql -U twmp twmp

db-reset: ## Wipe the local database and start fresh
	@docker compose down -v
	@$(MAKE) --no-print-directory up

serve: up ## Run twmp in dev mode on http://localhost:8090 (sign-in links print here; .env loaded)
	@cd $(ROOT) && $(ENV) && DATABASE_URL="$${DATABASE_URL:-$(LOCAL_DB)}" TWMP_DEV=1 \
		TWMP_ADMIN_EMAILS="$${TWMP_ADMIN_EMAILS:-sysop@example.com}" \
		TWMP_SECRET_KEY="$${TWMP_SECRET_KEY:-$(DEV_SECRET)}" \
		go run ./twmp/cmd/twmp -data twmp/twmp-data

serve-debug: up ## Like serve, logging at debug level: every Bridge utterance, verdict and browser event, to stderr and twmp/twmp-data/debug.log
	@cd $(ROOT) && $(ENV) && DATABASE_URL="$${DATABASE_URL:-$(LOCAL_DB)}" TWMP_DEV=1 TW_LOG_LEVEL=debug \
		TWMP_ADMIN_EMAILS="$${TWMP_ADMIN_EMAILS:-sysop@example.com}" \
		TWMP_SECRET_KEY="$${TWMP_SECRET_KEY:-$(DEV_SECRET)}" \
		go run ./twmp/cmd/twmp -data twmp/twmp-data 2>&1 | tee -a twmp/twmp-data/debug.log

test: up ## Run twmp's tests against the local Postgres
	@docker compose exec -T postgres psql -U twmp -d twmp -tAc "SELECT 1 FROM pg_database WHERE datname = 'twmp_test'" | grep -q 1 || \
		docker compose exec -T postgres createdb -U twmp twmp_test
	@cd $(ROOT) && TWMP_TEST_DATABASE_URL="$(TEST_DB)" TWMP_TEST_REQUIRE_DB=1 go test ./twmp/...

live-ai: ## Try script writing and Ask on the real Claude API (CLAUDE_API_KEY in .env; costs cents)
	@cd $(ROOT) && $(ENV) && ANTHROPIC_API_KEY="$${ANTHROPIC_API_KEY:-$$CLAUDE_API_KEY}" \
		go test -tags live -run TestLive -v -count=1 ./twmp/internal/scriptai

vet: ## go vet and gofmt check
	@cd $(ROOT) && go vet ./twmp/... && test -z "$$(gofmt -l twmp)"

docker-build: ## Build the production image as Dokku would
	@cd $(ROOT) && docker build -f twmp/Dockerfile -t twmp:dev .
