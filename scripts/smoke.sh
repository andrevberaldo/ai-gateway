#!/usr/bin/env bash
# Teste de fumaça ponta a ponta: login, token, registro dos três exemplos,
# conexões, descoberta e chamadas pelo gateway.
#
# Variáveis: GATEWAY_URL, ADMIN_EMAIL, ADMIN_PASSWORD e as URLs dos exemplos
# como o gateway as enxerga (ECHO_URL, CALC_URL, CRM_URL).
set -euo pipefail

GW=${GATEWAY_URL:-http://localhost:8080}
ECHO_URL=${ECHO_URL:-http://echo-agent:9001}
CALC_URL=${CALC_URL:-http://calc-mcp:9002/mcp}
CRM_URL=${CRM_URL:-http://crm-api:9003}
CRM_KEY=${CRM_KEY:-segredo-crm}
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

api() { # método caminho [json]
  curl -sS -f -b "$JAR" -c "$JAR" -X "$1" "$GW$2" -H 'Content-Type: application/json' ${3:+-d "$3"}
}

echo "== aguardando o gateway em $GW"
for i in $(seq 1 60); do
  [ "$(curl -s -o /dev/null -w '%{http_code}' "$GW/api/v1/auth/me")" = 401 ] && break
  sleep 1
done

echo "== login"
api POST /api/v1/auth/login "{\"email\":\"${ADMIN_EMAIL:-admin@example.com}\",\"password\":\"${ADMIN_PASSWORD:-admin12345}\"}" >/dev/null

echo "== token de registro"
TOKEN=$(api POST /api/v1/registration-tokens '{"description":"smoke","auto_approve":true,"single_use":false}' | jq -r .token)

register() { curl -sS -f -X POST "$GW/api/v1/services/register" -H 'Content-Type: application/json' -d "$1"; }

echo "== registro dos serviços"
ECHO=$(register "{\"type\":\"a2a\",\"alias\":\"echo\",\"url\":\"$ECHO_URL\",\"registration_token\":\"$TOKEN\"}")
ECHO_ID=$(jq -r .service.id <<<"$ECHO")
ECHO_KEY=$(jq -r '.api_key // empty' <<<"$ECHO")
CALC_ID=$(register "{\"type\":\"mcp\",\"alias\":\"calc\",\"url\":\"$CALC_URL\",\"registration_token\":\"$TOKEN\"}" | jq -r .service.id)
CRM_ID=$(register "{\"type\":\"rest\",\"alias\":\"crm\",\"url\":\"$CRM_URL\",\"descriptor_url\":\"$CRM_URL/openapi.yaml\",\"registration_token\":\"$TOKEN\",\"outbound_auth\":{\"kind\":\"header\",\"header_name\":\"X-CRM-Key\",\"value\":\"$CRM_KEY\"}}" | jq -r .service.id)
if [ -z "$ECHO_KEY" ]; then # já registrado antes: gera uma key nova
  ECHO_KEY=$(api POST "/api/v1/services/$ECHO_ID/credentials" '{"kind":"inbound_api_key"}' | jq -r .api_key)
fi

echo "== cliente externo"
CLIENT=$(api POST /api/v1/clients '{"alias":"app-teste","name":"App de teste","kind":"app"}' 2>/dev/null || true)
if [ -n "$CLIENT" ]; then
  CLIENT_ID=$(jq -r .client.id <<<"$CLIENT"); CLIENT_KEY=$(jq -r .api_key <<<"$CLIENT")
else
  CLIENT_ID=$(api GET /api/v1/clients | jq -r '.[] | select(.alias=="app-teste") | .id')
  CLIENT_KEY=$(api POST "/api/v1/clients/$CLIENT_ID/credentials" '{}' | jq -r .api_key)
fi

echo "== sem conexão, a descoberta vem vazia e a chamada dá 404"
# Em uma segunda execução, começa do zero apagando as conexões do echo.
for C in $(api GET "/api/v1/connections?consumer_id=$ECHO_ID" | jq -r '.[].id') \
         $(api GET "/api/v1/connections?target_id=$ECHO_ID" | jq -r '.[].id'); do
  api DELETE "/api/v1/connections/$C" >/dev/null
done
N=$(curl -sS -f "$GW/api/v1/discovery" -H "X-API-Key: $ECHO_KEY" | jq '.services | length')
[ "$N" = 0 ] || { echo "esperava 0 serviços, veio $N"; exit 1; }
NS=$(jq -r .service.namespace <<<"$ECHO")
CODE=$(curl -s -o /dev/null -w '%{http_code}' "$GW/s/$NS/crm/rest/clientes" -H "X-API-Key: $ECHO_KEY")
[ "$CODE" = 404 ] || { echo "esperava 404 sem conexão, veio $CODE"; exit 1; }

echo "== conexões: echo -> calc, echo -> crm, app-teste -> echo"
connect() { api POST /api/v1/connections "{\"consumer_kind\":\"$1\",\"consumer_id\":\"$2\",\"target_service_id\":\"$3\"}" >/dev/null 2>&1 || true; }
connect service "$ECHO_ID" "$CALC_ID"
connect service "$ECHO_ID" "$CRM_ID"
connect client "$CLIENT_ID" "$ECHO_ID"

echo "== o agente echo usa o gateway"
GATEWAY_URL=$GW GATEWAY_API_KEY=$ECHO_KEY ${GATEWAY_CLIENT:-go run ./examples/gateway-client}
echo "== o cliente externo app-teste usa o gateway"
OUT=$(GATEWAY_URL=$GW GATEWAY_API_KEY=$CLIENT_KEY ${GATEWAY_CLIENT:-go run ./examples/gateway-client})
echo "$OUT"
grep -q "eco para $NS/app-teste" <<<"$OUT" || { echo "o agente não recebeu o X-Gateway-Caller esperado"; exit 1; }

echo "== visão por agente e log"
api GET "/api/v1/services/$ECHO_ID/graph" | jq -c '[.nodes[] | {alias: .data.alias, role}]'
api GET "/api/v1/calls?limit=5" | jq -c '.[] | {protocol, method, status_code}'
echo "OK"
