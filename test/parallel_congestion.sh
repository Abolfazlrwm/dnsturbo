#!/usr/bin/env bash
# parallel_congestion.sh — end-to-end parallel congestion test.
#
# Spins up:
#   * a local HTTP origin serving a deterministic byte payload
#   * dnsturbo server on UDP 18555
#   * dnsturbo client with a SOCKS5 listener on 127.0.0.1:11133
#
# Then fires N parallel curl requests through the SOCKS5 proxy and reports
# success rate, total throughput, and a few key metrics. Logs go to
# /tmp/dnsturbo_par_*.log so failures can be inspected.
#
# Usage:
#   ./test/parallel_congestion.sh                 # default: 64 parallel, 256KB each
#   PARALLEL=128 SIZE=$((1<<20)) ./test/parallel_congestion.sh
#   LOSS_PCT=5 ./test/parallel_congestion.sh      # inject loss with `tc` (needs root)
set -uo pipefail

cd "$(dirname "$0")/.."

PARALLEL="${PARALLEL:-64}"
SIZE="${SIZE:-262144}"          # bytes per request
DURATION="${DURATION:-0}"       # if >0, run for this many seconds in a loop
TUN_PORT="${TUN_PORT:-18555}"
SOCKS_PORT="${SOCKS_PORT:-11133}"
ORIGIN_PORT="${ORIGIN_PORT:-18080}"
PSK="${DNSTURBO_MASTER_PSK:-paralleltest_psk_v7}"
LOG_DIR="${LOG_DIR:-/tmp/dnsturbo_par}"
mkdir -p "$LOG_DIR"

echo "==> Building dnsturbo"
go build -o "$LOG_DIR/dnsturbo" .

# Tear down any leftover processes
pkill -f "$LOG_DIR/dnsturbo" 2>/dev/null || true
pkill -f "parallel_origin.py" 2>/dev/null || true
sleep 0.3

# 1) Local HTTP origin --------------------------------------------------------
cat > "$LOG_DIR/parallel_origin.py" <<PY
import sys, os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SIZE = int(os.environ.get("SIZE", "262144"))
PAY  = (b"X" * 1024)

class H(BaseHTTPRequestHandler):
    def log_message(self, *a, **kw): pass
    def do_GET(self):
        n = SIZE
        try:
            if self.path.startswith("/n/"):
                n = int(self.path[3:])
        except Exception:
            pass
        self.send_response(200)
        self.send_header("Content-Length", str(n))
        self.send_header("Content-Type", "application/octet-stream")
        self.end_headers()
        sent = 0
        while sent < n:
            chunk = PAY[: min(len(PAY), n - sent)]
            try:
                self.wfile.write(chunk)
            except Exception:
                return
            sent += len(chunk)

srv = ThreadingHTTPServer(("127.0.0.1", int(sys.argv[1])), H)
srv.serve_forever()
PY
SIZE=$SIZE python3 "$LOG_DIR/parallel_origin.py" "$ORIGIN_PORT" \
    > "$LOG_DIR/origin.log" 2>&1 &
ORIGIN_PID=$!

# 2) dnsturbo server ----------------------------------------------------------
DNSTURBO_MASTER_PSK="$PSK" \
DNSTURBO_LISTEN="127.0.0.1:$TUN_PORT" \
DNSTURBO_METRICS_MS=2000 \
DNSTURBO_UDP_WORKERS=0 \
"$LOG_DIR/dnsturbo" server > "$LOG_DIR/server.log" 2>&1 &
SERVER_PID=$!

# 3) dnsturbo client ----------------------------------------------------------
DNSTURBO_MASTER_PSK="$PSK" \
DNSTURBO_SERVER="127.0.0.1:$TUN_PORT" \
DNSTURBO_SOCKS="127.0.0.1:$SOCKS_PORT" \
DNSTURBO_METRICS_MS=2000 \
DNSTURBO_UDP_WORKERS=0 \
"$LOG_DIR/dnsturbo" client > "$LOG_DIR/client.log" 2>&1 &
CLIENT_PID=$!

cleanup() {
    kill -INT "$CLIENT_PID" "$SERVER_PID" "$ORIGIN_PID" 2>/dev/null || true
    sleep 0.2
    kill -KILL "$CLIENT_PID" "$SERVER_PID" "$ORIGIN_PID" 2>/dev/null || true
}
trap cleanup EXIT

# Wait for SOCKS5 to come up
for i in $(seq 1 50); do
    if exec 3<>/dev/tcp/127.0.0.1/$SOCKS_PORT 2>/dev/null; then
        exec 3<&-
        exec 3>&-
        break
    fi
    sleep 0.1
done
echo "==> Running test: parallel=$PARALLEL size=$SIZE"

run_batch() {
    local outdir="$1"
    rm -rf "$outdir"; mkdir -p "$outdir"
    local pids=()
    local t0=$(date +%s.%N)
    for i in $(seq 1 "$PARALLEL"); do
        (
            curl -sS --max-time 60 \
                --socks5-hostname "127.0.0.1:$SOCKS_PORT" \
                "http://127.0.0.1:$ORIGIN_PORT/n/$SIZE" \
                -o "$outdir/r_$i.bin" \
                -w "%{http_code} %{size_download} %{time_total}\n" \
                > "$outdir/r_$i.stat" 2>"$outdir/r_$i.err" \
                || echo "FAIL $i" >> "$outdir/fail.log"
        ) &
        pids+=($!)
    done
    wait "${pids[@]}" 2>/dev/null || true
    local t1=$(date +%s.%N)
    local elapsed=$(awk "BEGIN{print $t1-$t0}")

    local ok=0 fail=0 bytes=0
    for f in "$outdir"/r_*.stat; do
        [[ -s "$f" ]] || { fail=$((fail+1)); continue; }
        local code size; read -r code size _ < "$f"
        if [[ "$code" == "200" && "$size" -ge "$SIZE" ]]; then
            ok=$((ok+1)); bytes=$((bytes+size))
        else
            fail=$((fail+1))
        fi
    done
    local mibps=$(awk "BEGIN{if($elapsed>0) printf \"%.2f\", ($bytes/1048576)/$elapsed; else print 0}")
    echo "    elapsed=${elapsed}s ok=$ok fail=$fail bytes=$bytes throughput=${mibps} MiB/s"
    echo "$ok $fail $bytes $elapsed" > "$outdir/summary"
}

if [[ "$DURATION" -gt 0 ]]; then
    end=$(( $(date +%s) + DURATION ))
    pass=0
    while [[ $(date +%s) -lt $end ]]; do
        pass=$((pass+1))
        echo "-- pass $pass"
        run_batch "$LOG_DIR/out_$pass"
    done
else
    run_batch "$LOG_DIR/out"
fi

echo "==> Server tail"
tail -n 8 "$LOG_DIR/server.log"
echo "==> Client tail"
tail -n 8 "$LOG_DIR/client.log"

# Look for known-bad signals in the logs
errs=$(grep -Ei "panic|fatal|race|goroutine .* blocked" "$LOG_DIR"/{server,client}.log || true)
if [[ -n "$errs" ]]; then
    echo "==> WARNING: suspicious entries"
    echo "$errs" | head -20
    exit 2
fi
