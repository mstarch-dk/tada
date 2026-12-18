#!/usr/bin/env bash
# Send one trace, one metric and one log line to the collector over OTLP/HTTP,
# then find each of them through Grafana's datasources.
# Usage: dev/obs/smoke.sh   (normally run as: make dev-obs-smoke)
set -euo pipefail

OTLP=http://localhost:4318
GRAFANA=http://localhost:3002
SERVICE=tada-smoke
TIMEOUT=60 # seconds, per signal

die() {
  echo "$0: $*" >&2
  exit 1
}

for tool in curl jq openssl; do
  command -v "$tool" >/dev/null || die "$tool is not installed"
done

trace_id=$(openssl rand -hex 16)
span_id=$(openssl rand -hex 8)
now=$(date +%s)
resource=$(jq -nc --arg s "$SERVICE" '{attributes: [{key: "service.name", value: {stringValue: $s}}]}')

# send <signal> <json>
send() {
  curl --silent --show-error --fail-with-body --output /dev/null \
    --header 'Content-Type: application/json' --data-binary "$2" "$OTLP/v1/$1" ||
    die "the collector did not accept the $1; run 'make dev-obs-up' first"
}

send traces "$(jq -nc --argjson r "$resource" --arg t "$trace_id" --arg s "$span_id" --arg now "$now" \
  '{resourceSpans: [{resource: $r, scopeSpans: [{spans: [{traceId: $t, spanId: $s, name: "smoke", kind: 1,
    startTimeUnixNano: ($now + "000000000"), endTimeUnixNano: ($now + "250000000")}]}]}]}')"
# The value is the current time, so that this run can be told from earlier ones.
send metrics "$(jq -nc --argjson r "$resource" --arg now "$now" \
  '{resourceMetrics: [{resource: $r, scopeMetrics: [{metrics: [{name: "tada.smoke.time", unit: "s",
    gauge: {dataPoints: [{timeUnixNano: ($now + "000000000"), asInt: $now}]}}]}]}]}')"
send logs "$(jq -nc --argjson r "$resource" --arg t "$trace_id" --arg s "$span_id" --arg now "$now" \
  '{resourceLogs: [{resource: $r, scopeLogs: [{logRecords: [{timeUnixNano: ($now + "000000000"),
    severityNumber: 9, severityText: "INFO", body: {stringValue: "smoke test"}, traceId: $t, spanId: $s}]}]}]}')"

# find <signal> <datasource> <jq condition> <path> [curl argument...]
# Repeat the query until the condition holds for the answer.
find() {
  local signal=$1 source=$2 condition=$3 path=$4 answer='' deadline=$((SECONDS + TIMEOUT))
  shift 4
  while ((SECONDS < deadline)); do
    answer=$(curl --silent --show-error --max-time 10 --get "$@" \
      "$GRAFANA/api/datasources/proxy/uid/$source/$path" 2>&1) || true
    if jq -e "$condition" <<<"$answer" >/dev/null 2>&1; then
      printf 'ok    %-7s found in %s\n' "$signal" "$source"
      return
    fi
    sleep 1
  done
  die "$signal not found in $source after $TIMEOUT s; last answer: $answer"
}

find trace tempo '[.. | objects | select(.name? == "smoke")] | length == 1' "api/v2/traces/$trace_id"
find metric prometheus '.data.result | length == 1' api/v1/query \
  --data-urlencode "query=tada_smoke_time_seconds{job=\"$SERVICE\"} == $now"
find log loki '[.data.result[].values[]] | length == 1' loki/api/v1/query_range \
  --data-urlencode "query={service_name=\"$SERVICE\"} | trace_id=\"$trace_id\""

echo "Trace id $trace_id; look around in $GRAFANA/explore"
