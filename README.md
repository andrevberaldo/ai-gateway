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
- **Visibility:** a service is **private** (the default) or **public**. Only public services take calls from the internet; private ones answer only callers on the private network. See [Public and private services](#public-and-private-services).
- **Identity:** every target receives `X-Gateway-Caller: namespace/alias` of the caller. If the consumer sends that header, the gateway drops and rewrites it.

### Protocols

| Type | Descriptor validated at registration | Address on the gateway |
| --- | --- | --- |
| `a2a` | Agent Card at `/.well-known/agent-card.json`, with a JSONRPC v1.0 interface | `POST /s/{ns}/{alias}/a2a` and a virtual card at `/s/{ns}/{alias}/.well-known/agent-card.json`; with `mcp_export`, also an MCP server at `/s/{ns}/{alias}/mcp` |
| `mcp` | `server/discover` or `initialize`, plus `tools/list` (official go-sdk) | `/s/{ns}/{alias}/mcp` (Streamable HTTP, revisions 2026-07-28 and 2025-11-25) |
| `rest` | OpenAPI 3.x required, in JSON or YAML (`descriptor_url`) | `/s/{ns}/{alias}/rest/{path}` |

The proxy is transparent: it does not deserialize traffic, it only reads the JSON-RPC method (or the `Mcp-Method`/`Mcp-Name` headers of MCP 2026-07-28) to write the call log. That is why SSE streaming and MCP sessions (`Mcp-Session-Id`) pass through intact. a2a-go v2 is used to validate and rewrite Agent Cards; the MCP go-sdk, to read tools at registration.

### A2A agents as MCP servers

Any A2A agent can also be published as an MCP server, for clients that only speak MCP, such as Claude. Turn on
`mcp_export` when registering (`"mcp_export": true` in `POST /api/v1/services/register` or `POST /api/v1/services`), in
the panel (**Services → agent → Export as MCP**) or with `PATCH /api/v1/services/{id}`. Registering again without the
field keeps the current value.

The gateway then serves, at `/s/{ns}/{alias}/mcp`, an MCP server (Streamable HTTP, stateless) generated from the
stored Agent Card. It is one more route: `/a2a` and the virtual card keep working the same for the other agents.

| Tool | What it does |
| --- | --- |
| `send_message` | Sends a text message (A2A `SendMessage`) and returns the reply. Its description lists the card's skills and examples. `context_id` continues a conversation and `task_id` answers a task waiting for input |
| `get_task` | Reads a task (A2A `GetTask`), for agents that answer with a task that is still running |

The facade follows the same rules as the other routes: the consumer's API key, an active connection to the agent and
the health check. The agent is called with its outbound credential, `X-Gateway-Caller` and the trace context, and each
MCP request goes to the call log as protocol `mcp` (method `tools/call send_message`, with the task id). Discovery
returns the facade's address in `mcp_url`.

#### Use an agent from Claude

1. Register the agent with `mcp_export` on, `public` on and a health route, at a public HTTPS address.
2. In **Clients**, create a client (for example `claude`) and copy its API key.
3. In **Connections**, connect `claude → {ns}/{alias}`.
4. In Claude, add a custom connector with the URL `https://<gateway>/s/{ns}/{alias}/mcp` and the request header
   `Authorization: Bearer agw_...`.
   The gateway does not offer OAuth, so the connector needs the **Request headers** section of the custom connector
   dialog (static headers, in beta for some organizations and set by an organization Owner). Without the header the
   gateway answers `401`, Claude looks for OAuth metadata, finds none (`404` on `/.well-known/`) and the connection fails.
   A `404` on the MCP URL with a valid key means the client has no active connection to the agent, or the agent is
   private or does not export MCP.

### Public and private services

Every service starts **private**. A private service only answers callers on the private network, such as other
services in the same Railway project or docker compose network. Calls to it that come from the internet get the
same `404` as a service that does not exist, so its existence is not revealed, and discovery from the internet
leaves it out. The owner still sees each refused call in the call log, with the error
`blocked: private service called from the internet`, and `gateway_proxy_denied_total{reason="service_private"}`
counts them.

Mark a service as public when registering (`"public": true` in `POST /api/v1/services/register` or
`POST /api/v1/services`), in the panel (**Register service → Public**, or **Services → service → Exposed to the
internet**) or with `PATCH /api/v1/services/{id}` and `{"public": true}`. Registering again without the field
keeps the current value. Public or private, every call still needs an API key and an active connection.

How the gateway tells the internet from the private network: the gateway itself has no public domain; the panel's
nginx is its only entry from the internet, and it stamps every request it forwards with `X-Gateway-Edge: public`.
A request counts as internal only when it has no `X-Gateway-Edge`, no `X-Forwarded-For`, `Forwarded` or
`X-Real-IP`, and comes from a private or loopback address. Anything else is treated as the internet.

So an agent that must call a private service talks to the gateway over the private network
(on Railway, `http://<gateway service>.railway.internal:<port>`) instead of the public URL. Do not give the gateway
service a public domain of its own: requests through it would carry `X-Forwarded-For` and count as internet traffic
anyway, but the panel is meant to stay the only entry.

Services that existed before this option became private when the migration ran. Mark the ones that must stay on
the internet as public.

## Run everything with Docker

```bash
docker compose up --build
```

| What | Address |
| --- | --- |
| Panel | http://localhost:3000 (login `admin@example.com` / `admin12345`, namespace `andre`) |
| Gateway | http://localhost:8080 |
| Examples (internal network) | `echo-agent:9001` (A2A), `calc-mcp:9002/mcp` (MCP), `crm-api:9003` (REST), `house-tasks:9004` (A2A) |

To register the examples, create connections and call everything through the gateway, run the smoke test (needs `curl`, `jq` and Go):

```bash
GATEWAY_URL=http://localhost:3000 ./scripts/smoke.sh
```

Then open the panel at **Services → andre/echo** to see the per-agent view.

### House-tasks mock agent

`examples/house-tasks` is an A2A agent without an LLM that answers questions about 21 mock household chores (room, assignee, due date, recurrence and status, in `tasks.json`). It reads keywords in Portuguese or English, such as "atrasadas", "hoje", "amanhã", "semana", "urgente", a room ("cozinha", "banheiro") or a person ("Bia"), and combines them: "tarefas atrasadas da Bia na cozinha". It replies with a text summary and a data part with the matching tasks as JSON; "ajuda" lists what it understands. Due dates are stored as days from today, so there is always something overdue and something due today; `TODAY=YYYY-MM-DD` pins the date and `TZ` (default `America/Sao_Paulo`) sets the time zone.

Registered with `mcp_export` on, it is also an MCP server at `/s/<namespace>/<alias>/mcp`, which Claude can use as a custom connector. To ask it one question through the gateway:

```bash
GATEWAY_URL=http://localhost:3000 GATEWAY_API_KEY=agw_... GATEWAY_ASK_ALIAS=tarefas \
GATEWAY_ASK="o que é para hoje?" go run ./examples/gateway-client
```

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
go run ./house-tasks  # :9004
```

Tests: `go test ./...` in `backend/` and `examples/`, and `npm test` and `npm run build` in `frontend/`.

### Gateway configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://gateway:gateway@localhost:5432/gateway?sslmode=disable` | Postgres |
| `DATABASE_SCHEMA` | empty (the user's default, usually `public`) | Schema for the gateway's tables, goose's version table included. Created on start if missing. Lets several apps share one database, each with its own schema and user |
| `GATEWAY_ADDR` | `:$PORT`, or `:8080` | Listen address |
| `GATEWAY_PUBLIC_URL` | `http://localhost:8080` | Base for `/s/...` addresses and virtual cards |
| `GATEWAY_SECRET_KEY` | required (16+ characters) | Encrypts (AES-GCM) the credentials the gateway uses to call services |
| `ALLOW_PRIVATE_NETWORKS` | `false` | Allows private network or loopback targets. When off, it blocks SSRF. Turn it on only in development |
| `REFRESH_INTERVAL` | `5m` | Descriptor re-read and health check |
| `SESSION_TTL` | `12h` | Panel session lifetime |
| `COOKIE_SECURE` | `false` | Use `true` behind HTTPS |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | empty, empty, `admin` | Admin created on first start, when there are no users yet |
| `CALL_LOG_RETENTION` | `720h` | How long call log rows and health checks are kept; pruned hourly. `0` keeps everything |
| `HEALTH_CHECK_INTERVAL` | `30s` | How often each service's health route is called |
| `HEALTH_CHECK_TIMEOUT` | `5s` | Health check timeout |
| `HEALTH_FAILURE_THRESHOLD` | `2` | Failed checks in a row before an available service becomes unavailable |
| `METRICS_TOKEN` | empty | When set, `GET /metrics` requires `Authorization: Bearer <token>` |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## Service health

Every service has a **health route** (`health_url`): a path on the service's host such as `/healthz`, or a
full URL. The gateway calls it every `HEALTH_CHECK_INTERVAL` with the service's outbound credential, and a
2xx answer within `HEALTH_CHECK_TIMEOUT` passes.

- **available:** the last check passed. Only available services receive calls.
- **unavailable:** no health route was given, or `HEALTH_FAILURE_THRESHOLD` checks in a row failed. The proxy
  answers `503` with code `service_unavailable_health` and `Retry-After`, without calling the service, and
  the refused call shows up in the call log and in `gateway_proxy_denied_total`.

One passing check makes a service available again. Set the route at registration (`"health_url": "/healthz"`),
in the panel (**Services → service → Health**) or with `PATCH /api/v1/services/{id}`. Every check is kept, so
the panel shows uptime, check latency and the latest results; `GET /api/v1/services/{id}/health?range=24h`
returns the same, and `POST /api/v1/services/{id}/health/check` runs a check right away. The
`gateway_service_available` gauge and `gateway_health_checks_total` expose it to Prometheus.

## Observability

**Request and trace ids.** Every request gets an `X-Request-Id` (the client's, when it sends a valid one) and a
W3C trace context. If the client sends `traceparent`, the gateway joins that trace; otherwise it starts one.
Both are forwarded to the service (the gateway is the parent span) and returned to the client, the trace id
in `X-Trace-Id`. A chain such as agent A → gateway → agent B → gateway → C shares one trace id when B
forwards `traceparent`, and `GET /api/v1/calls?trace_id=...` lists every hop.

**Structured logs.** One JSON line per request (`msg: "http"`) with request id, trace id, route pattern,
status, bytes and duration, plus one line per proxied call (`msg: "call"`) with service, consumer, protocol,
method, latency, time to first byte and payload sizes.

**Call log.** Each call stores status, latency, time to first byte, bytes in and out, request id and trace id.

**Statistics API** (panel session):

| Route | What it returns |
| --- | --- |
| `GET /api/v1/stats?range=15m\|1h\|6h\|24h\|7d\|30d` | Totals (calls, errors, error rate, average and peak calls per second, p50/p95/p99/avg/max latency, p95 time to first byte, bytes), the previous window for trends, a time series and breakdowns by service, connection, method and status code. Filters: `service_id` (target), `consumer_id`, `connection_id` |
| `GET /api/v1/stats/live` | The last 60 seconds from memory: calls per second (10 s and 60 s), peak second, errors and in-flight calls, overall (with a per-second series) and per service and connection |

**Panel.** **Observability** shows, for the whole gateway or one service: live calls per second, in-flight
calls and failures of the last minute; totals with trends against the previous period (calls, average and
peak calls per second, error rate, p50/p95/p99, time to first byte, traffic); throughput and latency over
time; status codes; and breakdowns by method, service and connection. It refreshes itself (every 10 s, live
data every 2 s). Each service has a **Metrics** tab with the same view, the graphs animate connections with
traffic (thicker with more calls per second, red with failures), and **Calls** has a live mode.

**Prometheus.** `GET /metrics` serves, besides the Go runtime and process metrics:

| Metric | Labels |
| --- | --- |
| `gateway_proxy_calls_total` | `service`, `protocol`, `consumer`, `status` (2xx, 3xx, 4xx, 5xx, error) |
| `gateway_proxy_call_duration_seconds`, `gateway_proxy_time_to_first_byte_seconds` | `service`, `protocol`, `consumer` |
| `gateway_proxy_inflight_calls` | `service`, `protocol` |
| `gateway_proxy_bytes_total` | `service`, `direction` |
| `gateway_proxy_denied_total` | `reason` (unauthorized, not_found, consumer_inactive, ...) |
| `gateway_upstream_errors_total` | `service` |
| `gateway_http_requests_total`, `gateway_http_request_duration_seconds` | `route` (mux pattern), `method`, `code` |
| `gateway_http_inflight_requests`, `gateway_call_log_write_errors_total` | |
| `gateway_service_available`, `gateway_health_checks_total`, `gateway_health_check_duration_seconds` | `service` (and `type`, `result`) |
| `gateway_db_pool_*` | Postgres pool connections and wait time |

On Railway the panel's nginx forwards only `/api` and `/s`, so `/metrics` is reachable only over the
private network (`http://${{gateway.RAILWAY_PRIVATE_DOMAIN}}:8080/metrics`).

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
| `DATABASE_URL` | `postgresql://ai_gateway:${{db-admin.AI_GATEWAY_DB_PASSWORD}}@${{Postgres.RAILWAY_PRIVATE_DOMAIN}}:5432/${{Postgres.PGDATABASE}}`: the app's own user, over the private network |
| `DATABASE_SCHEMA` | `ai_gateway` |
| `PORT` | `8080` |
| `GATEWAY_SECRET_KEY` | `${{secret(48)}}` (do not change it later: it decrypts the stored credentials) |
| `GATEWAY_PUBLIC_URL` | `https://${{panel.RAILWAY_PUBLIC_DOMAIN}}` |
| `COOKIE_SECURE` | `true` |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | first-start admin |

The Postgres is shared with other apps in the same Railway project. Each app gets its own login
role and its own schema, owned by that role, so apps cannot read or change each other's tables.
The role and schema are created by a one-off `db-admin` service (image `postgres:18`) that runs
`scripts/db-new-app.sql` with the admin URL and keeps each app's password in a variable. The
Postgres service's own variables are left untouched, so the database stays Railway-supported.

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
  "health_url": "/healthz",
  "registration_token": "<token>"
}'
```

- **REST:** also send `"descriptor_url": "https://.../openapi.yaml"`.
- **Outbound credential:** if the service requires a credential from the gateway, send `"outbound_auth": {"kind": "bearer" | "header", "header_name": "X-Key", "value": "..."}`. It is stored encrypted.
- **API key:** an A2A agent receives an `api_key` in the response to consume other services. It is shown only once, and a new one can be issued from the panel.
- **Status:** the service stays `pending` until an admin approves it, unless the token auto-approves. Registering the same URL again updates the service.
- **Health:** without `health_url` the service stays unavailable and receives no calls (see Service health).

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
| `GET /api/v1/services/{id}/health`, `POST /api/v1/services/{id}/health/check` | everyone, owner or admin | Health and availability; check now |
| `POST /api/v1/services/{id}/credentials` | owner or admin | New API key (`inbound_api_key`) or outbound credential |
| `GET /api/v1/services/{id}/graph` | everyone | Per-agent view: `center`, `outbound`, `available` and `inbound` nodes |
| `GET /api/v1/graph` | everyone | Global graph |
| `GET/POST /api/v1/clients`, `PATCH/DELETE /api/v1/clients/{id}`, `POST /api/v1/clients/{id}/credentials` | owner or admin | External clients |
| `GET/POST /api/v1/connections`, `PATCH/DELETE /api/v1/connections/{id}` | consumer owner or admin | Connections |
| `GET /api/v1/calls` | everyone | Call log (`service_id`, `connection_id`, `protocol`, `trace_id`, `failed=true`, `limit`) |
| `GET /api/v1/stats`, `GET /api/v1/stats/live` | everyone | Aggregated statistics and live rates (see Observability) |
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
  internal/obs/         request and trace ids, request logs, Prometheus metrics, live rates
frontend/               React panel + Vite + TanStack Query + React Flow
examples/               echo-agent (A2A), calc-mcp (MCP), crm-api (REST), house-tasks (A2A) and gateway-client
scripts/smoke.sh        end-to-end test
```

## Beyond the MVP (next phases)

- **Phase 2:** per-connection rules (allowed skills, tools and operations, rate limit, timeout), A2A push notifications through the gateway, the A2A HTTP+JSON binding, the gateway as a catalog MCP server.
- **Phase 3:** OIDC for the panel, OAuth2 or mTLS for consumers, MCP OAuth on the service side, signed card verification, gRPC, A2A 0.3 if an agent needs it.
- **Phase 4:** skill-based routing, REST APIs exposed as MCP tools, teams and multi-tenancy.
