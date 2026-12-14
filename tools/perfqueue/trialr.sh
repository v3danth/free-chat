#!/usr/bin/env bash
# trialn.sh LABEL PEOPLE CORES [extra server env...]: build, run one soak trial with
# the server on cores 0..CORES-1 and the load on the rest, and keep its output and a CPU profile in ~/drift/out.
set -euo pipefail
label=$1 people=$2 cores=$3; shift 3
repo=${DRIFT_SRC:-$S/src-base}
out=~/drift/out/$label; mkdir -p "$out" ~/drift/bin
cd "$repo"
go build -o ~/drift/bin/server ./cmd/server
go build -o ~/drift/bin/loadtest ./cmd/loadtest
ulimit -n 200000
rm -f ~/drift/drift.db*
env JWT_SECRET="$(head -c 32 /dev/urandom | base64)" "$@" DATABASE_PATH=$HOME/drift/drift.db MEDIA_STORAGE_PATH=$HOME/drift/uploads \
  SERVER_PORT=18080 BEHIND_PROXY=true METRICS_ADDR= PPROF_ADDR=localhost:16060 CAPACITY_USERS=0 BLUR_URL= \
  POW_DIFFICULTY=0 GOMAXPROCS=$cores taskset -c 0-$((cores-1)) ~/drift/bin/server > "$out/server.log" 2>&1 &
srv=$!
trap "kill $srv 2>/dev/null; wait $srv 2>/dev/null" EXIT
for _ in $(seq 1 50); do curl -fs localhost:18080/robots.txt >/dev/null && break; sleep 0.2; done
( for k in $(seq 1 8); do sleep 10; curl -fs "localhost:16060/debug/pprof/profile?seconds=30" -o "$out/cpu-$k.pb.gz" || break; done ) &
# CPU of the last 5 s in percent of one core (ticks are 1/100 s), and RSS in MB.
( prev=0; while kill -0 $srv 2>/dev/null; do
    t=$(awk "{print \$14+\$15}" /proc/$srv/stat); rss=$(awk "/VmRSS/{print int(\$2/1024)}" /proc/$srv/status)
    echo "$(( (t-prev)/5 ))% ${rss}MB"; prev=$t; sleep 5; done ) > "$out/usage.txt" &
# Kernel socket memory during the hold: the server-side sockets (skmem r+t+f+w
# summed over port 18080) and the whole system (/proc/net/sockstat).
( sleep $(( people / 100 + 80 )); ss -tmn state established "( sport = :18080 )" | grep -o "skmem:([^)]*)" | awk -F"[(,)]" '{for(i=2;i<=NF;i++){k=substr($i,1,1); v=substr($i,2)+0; if($i ~ /^r[0-9]/) r+=v; if($i ~ /^t[0-9]/) t+=v; if($i ~ /^f[0-9]/) f+=v; if($i ~ /^w[0-9]/) w+=v}; n++} END {printf "server sockets %d: r %.1f MB, t %.1f MB, f %.1f MB, w %.1f MB\n", n, r/1048576, t/1048576, f/1048576, w/1048576}' > "$out/sockmem.txt"; cat /proc/net/sockstat >> "$out/sockmem.txt" ) &
taskset -c $cores-6 ~/drift/bin/loadtest -url http://localhost:18080 -soak -from "$people" -to "$people" -rate ${RATE:-100} -hold 90s -step 1000000 2>&1 | tee "$out/trial.txt"
