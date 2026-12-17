#!/usr/bin/env bash
# Ingest throughput bench. A temporary collector process runs on the host,
# bound to the test ClickHouse (127.0.0.1:19000) and a separate kyr_ingest DB.
# tools/replay sends at each EPS step; for each step it reports how many rows
# were sent, written and spooled/dropped. Production data is never touched.
#
#   tools/bench/ingest.sh [proto] [duration_s] [eps...]
#   tools/bench/ingest.sh tcp-octet 60 2000 5000 10000 20000
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH=$PATH:/usr/local/go/bin
# Test ClickHouse parolası (make bench-ingest TEST_CH_PASSWORD ile verir; docker-compose.test.yml ile aynı).
export CLICKHOUSE_PASSWORD="${CLICKHOUSE_PASSWORD:-kyr-test}"

PROTO=${1:-tcp-octet}; DUR=${2:-60}; shift 2 || true
STEPS=("${@:-2000 5000 10000 20000}"); read -r -a STEPS <<<"${STEPS[*]}"
BIN=tools/bench/.bin; mkdir -p "$BIN"
DB=kyr_ingest; PORT_UDP=127.0.0.1:25514; PORT_TCP=127.0.0.1:25514; PORT_REL=127.0.0.1:25601
case $PROTO in udp) ADDR=$PORT_UDP ;; tcp | tcp-octet) ADDR=$PORT_TCP ;; reliable) ADDR=$PORT_REL; PROTO=tcp-octet ;; *) echo "proto?" >&2; exit 2 ;; esac
CH() { docker compose -f docker-compose.test.yml exec -T clickhouse clickhouse-client -u kyr "$@"; }

CH -q "DROP DATABASE IF EXISTS $DB SYNC; CREATE DATABASE $DB" --multiquery
( cd backend && go build -o "../$BIN/collector" ./cmd/collector )
( cd tools/replay && go build -o "../../$BIN/replay" . )
rm -rf "$BIN/spool" "$BIN/agent"; mkdir -p "$BIN/spool" "$BIN/agent/requests"

CLICKHOUSE_ADDR=127.0.0.1:19000 CLICKHOUSE_DB=$DB KYR_UDP_ADDR=$PORT_UDP KYR_TCP_ADDR=$PORT_TCP \
  KYR_TCP_RELIABLE_ADDR=$PORT_REL KYR_SPOOL_DIR=$BIN/spool KYR_AGENT_DIR=$BIN/agent \
  KYR_ALERTS_DIR=$BIN/agent KYR_STATS_INTERVAL=5s "$BIN/collector" >"$BIN/collector.log" 2>&1 &
pid=$!
trap 'kill $pid 2>/dev/null; wait $pid 2>/dev/null' EXIT
for _ in $(seq 60); do
  CH -d $DB -q "SELECT count() FROM system.tables WHERE database='$DB' AND name='logs'" 2>/dev/null | grep -q 1 && break
  sleep 1
done
sleep 3

printf '%-8s %-8s %-10s %-10s %-9s %-9s %-8s %s\n' step_eps sent written lost% cpu% rss_mb ins/s p_lag_s
for eps in "${STEPS[@]}"; do
  before=$(CH -d $DB -q "SELECT count() FROM logs")
  t0=$(date +%s)
  cpu0=$(awk '{print $14+$15}' /proc/$pid/stat)
  "$BIN/replay" -file backend/testdata/fortigate/traffic_forward.log -addr "$ADDR" -proto "$PROTO" \
    -eps "$eps" -duration "${DUR}s" -devid "FGTBENCH$(printf '%08d' "$eps")" 2>"$BIN/replay.err" | tail -1 >"$BIN/replay.out"
  sent=$(grep -oE '[0-9]+' "$BIN/replay.out" | head -1)
  # wait for the pipeline to drain (max 60 s)
  prev=-1
  for _ in $(seq 60); do
    now=$(CH -d $DB -q "SELECT count() FROM logs")
    [ "$now" = "$prev" ] && break
    prev=$now; sleep 1
  done
  t1=$(date +%s)
  cpu1=$(awk '{print $14+$15}' /proc/$pid/stat)
  rss=$(awk '/VmHWM/{print int($2/1024)}' /proc/$pid/status)
  written=$((now - before))
  lost=$(awk -v s="$sent" -v w="$written" 'BEGIN{printf "%.2f", (s>0)?(s-w)*100/s:0}')
  cpu=$(awk -v a="$cpu0" -v b="$cpu1" -v t="$((t1 - t0))" -v hz="$(getconf CLK_TCK)" 'BEGIN{printf "%.0f", (b-a)/hz/t*100}')
  lag=$((t1 - t0 - DUR))
  ins=$(CH -q "SELECT count() FROM system.part_log WHERE database='$DB' AND table='logs' AND event_type='NewPart' AND event_time > now() - INTERVAL $((t1 - t0)) SECOND")
  printf '%-8s %-8s %-10s %-10s %-9s %-9s %-8s %s\n' "$eps" "$sent" "$written" "$lost" "$cpu" "$rss" "$(awk -v i="$ins" -v t="$((t1 - t0))" 'BEGIN{printf "%.1f", i/t}')" "$lag"
done
echo "--- collector_stats (son) ---"
CH -d $DB -q "SELECT sum(received), sum(parsed), sum(parse_errors), sum(written), sum(spooled), sum(dropped), sum(udp_kernel_drops) FROM collector_stats FORMAT Vertical"
grep -iE 'warn|error' "$BIN/collector.log" | tail -5 || true
