# Strategizer — Phase 1: Client Knowledge Workbench

> Internal AI workbench for **Moon Light** marketing agency. Phase 1 ships
> a per-client RAG knowledge base — every team member (strategy, content,
> ads, SEO) can ask plain-English questions about a specific client and get
> grounded answers with citations.

This is **Phase 1** of a three-phase roadmap:

| Phase | What | Status |
|-------|------|--------|
| 1 | Per-client knowledge base + RAG assistant | ✅ this repo |
| 2 | Content + ads/SEO performance copilots, on top of Phase 1 | planned |
| 3 | "Strategizer" — strategy generation grounded in 1+2 | planned |

The order matters: a strategy tool that fabricates context is worse than
no tool. Phase 1 builds the substrate (client knowledge, multi-provider
LLM access, observability, resilience). Phases 2 and 3 reuse it.

## Architecture

Seven Go services, each with a single responsibility, communicating over
HTTP/JSON. The api-gateway is the only public API entry point; the UI
service provides the browser-based interface for team members.

```
                      ┌──────────────┐
   browser ────────▶  │     ui       │  static HTML/JS + API proxy
                      └──────┬───────┘
                             │
                      ┌──────┴───────┐
   client ──HTTPS──▶  │ api-gateway  │  auth · rate-limit · proxy
                      └──────┬───────┘
                             │
              ┌──────────────┼──────────────┐
              ▼                             ▼
       ┌────────────┐                ┌────────────┐
       │ ingestion  │                │    rag     │
       └─────┬──────┘                └──┬──────┬──┘
             │                          │      │
             ▼                          ▼      ▼
       ┌────────────┐            ┌────────────┐ ┌──────────────┐
       │ embedding  │◀───────────│ embedding  │ │ llm-gateway  │
       └─────┬──────┘            └────────────┘ └──────┬───────┘
             │                                          │
             ▼                                          ▼
       ┌────────────┐                          ┌──────────────────┐
       │vectorstore │◀─── search ──────────────│ Anthropic/OpenAI │
       └────────────┘                          │ Gemini / local   │
                                               └──────────────────┘
```

| Service | Port | Responsibility |
|---|---|---|
| `ui`          | 8090 | Web interface — chat + document upload; proxies to api-gateway |
| `api-gateway` | 8080 | API-key auth, per-key token-bucket rate limit, reverse proxy |
| `ingestion`   | 8081 | Accept document → chunk → embed → store |
| `embedding`   | 8082 | Multi-provider embeddings (OpenAI · local-stub) |
| `vectorstore` | 8083 | In-memory cosine-similarity index, JSON snapshot persistence |
| `llm-gateway` | 8084 | Multi-provider chat (Anthropic · OpenAI · Gemini · local-stub) |
| `rag`         | 8085 | Embed query → retrieve → assemble prompt → call LLM → cited answer |

### Per-service layout (clean architecture)

```
internal/<service>/
  domain/         # entities + pure logic, no I/O
  port/           # interfaces the use cases depend on
  app/            # use cases — orchestrate domain + ports
  adapter/in/http/    # HTTP handlers (transport)
  adapter/out/...     # outbound clients (LLM providers, sibling services)
cmd/<service>/main.go   # composition root: wire env → adapters → app
```

### Shared `pkg/`

Pure-stdlib building blocks every service composes:

* `pkg/config`         — env-var loader (no struct tags)
* `pkg/idgen`          — ULID-shaped 26-char sortable ids
* `pkg/observability`  — JSON slog, Prometheus-text metrics, W3C trace context
* `pkg/resilience`     — circuit breaker, retry w/ jitter, token bucket
* `pkg/httpx`          — server (graceful shutdown), middleware chain, retrying client
* `pkg/health`         — `/healthz` (liveness) and `/readyz` (readiness checks)

## Why this design

* **Dependency-free Go.** The whole repo has zero `require` lines in
  `go.mod`. Every dependency is one less CVE to patch and one fewer
  surprise on a Friday.
* **Microservices, but only seven.** Each service has a clear failure
  domain and can scale independently. The vector store is a singleton in
  Phase 1 because it owns local state; the UI embeds its assets via
  `go:embed`; everything else is horizontally scalable.
