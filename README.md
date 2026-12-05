# AI Gateway

A gateway for AI services. **A2A** agents, **MCP** servers and **REST APIs** register with a type and an alias, and every call between them goes through the gateway. The gateway only lets through what a connection created in the panel authorizes.

- Go backend: proxy, registry, management API.
- React panel with React Flow, including the per-agent view.
- Postgres and docker compose.

The architecture proposal and the MVP decisions are in the document [AI services gateway: architecture proposal and MVP](https://claude.ai/artifact/Lr7C2pBFtmZare2A5kcean) (in Portuguese).

## How it works

```
 agent A ───API key──▶ ┌──────────── gateway (Go) ─────────────┐ ──▶ agent B (A2A)
 external client ────▶ │ auth → is connection A→B active? →    │ ──▶ MCP server
                       │ proxy by type (A2A, MCP, REST)        │ ──▶ REST API
 React panel ────────▶ │ management API · registry · call log   │
                       └──────────────── Postgres ─────────────┘
```

- **Service:** anything that can be called. It has a type (`a2a`, `mcp` or `rest`) and an alias, and lives at `/s/{namespace}/{alias}/...`. The namespace is the owner's handle, for example `/s/andre/billing/a2a`.
- **Consumer:** whoever calls. It can be a registered A2A agent or an external client (app or user), and each one has its own API key.
- **Connection:** the directional permission "consumer → service". Without an active connection the gateway returns 404, so it does not reveal that the service exists.
- **Discovery:** `GET /api/v1/discovery` returns only the services with an active connection, with each one's descriptor summary (Agent Card skills, MCP tools or OpenAPI operations).
- **Identity:** every target receives `X-Gateway-Caller: namespace/alias` of the caller. If the consumer sends that header, the gateway drops and rewrites it.

### Protocols

| Type | Descriptor validated at registration | Address on the gateway |
| --- | --- | --- |
| `a2a` | Agent Card at `/.well-known/agent-card.json`, with a JSONRPC v1.0 interface | `POST /s/{ns}/{alias}/a2a` and a virtual card at `/s/{ns}/{alias}/.well-known/agent-card.json` |
| `mcp` | `server/discover` or `initialize`, plus `tools/list` (official go-sdk) | `/s/{ns}/{alias}/mcp` (Streamable HTTP, revisions 2026-07-28 and 2025-11-25) |
| `rest` | OpenAPI 3.x required, in JSON or YAML (`descriptor_url`) | `/s/{ns}/{alias}/rest/{path}` |

The proxy is transparent: it does not deserialize traffic, it only reads the JSON-RPC method (or the `Mcp-Method`/`Mcp-Name` headers of MCP 2026-07-28) to write the call log. That is why SSE streaming and MCP sessions (`Mcp-Session-Id`) pass through intact. a2a-go v2 is used to validate and rewrite Agent Cards; the MCP go-sdk, to read tools at registration.

## Run everything with Docker

```bash
docker compose up --build
```

| What | Address |
| --- | --- |
| Panel | http://localhost:3000 (login `admin@example.com` / `admin12345`, namespace `andre`) |
| Gateway | http://localhost:8080 |
| Examples (internal network) | `echo-agent:9001` (A2A), `calc-mcp:9002/mcp` (MCP), `crm-api:9003` (REST) |

To register the examples, create connections and call everything through the gateway, run the smoke test (needs `curl`, `jq` and Go):

```bash
GATEWAY_URL=http://localhost:3000 ./scripts/smoke.sh
```

Then open the panel at **Services → andre/echo** to see the per-agent view.

## Local development

```bash
# Postgres
docker compose up -d postgres   # or a local Postgres with a "gateway" user/database

# Gateway (migrations run on startup)
cd backend
GATEWAY_SECRET_KEY=dev-secret-key-123456 ALLOW_PRIVATE_NETWORKS=true \
BOOTSTRAP_ADMIN_EMAIL=admin@example.com BOOTSTRAP_ADMIN_PASSWORD=admin12345 BOOTSTRAP_ADMIN_HANDLE=andre \
go run ./cmd/gateway

# Panel (proxies /api and /s to localhost:8080)
cd frontend && npm install && npm run dev     # http://localhost:5173

# Examples
cd examples
go run ./echo-agent   # :9001
go run ./calc-mcp     # :9002/mcp
CRM_KEY=crm-secret go run ./crm-api   # :9003
```

Tests: `go test ./...` in `backend/`, and `npm test` and `npm run build` in `frontend/`.

### Gateway configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://gateway:gateway@localhost:5432/gateway?sslmode=disable` | Postgres |
| `GATEWAY_ADDR` | `:$PORT`, or `:8080` | Listen address |
| `GATEWAY_PUBLIC_URL` | `http://localhost:8080` | Base for `/s/...` addresses and virtual cards |
| `GATEWAY_SECRET_KEY` | required (16+ characters) | Encrypts (AES-GCM) the credentials the gateway uses to call services |
| `ALLOW_PRIVATE_NETWORKS` | `false` | Allows private network or loopback targets. When off, it blocks SSRF. Turn it on only in development |
| `REFRESH_INTERVAL` | `5m` | Descriptor re-read and health check |
| `SESSION_TTL` | `12h` | Panel session lifetime |
| `COOKIE_SECURE` | `false` | Use `true` behind HTTPS |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | empty, empty, `admin` | Admin created on first start, when there are no users yet |

## Deploying on Railway

There are three services in one Railway project: **Postgres**, **gateway** and **panel**. Only the panel
is public. Its nginx forwards `/api` and `/s` to the gateway over the private network, so the
panel, the API and the service proxy share one domain.

| Service | Root Directory | Config file | Public domain |
|---|---|---|---|
| gateway | `/backend` | `/backend/railway.json` | no |
| panel | `/frontend` | `/frontend/railway.json` | yes |

**gateway** variables:

| Variable | Value |
|---|---|
| `DATABASE_URL` | `${{Postgres.DATABASE_URL}}` |
| `PORT` | `8080` |
| `GATEWAY_SECRET_KEY` | `${{secret(48)}}` (do not change it later: it decrypts the stored credentials) |
| `GATEWAY_PUBLIC_URL` | `https://${{panel.RAILWAY_PUBLIC_DOMAIN}}` |
| `COOKIE_SECURE` | `true` |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | first-start admin |

**panel** variables:

| Variable | Value |
|---|---|
| `GATEWAY_UPSTREAM` | `http://${{gateway.RAILWAY_PRIVATE_DOMAIN}}:8080` |

`ALLOW_PRIVATE_NETWORKS` stays off: registered services need a public URL.

## Registering a service

1. An admin creates a registration token in the panel (**Tokens**) or with `POST /api/v1/registration-tokens`.
2. The service calls the registration route:

```bash
curl -X POST http://localhost:8080/api/v1/services/register -H 'Content-Type: application/json' -d '{
  "type": "a2a",
  "alias": "billing",
  "url": "https://billing.internal",
  "registration_token": "<token>"
}'
```

- **REST:** also send `"descriptor_url": "https://.../openapi.yaml"`.
- **Outbound credential:** if the service requires a credential from the gateway, send `"outbound_auth": {"kind": "bearer" | "header", "header_name": "X-Key", "value": "..."}`. It is stored encrypted.
- **API key:** an A2A agent receives an `api_key` in the response to consume other services. It is shown only once, and a new one can be issued from the panel.
- **Status:** the service stays `pending` until an admin approves it, unless the token auto-approves. Registering the same URL again updates the service.

Third-party MCP servers and APIs, which cannot register themselves, are added under **Services → Register service** in the panel.

## Consuming through the gateway

```bash
# what this agent can call
curl -H "X-API-Key: $KEY" http://localhost:8080/api/v1/discovery

# A2A (JSON-RPC v1.0)
curl -H "X-API-Key: $KEY" -H 'A2A-Version: 1.0' -X POST http://localhost:8080/s/andre/echo/a2a -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{...}}'

# REST
curl -H "X-API-Key: $KEY" http://localhost:8080/s/andre/crm/rest/customers
```

`examples/gateway-client` shows the same flow with the official SDKs: a2a-go reading the virtual card and the MCP go-sdk over Streamable HTTP. The key is also accepted as `Authorization: Bearer agw_...`.

## Management API (panel)

| Route | Who | What it does |
| --- | --- | --- |
| `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/me` | everyone | Session (HttpOnly cookie) |
| `GET/POST /api/v1/services`, `GET/PATCH/DELETE /api/v1/services/{id}` | owner or admin | Services; only an admin approves |
| `POST /api/v1/services/{id}/refresh` | owner or admin | Re-reads the descriptor |
| `POST /api/v1/services/{id}/credentials` | owner or admin | New API key (`inbound_api_key`) or outbound credential |
| `GET /api/v1/services/{id}/graph` | everyone | Per-agent view: `center`, `outbound`, `available` and `inbound` nodes |
| `GET /api/v1/graph` | everyone | Global graph |
| `GET/POST /api/v1/clients`, `PATCH/DELETE /api/v1/clients/{id}`, `POST /api/v1/clients/{id}/credentials` | owner or admin | External clients |
| `GET/POST /api/v1/connections`, `PATCH/DELETE /api/v1/connections/{id}` | consumer owner or admin | Connections |
| `GET /api/v1/calls` | everyone | Call log (`service_id`, `connection_id`, `protocol`, `limit`) |
| `GET/POST /api/v1/registration-tokens`, `DELETE /api/v1/registration-tokens/{id}` | admin | Registration tokens |
| `GET/POST /api/v1/users` | admin | Users; the `handle` is the namespace |

Errors are returned as `{"code": "...", "message": "..."}`. `code` is stable and the panel translates it; `message` is an English description for logs and API clients.

## Layout

```
backend/
  cmd/gateway/          main: config, migrations, initial admin, HTTP server
  internal/api/         management API, registration, discovery and graphs
  internal/proxy/       A2A, MCP and REST proxy, virtual card and call log
  internal/registry/    descriptor validation (Agent Card, MCP, OpenAPI) and refresh
  internal/store/       Postgres (pgx) and migrations (goose)
  internal/auth/        API keys, passwords, sessions and credential encryption
  internal/netguard/    HTTP client that blocks private networks (SSRF)
frontend/               React panel + Vite + TanStack Query + React Flow
examples/               echo-agent (A2A), calc-mcp (MCP), crm-api (REST) and gateway-client
scripts/smoke.sh        end-to-end test
```

## Beyond the MVP (next phases)

- **Phase 2:** per-connection rules (allowed skills, tools and operations, rate limit, timeout), A2A push notifications through the gateway, the A2A HTTP+JSON binding, the gateway as a catalog MCP server, Prometheus metrics.
- **Phase 3:** OIDC for the panel, OAuth2 or mTLS for consumers, MCP OAuth on the service side, signed card verification, gRPC, A2A 0.3 if an agent needs it.
- **Phase 4:** skill-based routing, REST APIs exposed as MCP tools, teams and multi-tenancy.
