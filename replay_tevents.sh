#!/usr/bin/env bash
set -euo pipefail

OUT_LOG="${1:-triage_runs.jsonl}"
URL="http://127.0.0.1:8080/triage"

send_event() {
  local name="$1"
  local payload="$2"
  local start_ns end_ns elapsed_ms body http_code

  start_ns=$(date +%s%N)
  body=$(curl -sS -w "\n%{http_code}" -X POST "$URL" \
    -H 'Content-Type: application/json' \
    -d "$payload")
  end_ns=$(date +%s%N)

  http_code=$(echo "$body" | tail -n1)
  json_body=$(echo "$body" | sed '$d')
  elapsed_ms=$(( (end_ns - start_ns) / 1000000 ))

  printf '[%s] status=%s latency=%sms\n' "$name" "$http_code" "$elapsed_ms"
  echo "$json_body" | jq .

  jq -cn \
    --arg ts "$(date -Iseconds)" \
    --arg name "$name" \
    --argjson status "$http_code" \
    --argjson latency_ms "$elapsed_ms" \
    --argjson response "$json_body" \
    '{ts:$ts,event:$name,http_status:$status,latency_ms:$latency_ms,response:$response}' >> "$OUT_LOG"
}

send_event "db_pool" '{
  "service": "ledger-api",
  "environment": "uat-sim",
  "event_code": "DB_POOL_EXHAUSTED",
  "message": "connection pool wait timeout after payments deploy"
}'

send_event "tls_expiry" '{
  "service": "ingress-gw",
  "environment": "uat-sim",
  "event_code": "TLS_EXPIRY_SOON",
  "message": "certificate-not-after warning on payment gateway listener"
}'

send_event "kafka_lag" '{
  "service": "settlement-consumer",
  "environment": "uat-sim",
  "event_code": "KAFKA_LAG_HIGH",
  "message": "consumer group partition lag spike during settlement batch"
}'

echo "Saved JSONL log to $OUT_LOG"
