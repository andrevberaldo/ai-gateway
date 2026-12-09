#!/usr/bin/env bash
# End-to-end smoke test: login, token, registration of the four examples,
# connections, discovery and calls through the gateway.
#
# Variables: GATEWAY_URL, ADMIN_EMAIL, ADMIN_PASSWORD and the example URLs
# as the gateway sees them (ECHO_URL, CALC_URL, CRM_URL, TASKS_URL). GATEWAY_INTERNAL_URL
# reaches the gateway without going through the panel, as a caller on the
# private network would; it is used to check private services.
set -euo pipefail

GW=${GATEWAY_URL:-http://localhost:8080}
GW_INTERNAL=${GATEWAY_INTERNAL_URL:-http://localhost:8080}
ECHO_URL=${ECHO_URL:-http://echo-agent:9001}
CALC_URL=${CALC_URL:-http://calc-mcp:9002/mcp}
CRM_URL=${CRM_URL:-http://crm-api:9003}
TASKS_URL=${TASKS_URL:-http://house-tasks:9004}
CRM_KEY=${CRM_KEY:-crm-secret}
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

api() { # method path [json]
  curl -sS -f -b "$JAR" -c "$JAR" -X "$1" "$GW$2" -H 'Content-Type: application/json' ${3:+-d "$3"}
}

echo "== waiting for the gateway at $GW"
for i in $(seq 1 60); do
  [ "$(curl -s -o /dev/null -w '%{http_code}' "$GW/api/v1/auth/me")" = 401 ] && break
  sleep 1
done

echo "== login"
api POST /api/v1/auth/login "{\"email\":\"${ADMIN_EMAIL:-admin@example.com}\",\"password\":\"${ADMIN_PASSWORD:-admin12345}\"}" >/dev/null

echo "== registration token"
TOKEN=$(api POST /api/v1/registration-tokens '{"description":"smoke","auto_approve":true,"single_use":false}' | jq -r .token)

register() { curl -sS -f -X POST "$GW/api/v1/services/register" -H 'Content-Type: application/json' -d "$1"; }

echo "== registering services"
ECHO=$(register "{\"type\":\"a2a\",\"alias\":\"echo\",\"url\":\"$ECHO_URL\",\"health_url\":\"/healthz\",\"mcp_export\":true,\"public\":true,\"registration_token\":\"$TOKEN\"}")
ECHO_ID=$(jq -r .service.id <<<"$ECHO")
ECHO_KEY=$(jq -r '.api_key // empty' <<<"$ECHO")
CALC_ID=$(register "{\"type\":\"mcp\",\"alias\":\"calc\",\"url\":\"$CALC_URL\",\"health_url\":\"/healthz\",\"public\":true,\"registration_token\":\"$TOKEN\"}" | jq -r .service.id)
CRM_ID=$(register "{\"type\":\"rest\",\"alias\":\"crm\",\"url\":\"$CRM_URL\",\"descriptor_url\":\"$CRM_URL/openapi.yaml\",\"health_url\":\"/healthz\",\"public\":true,\"registration_token\":\"$TOKEN\",\"outbound_auth\":{\"kind\":\"header\",\"header_name\":\"X-CRM-Key\",\"value\":\"$CRM_KEY\"}}" | jq -r .service.id)
TASKS_ID=$(register "{\"type\":\"a2a\",\"alias\":\"tarefas\",\"url\":\"$TASKS_URL\",\"health_url\":\"/healthz\",\"mcp_export\":true,\"public\":true,\"registration_token\":\"$TOKEN\"}" | jq -r .service.id)
if [ -z "$ECHO_KEY" ]; then # already registered: issue a new key
  ECHO_KEY=$(api POST "/api/v1/services/$ECHO_ID/credentials" '{"kind":"inbound_api_key"}' | jq -r .api_key)
fi

echo "== waiting for the health checks to pass"
for ID in "$ECHO_ID" "$CALC_ID" "$CRM_ID" "$TASKS_ID"; do
  for i in $(seq 1 30); do
    [ "$(api GET "/api/v1/services/$ID" | jq -r .service.health_status)" = available ] && break
    [ "$i" = 30 ] && { echo "service $ID did not become available"; api GET "/api/v1/services/$ID/health" | jq .; exit 1; }
    sleep 1
  done
done

echo "== external client"
CLIENT=$(api POST /api/v1/clients '{"alias":"test-app","name":"Test app","kind":"app"}' 2>/dev/null || true)
if [ -n "$CLIENT" ]; then
  CLIENT_ID=$(jq -r .client.id <<<"$CLIENT"); CLIENT_KEY=$(jq -r .api_key <<<"$CLIENT")
else
  CLIENT_ID=$(api GET /api/v1/clients | jq -r '.[] | select(.alias=="test-app") | .id')
  CLIENT_KEY=$(api POST "/api/v1/clients/$CLIENT_ID/credentials" '{}' | jq -r .api_key)
fi

echo "== without a connection, discovery is empty and the call returns 404"
# On a second run, start from scratch by deleting echo's connections.
for C in $(api GET "/api/v1/connections?consumer_id=$ECHO_ID" | jq -r '.[].id') \
         $(api GET "/api/v1/connections?target_id=$ECHO_ID" | jq -r '.[].id'); do
  api DELETE "/api/v1/connections/$C" >/dev/null
done
N=$(curl -sS -f "$GW/api/v1/discovery" -H "X-API-Key: $ECHO_KEY" | jq '.services | length')
[ "$N" = 0 ] || { echo "expected 0 services, got $N"; exit 1; }
NS=$(jq -r .service.namespace <<<"$ECHO")
CODE=$(curl -s -o /dev/null -w '%{http_code}' "$GW/s/$NS/crm/rest/customers" -H "X-API-Key: $ECHO_KEY")
[ "$CODE" = 404 ] || { echo "expected 404 without a connection, got $CODE"; exit 1; }

echo "== connections: echo -> calc, echo -> crm, test-app -> echo, test-app -> tarefas"
connect() { api POST /api/v1/connections "{\"consumer_kind\":\"$1\",\"consumer_id\":\"$2\",\"target_service_id\":\"$3\"}" >/dev/null 2>&1 || true; }
connect service "$ECHO_ID" "$CALC_ID"
connect service "$ECHO_ID" "$CRM_ID"
connect client "$CLIENT_ID" "$ECHO_ID"
connect client "$CLIENT_ID" "$TASKS_ID"

echo "== the echo agent uses the gateway"
GATEWAY_URL=$GW GATEWAY_API_KEY=$ECHO_KEY ${GATEWAY_CLIENT:-go run ./examples/gateway-client}
echo "== the external client test-app uses the gateway"
OUT=$(GATEWAY_URL=$GW GATEWAY_API_KEY=$CLIENT_KEY ${GATEWAY_CLIENT:-go run ./examples/gateway-client})
echo "$OUT"
grep -q "echo for $NS/test-app" <<<"$OUT" || { echo "the agent did not receive the expected X-Gateway-Caller"; exit 1; }
grep -q "\[a2a as mcp\] $NS/echo replied: echo for $NS/test-app: hello via MCP" <<<"$OUT" \
  || { echo "the MCP facade of the echo agent did not answer"; exit 1; }

echo "== the house-tasks agent answers over A2A and over its MCP facade"
OUT=$(GATEWAY_URL=$GW GATEWAY_API_KEY=$CLIENT_KEY GATEWAY_ASK_ALIAS=tarefas GATEWAY_ASK="O que está atrasado na cozinha?" \
  ${GATEWAY_CLIENT:-go run ./examples/gateway-client})
echo "$OUT"
[ "$(grep -c '^Encontrei 1 tarefa (cômodo: cozinha, prazo: atrasadas' <<<"$OUT")" = 2 ] \
  || { echo "the house-tasks agent did not find the overdue kitchen task over A2A and MCP"; exit 1; }
grep -q '^\[a2a data\] .*"id":"t02"' <<<"$OUT" || { echo "the house-tasks agent did not return the JSON data part"; exit 1; }

# Only when GATEWAY_URL is the panel (the internet edge) and GATEWAY_INTERNAL_URL
# reaches the gateway directly, as in docker compose.
if [ "$GW_INTERNAL" != "$GW" ]; then
  echo "== a private service is hidden from the internet but answers on the private network"
  api PATCH "/api/v1/services/$CALC_ID" '{"public":false}' >/dev/null
  CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$GW/s/$NS/calc/mcp" -H "X-API-Key: $ECHO_KEY" -d '{}')
  [ "$CODE" = 404 ] || { echo "expected 404 for a private service from the internet, got $CODE"; exit 1; }
  curl -sS -f "$GW/api/v1/discovery" -H "X-API-Key: $ECHO_KEY" | jq -e '[.services[].alias] | index("calc") == null' >/dev/null \
    || { echo "discovery from the internet listed the private service"; exit 1; }
  curl -sS -f "$GW_INTERNAL/api/v1/discovery" -H "X-API-Key: $ECHO_KEY" | jq -e '[.services[].alias] | index("calc") != null' >/dev/null \
    || { echo "discovery on the private network did not list the private service"; exit 1; }
  CODE=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$GW_INTERNAL/s/$NS/calc/mcp" -H "X-API-Key: $ECHO_KEY" -d '{}')
  [ "$CODE" != 404 ] || { echo "the private service was not reachable on the private network"; exit 1; }
  api PATCH "/api/v1/services/$CALC_ID" '{"public":true}' >/dev/null
fi

echo "== an unavailable service is blocked with 503"
api PATCH "/api/v1/services/$CRM_ID" '{"health_url":""}' >/dev/null
for i in $(seq 1 30); do
  [ "$(api GET "/api/v1/services/$CRM_ID" | jq -r .service.health_status)" = unavailable ] && break
  sleep 1
done
CODE=$(curl -s -o /dev/null -w '%{http_code}' "$GW/s/$NS/crm/rest/customers" -H "X-API-Key: $ECHO_KEY")
[ "$CODE" = 503 ] || { echo "expected 503 for an unavailable service, got $CODE"; exit 1; }
api PATCH "/api/v1/services/$CRM_ID" '{"health_url":"/healthz"}' >/dev/null

echo "== statistics"
CALLS=$(api GET "/api/v1/stats?range=15m" | jq .summary.calls)
[ "$CALLS" -gt 0 ] || { echo "expected calls in the statistics, got $CALLS"; exit 1; }
api GET "/api/v1/stats?range=15m" | jq -c '.summary | {calls, errors, rps_peak, latency_ms}'
api GET "/api/v1/stats/live" | jq -c '.all | {rps_60s, calls_60s, inflight}'

echo "== per-agent view and call log"
api GET "/api/v1/services/$ECHO_ID/graph" | jq -c '[.nodes[] | {alias: .data.alias, role}]'
api GET "/api/v1/calls?limit=5" | jq -c '.[] | {protocol, method, status_code}'
echo "OK"
