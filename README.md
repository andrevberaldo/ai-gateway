# AI Gateway

Gateway de serviços de IA. Agentes **A2A**, servidores **MCP** e **APIs REST** se registram com um tipo e um alias, e toda chamada entre eles passa pelo gateway. O gateway só deixa passar o que uma conexão criada no painel autoriza.

- Backend em Go: proxy, registro, API de gestão.
- Painel em React com React Flow, incluindo a visão por agente.
- Postgres e docker-compose.

A proposta de arquitetura e as decisões do MVP estão no documento [Gateway de serviços de IA: proposta de arquitetura e MVP](https://claude.ai/artifact/Lr7C2pBFtmZare2A5kcean).

## Como funciona

```
 agente A ──API key──▶ ┌──────────── gateway (Go) ────────────┐ ──▶ agente B (A2A)
 cliente externo ────▶ │ autenticação → conexão A→B ativa? → │ ──▶ servidor MCP
                       │ proxy por tipo (A2A, MCP, REST)      │ ──▶ API REST
 painel React ───────▶ │ API de gestão · registro · log       │
                       └──────────────── Postgres ────────────┘
```

- **Serviço:** é tudo o que pode ser chamado. Tem tipo (`a2a`, `mcp` ou `rest`) e alias, e fica em `/s/{namespace}/{alias}/...`. O namespace é o handle do dono, por exemplo `/s/andre/faturamento/a2a`.
- **Consumidor:** é quem chama. Pode ser um agente A2A registrado ou um cliente externo (app ou usuário), e cada um tem uma API key própria.
- **Conexão:** é a permissão direcional "consumidor → serviço". Sem conexão ativa, o gateway responde 404, para não revelar que o serviço existe.
- **Descoberta:** `GET /api/v1/discovery` devolve só os serviços com conexão ativa, com o resumo do descritor de cada um (skills do Agent Card, tools do MCP ou operações do OpenAPI).
- **Identidade:** todo destino recebe `X-Gateway-Caller: namespace/alias` de quem chamou. Se o consumidor mandar esse header, o gateway descarta e reescreve.

### Protocolos

| Tipo | Descritor validado no registro | Endereço no gateway |
| --- | --- | --- |
| `a2a` | Agent Card em `/.well-known/agent-card.json`, com interface JSONRPC v1.0 | `POST /s/{ns}/{alias}/a2a` e card virtual em `/s/{ns}/{alias}/.well-known/agent-card.json` |
| `mcp` | `server/discover` ou `initialize`, mais `tools/list` (go-sdk oficial) | `/s/{ns}/{alias}/mcp` (Streamable HTTP, revisões 2026-07-28 e 2025-11-25) |
| `rest` | OpenAPI 3.x obrigatório, em JSON ou YAML (`descriptor_url`) | `/s/{ns}/{alias}/rest/{path}` |

O proxy é transparente: ele não desserializa o tráfego, só lê o método JSON-RPC (ou os headers `Mcp-Method`/`Mcp-Name` do MCP 2026-07-28) para gravar no log. Por isso o streaming SSE e as sessões MCP (`Mcp-Session-Id`) passam intactos. O a2a-go v2 é usado para validar e reescrever os Agent Cards; o go-sdk MCP, para ler as tools no registro.

## Subir tudo com Docker

```bash
docker compose up --build
```

| O quê | Endereço |
| --- | --- |
| Painel | http://localhost:3000 (login `admin@example.com` / `admin12345`, namespace `andre`) |
| Gateway | http://localhost:8080 |
| Exemplos (rede interna) | `echo-agent:9001` (A2A), `calc-mcp:9002/mcp` (MCP), `crm-api:9003` (REST) |

Para registrar os exemplos, criar conexões e chamar tudo pelo gateway, rode o teste de fumaça (precisa de `curl`, `jq` e Go):

```bash
GATEWAY_URL=http://localhost:3000 ./scripts/smoke.sh
```

Depois abra o painel em **Serviços → andre/echo** para ver a visão por agente.

## Desenvolvimento local

```bash
# Postgres
docker compose up -d postgres   # ou um Postgres local com usuário/banco "gateway"

# Gateway (as migrações rodam sozinhas na subida)
cd backend
GATEWAY_SECRET_KEY=dev-secret-key-123456 ALLOW_PRIVATE_NETWORKS=true \
BOOTSTRAP_ADMIN_EMAIL=admin@example.com BOOTSTRAP_ADMIN_PASSWORD=admin12345 BOOTSTRAP_ADMIN_HANDLE=andre \
go run ./cmd/gateway

# Painel (proxy de /api e /s para localhost:8080)
cd frontend && npm install && npm run dev     # http://localhost:5173

# Exemplos
cd examples
go run ./echo-agent   # :9001
go run ./calc-mcp     # :9002/mcp
CRM_KEY=segredo-crm go run ./crm-api   # :9003
```

Testes: `go test ./...` em `backend/`, e `npm test` e `npm run build` em `frontend/`.

### Configuração do gateway

| Variável | Padrão | Para quê |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://gateway:gateway@localhost:5432/gateway?sslmode=disable` | Postgres |
| `GATEWAY_ADDR` | `:$PORT`, ou `:8080` | Endereço de escuta |
| `GATEWAY_PUBLIC_URL` | `http://localhost:8080` | Base dos endereços `/s/...` e dos cards virtuais |
| `GATEWAY_SECRET_KEY` | obrigatória (16+ caracteres) | Criptografa (AES-GCM) as credenciais que o gateway usa para chamar os serviços |
| `ALLOW_PRIVATE_NETWORKS` | `false` | Libera destinos em rede privada ou loopback. Desligado, bloqueia SSRF. Ligue só em desenvolvimento |
| `REFRESH_INTERVAL` | `5m` | Releitura dos descritores e health check |
| `SESSION_TTL` | `12h` | Duração da sessão do painel |
| `COOKIE_SECURE` | `false` | Use `true` atrás de HTTPS |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | vazio, vazio, `admin` | Admin criado na primeira subida, quando ainda não há usuários |

## Deploy no Railway

São três serviços num projeto do Railway: **Postgres**, **gateway** e **panel**. Só o painel
fica público. O nginx dele repassa `/api` e `/s` para o gateway pela rede privada, então o
painel, a API e o proxy dos serviços ficam no mesmo domínio.

| Serviço | Root Directory | Config file | Domínio público |
|---|---|---|---|
| gateway | `/backend` | `/backend/railway.json` | não |
| panel | `/frontend` | `/frontend/railway.json` | sim |

Variáveis do **gateway**:

| Variável | Valor |
|---|---|
| `DATABASE_URL` | `${{Postgres.DATABASE_URL}}` |
| `PORT` | `8080` |
| `GATEWAY_SECRET_KEY` | `${{secret(48)}}` (não troque depois: ela decifra as credenciais salvas) |
| `GATEWAY_PUBLIC_URL` | `https://${{panel.RAILWAY_PUBLIC_DOMAIN}}` |
| `COOKIE_SECURE` | `true` |
| `BOOTSTRAP_ADMIN_EMAIL`, `BOOTSTRAP_ADMIN_PASSWORD`, `BOOTSTRAP_ADMIN_HANDLE` | admin da primeira subida |

Variáveis do **panel**:

| Variável | Valor |
|---|---|
| `GATEWAY_UPSTREAM` | `http://${{gateway.RAILWAY_PRIVATE_DOMAIN}}:8080` |

`ALLOW_PRIVATE_NETWORKS` fica desligado: os serviços registrados precisam ter URL pública.

## Registrar um serviço

1. Um admin gera um token de registro no painel (**Tokens**) ou por `POST /api/v1/registration-tokens`.
2. O serviço chama a rota de registro:

```bash
curl -X POST http://localhost:8080/api/v1/services/register -H 'Content-Type: application/json' -d '{
  "type": "a2a",
  "alias": "faturamento",
  "url": "https://faturamento.interno",
  "registration_token": "<token>"
}'
```

- **REST:** mande também `"descriptor_url": "https://.../openapi.yaml"`.
- **Credencial de saída:** se o serviço exige uma credencial do gateway, mande `"outbound_auth": {"kind": "bearer" | "header", "header_name": "X-Key", "value": "..."}`. Ela é guardada criptografada.
- **API key:** um agente A2A recebe na resposta a `api_key` para consumir outros serviços. Ela aparece uma vez só, e no painel dá para gerar outra.
- **Status:** o serviço fica `pending` até um admin aprovar, a menos que o token seja de aprovação automática. Registrar de novo a mesma URL atualiza o serviço.

MCPs e APIs de terceiros, que não sabem se registrar, são cadastrados em **Serviços → Cadastrar serviço** no painel.

## Consumir pelo gateway

```bash
# o que este agente pode chamar
curl -H "X-API-Key: $KEY" http://localhost:8080/api/v1/discovery

# A2A (JSON-RPC v1.0)
curl -H "X-API-Key: $KEY" -H 'A2A-Version: 1.0' -X POST http://localhost:8080/s/andre/echo/a2a -d '{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{...}}'

# REST
curl -H "X-API-Key: $KEY" http://localhost:8080/s/andre/crm/rest/clientes
```

O `examples/gateway-client` mostra o mesmo fluxo com os SDKs oficiais: a2a-go lendo o card virtual e go-sdk MCP com Streamable HTTP. A key também é aceita como `Authorization: Bearer agw_...`.

## API de gestão (painel)

| Rota | Quem | O que faz |
| --- | --- | --- |
| `POST /api/v1/auth/login`, `POST /api/v1/auth/logout`, `GET /api/v1/auth/me` | todos | Sessão (cookie HttpOnly) |
| `GET/POST /api/v1/services`, `GET/PATCH/DELETE /api/v1/services/{id}` | dono ou admin | Serviços; só admin aprova |
| `POST /api/v1/services/{id}/refresh` | dono ou admin | Relê o descritor |
| `POST /api/v1/services/{id}/credentials` | dono ou admin | Nova API key (`inbound_api_key`) ou credencial de saída |
| `GET /api/v1/services/{id}/graph` | todos | Visão por agente: nós `center`, `outbound`, `available` e `inbound` |
| `GET /api/v1/graph` | todos | Grafo geral |
| `GET/POST /api/v1/clients`, `PATCH/DELETE /api/v1/clients/{id}`, `POST /api/v1/clients/{id}/credentials` | dono ou admin | Clientes externos |
| `GET/POST /api/v1/connections`, `PATCH/DELETE /api/v1/connections/{id}` | dono do consumidor ou admin | Conexões |
| `GET /api/v1/calls` | todos | Log de chamadas (`service_id`, `connection_id`, `protocol`, `limit`) |
| `GET/POST /api/v1/registration-tokens`, `DELETE /api/v1/registration-tokens/{id}` | admin | Tokens de registro |
| `GET/POST /api/v1/users` | admin | Usuários; o `handle` é o namespace |

## Estrutura

```
backend/
  cmd/gateway/          main: config, migrações, admin inicial, servidor HTTP
  internal/api/         API de gestão, registro, descoberta e grafos
  internal/proxy/       proxy A2A, MCP e REST, card virtual e log de chamadas
  internal/registry/    validação de descritores (Agent Card, MCP, OpenAPI) e refresh
  internal/store/       Postgres (pgx) e migrações (goose)
  internal/auth/        API keys, senhas, sessões e criptografia de credenciais
  internal/netguard/    cliente HTTP que bloqueia redes privadas (SSRF)
frontend/               painel React + Vite + TanStack Query + React Flow
examples/               echo-agent (A2A), calc-mcp (MCP), crm-api (REST) e gateway-client
scripts/smoke.sh        teste ponta a ponta
```

## Fora do MVP (próximas fases)

- **Fase 2:** regras por conexão (skills, tools e operações permitidas, rate limit, timeout), push notifications A2A via gateway, binding HTTP+JSON do A2A, gateway como servidor MCP de catálogo, métricas Prometheus.
- **Fase 3:** OIDC no painel, OAuth2 ou mTLS para consumidores, OAuth do MCP no lado do serviço, verificação de cards assinados, gRPC, A2A 0.3 se algum agente precisar.
- **Fase 4:** roteamento por skill, APIs REST expostas como tools MCP, times e multi-tenant.