* **Multi-provider LLM, by construction.** Adding a new chat or embedding
  backend means writing one file and registering it in `main.go` — no
  app-layer changes. We default to a deterministic local stub so the dev
  stack runs without any API keys.
* **Citations are mandatory.** The RAG service refuses to format an
  answer without numbering the chunks and asks the model to refuse if
  the answer is not in the context. This is the single line that
  separates useful RAG from confident hallucination.
* **Observability is built in, not bolted on.** Every service ships
  structured JSON logs with request id + W3C trace id, a Prometheus
  `/metrics` endpoint for HTTP latency/count, and `/healthz`/`/readyz`
  endpoints. Adding an OTLP exporter later is a one-package swap because
  trace context is already propagated end-to-end.
* **Resilience patterns are wired into every outbound call.** The
  `httpx.Client` integrates with a circuit breaker and retry config.
  Each provider (Anthropic, OpenAI, Gemini, embedding upstreams) gets
  its own breaker so a single bad upstream cannot poison the others.

## Quick start

```bash
# 1. Run the whole stack with the local embedding/LLM stubs (no keys needed).
make up

# 2. Open the web UI.
open http://localhost:8090

# 3. Or smoke test via CLI: ingest a doc and ask a question.
make smoke
```

To use real providers, create a `.env` next to `docker-compose.yml`:

```env
EMBEDDING_PROVIDER=openai
OPENAI_API_KEY=sk-...

LLM_DEFAULT_PROVIDER=anthropic
ANTHROPIC_API_KEY=sk-ant-...
ANTHROPIC_MODEL=claude-sonnet-4-6

# optional
GEMINI_API_KEY=...

API_KEYS=acme:strong-key-1,beta:strong-key-2
# Must match one of the keys above — used by the web UI proxy.
UI_API_KEY=strong-key-1
```

## API surface (via api-gateway)

All endpoints require `X-API-Key: <key>` (unless `API_KEYS` is empty in dev).

### Ingest a document

```http
POST /v1/documents
Content-Type: application/json

{
  "client_id": "acme",
  "title": "Brand voice — LinkedIn",
  "text":  "ACME uses a friendly, optimistic tone on LinkedIn ...",
  "metadata": { "source": "drive://abc123" }
}
```

Response:
```json
{ "document_id": "01HG...", "chunks": 4 }
```

### Ask a question

```http
POST /v1/answer
Content-Type: application/json

{
  "client_id": "acme",
  "question":  "What tone should I use on LinkedIn?",
  "top_k":     6,
  "provider":  "anthropic"
}
```

Response:
```json
{
  "content":   "Use a friendly, optimistic tone [#1] ...",
  "provider":  "anthropic",
  "model":     "claude-sonnet-4-6",
  "citations": [
    { "document_id": "01HG...", "chunk_id": "01HG...", "score": 0.83, "snippet": "..." }
  ],
  "input_tokens":  812,
  "output_tokens": 96
}
```

### Delete a document

```http
DELETE /v1/documents/{client_id}/{document_id}
```

### List configured providers

```http
GET /v1/providers
```

## Observability endpoints (per service, not gateway-proxied)

| Endpoint | Purpose |
|---|---|
| `GET /healthz` | Liveness — process is up |
| `GET /readyz`  | Readiness — runs registered checks, returns 503 on any failure |
| `GET /metrics` | Prometheus text format: `http_requests_total`, `http_request_duration_seconds_bucket`, etc. |

Every log line is JSON and carries `service`, `request_id`, `trace_id`,
`span_id`. Grep one request id and you have the whole pipeline.

## Configuration reference

All services read from environment. Defaults are sensible for the dev
docker-compose stack.

### Common
| Var | Default | Notes |
|---|---|---|
| `HTTP_ADDR` | per-service | listen address |
| `LOG_LEVEL` | `info` | `debug`/`info`/`warn`/`error` |

### api-gateway
| Var | Default |
|---|---|
| `API_KEYS` | (none) | `name1:key1,name2:key2`; empty = auth disabled |
| `RATE_LIMIT_CAPACITY` | `60` |
| `RATE_LIMIT_REFILL_PER_SEC` | `10` |
| `INGESTION_URL` / `RAG_URL` / `LLM_GATEWAY_URL` | internal DNS names |

