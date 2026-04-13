# Strategizer — developer entrypoints.
#
# Common workflow:
#   make test          # unit tests
#   make build         # build all binaries to ./bin
#   make up            # docker-compose up the whole stack
#   make smoke         # ingest a sample doc + ask a question via api-gateway

SERVICES := api-gateway ingestion embedding vectorstore llm-gateway rag ui
BIN := ./bin

.PHONY: all build test vet tidy clean up down logs smoke

all: vet test build

build:
	@mkdir -p $(BIN)
	@for s in $(SERVICES); do \
	  echo "→ building $$s"; \
	  CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN)/$$s ./cmd/$$s || exit 1; \
	done

test:
	go test -race -count=1 ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BIN)

up:
	docker compose up --build -d

down:
	docker compose down -v

logs:
	docker compose logs -f --tail=200

# End-to-end smoke test against a running stack. Requires curl + jq.
# Override SMOKE_KEY if your .env sets custom API_KEYS.
SMOKE_KEY ?= dev-secret-change-me
smoke:
	@echo "→ ingesting sample doc"
	@curl -sS -X POST http://localhost:8080/v1/documents \
	  -H 'Content-Type: application/json' \
	  -H 'X-API-Key: $(SMOKE_KEY)' \
	  -d '{"client_id":"acme","title":"brand voice","text":"ACME uses a friendly, optimistic tone on LinkedIn. Always use sentence case in headlines. Never use exclamation marks in B2B copy. Our hero color is teal #00B8A9."}' | jq .
	@sleep 1
	@echo "→ asking a question"
	@curl -sS -X POST http://localhost:8080/v1/answer \
	  -H 'Content-Type: application/json' \
	  -H 'X-API-Key: $(SMOKE_KEY)' \
	  -d '{"client_id":"acme","question":"What tone should I use on LinkedIn?","top_k":3}' | jq .