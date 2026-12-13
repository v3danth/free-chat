#!/usr/bin/env bash
# diag.sh LABEL PEOPLE CORES HEAP: one trial that also samples, every 10 s,
# the CPU the load generator and the server used (percent of one core) and
# the kernel's TCP memory, to see which side gives way first.
S=$S
label=$1; out=$S/results/diag-$label.txt
ticks() { local pid; pid=$(pgrep -f "drift/bin/$1" | head -1); [ -n "$pid" ] && awk '{print $14+$15}' "/proc/$pid/stat" 2>/dev/null || echo 0; }
: > "$out"
( pl=0; ps=0; while true; do
    l=$(ticks loadtest); s=$(ticks server)
    echo "$(date +%H:%M:%S) rig $(( (l-pl)/10 ))% server $(( (s-ps)/10 ))% $(grep -E '^TCP:' /proc/net/sockstat) aborts_on_memory $(nstat -az 2>/dev/null | awk '/TcpExtTCPAbortOnMemory/{print $2}')"
    pl=$l; ps=$s; sleep 10; done ) >> "$out" &
sampler=$!
"$S/trialn.sh" "diag-$label" "$2" "$3" MEMORY_LIMIT_MB="$4" > /dev/null 2>&1
kill $sampler
echo "result: $(grep -E 'trip p50|first failed' ~/drift/out/diag-$label/trial.txt | cut -c1-260 | tr '\n' ' ')" >> "$out"
echo DONE >> "$out"