### embedding
| Var | Default |
|---|---|
| `EMBEDDING_PROVIDER` | `local` (or `openai`) |
| `OPENAI_API_KEY` | — |
| `OPENAI_EMBEDDING_MODEL` | `text-embedding-3-small` |

### llm-gateway
| Var | Default |
|---|---|
| `LLM_DEFAULT_PROVIDER` | `local` |
| `ANTHROPIC_API_KEY` / `ANTHROPIC_MODEL` | — / `claude-sonnet-4-6` |
| `OPENAI_API_KEY` / `OPENAI_CHAT_MODEL` | — / `gpt-4o-mini` |
| `GEMINI_API_KEY` / `GEMINI_MODEL` | — / `gemini-1.5-flash` |

### ingestion
| Var | Default |
|---|---|
| `EMBEDDING_URL` | `http://embedding:8082` |
| `VECTORSTORE_URL` | `http://vectorstore:8083` |
| `CHUNK_SIZE` | `800` (runes) |
| `CHUNK_OVERLAP` | `120` (runes) |

### vectorstore
| Var | Default |
|---|---|
| `VECTORSTORE_DATA` | `/var/lib/strategizer/vectors.json` |

### ui
| Var | Default | Notes |
|---|---|---|
| `UI_API_KEY` | `dev-secret-change-me` | Must match one of the keys in `API_KEYS` |
| `API_GATEWAY_URL` | `http://api-gateway:8080` | |

## Testing

```bash
make test       # unit tests (race detector on)
make vet        # go vet
```

Coverage focuses on the logic-heavy bits: cosine similarity, the chunker
(unicode + edge cases), and the circuit breaker state machine. The HTTP
adapters are intentionally thin shells, so they are exercised via the
`make smoke` end-to-end check.

## Deployment

* **docker-compose** — `make up` for local. One Dockerfile (multi-stage,
  distroless `nonroot` runtime) builds every service via
  `--build-arg SERVICE=<name>`.
* **Kubernetes** — manifests in `deployments/k8s/`: namespace, configmap,
  example secret, deployment + service per microservice, HPAs on the
  scalable ones, PVC for the vectorstore. Front the api-gateway service
  with your cluster's Ingress / cloud LB.

## What's intentionally not in Phase 1

Things that will be added when there is a real workload to justify them:

* **OTLP exporter** — trace context already propagates; the exporter is
  a one-package addition once we have a collector to ship to.
* **pgvector / Qdrant** — the in-memory store is fine into the tens of
  thousands of chunks; swap the `vectorstore` adapter when needed.
* **Document extractors** — PDF/Office/HTML parsing should be a separate
  service (probably Python — `unstructured`/`pypdf`) feeding the
  ingestion endpoint with plain text.
* **Per-tenant quotas in tokens** — the rate limiter is request-count
  based today; token-aware quotas plug in at the api-gateway.
* **Streaming responses** — `text/event-stream` from the RAG service
  through the api-gateway to the web UI; trivial Go change, the UI
  already has the chat panel to consume a streaming response.
* **Authn beyond API keys** — SSO (Google Workspace) is the obvious next
  step; the UI service is the natural place for a session/cookie layer.

## Repository layout

```
.
├── cmd/                     # one main.go per service
│   ├── api-gateway/
│   ├── embedding/
│   ├── ingestion/
│   ├── llm-gateway/
│   ├── rag/
│   ├── ui/                  # web UI (go:embed static HTML/JS + API proxy)
│   └── vectorstore/
├── internal/                # private application code (clean architecture)
│   ├── apigateway/
│   ├── embedding/{domain,port,app,adapter/{in,out}}
│   ├── ingestion/{domain,port,app,chunker,adapter/{in,out}}
│   ├── llmgateway/{domain,port,app,adapter/{in,out}}
│   ├── rag/{domain,port,app,adapter/{in,out}}
│   └── vectorstore/{domain,port,app,adapter/{in,out}}
├── pkg/                     # reusable, dependency-free building blocks
│   ├── config/ idgen/ health/
│   ├── httpx/   resilience/  observability/
├── deployments/
│   ├── docker/Dockerfile
│   └── k8s/*.yaml
├── docker-compose.yml
├── Makefile
├── go.mod
└── README.md
```

## License

Internal — Moon Light.