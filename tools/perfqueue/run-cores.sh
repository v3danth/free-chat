#!/usr/bin/env bash
# Waits for the huge-page trials, then runs the crowd on 1, 2 and 4 cores.
set -uo pipefail
until grep -q DONE $S/trials/thp.txt 2>/dev/null; do sleep 10; done
out=$S/trials/cores.txt
run() { # label people cores heapMB
  $S/trialn.sh "$1" "$2" "$3" MEMORY_LIMIT_MB=$4 > /dev/null 2>&1
  { echo "$1 cores=$3 heap_limit=$4MB :: $(grep -E 'trip p50' ~/drift/out/$1/trial.txt | tail -1)"
    echo "   cpu/rss: $(tr '\n' ' ' < ~/drift/out/$1/usage.txt | cut -c1-1500)"
    echo "   $(grep -E 'Capacity|server sockets|sockstat|TCP:' ~/drift/out/$1/trial.txt ~/drift/out/$1/*.txt 2>/dev/null | tail -3 | tr '\n' ' ')"; } >> "$out"
}
run cores1-28000 28000 1 1400
run cores2-32000 32000 2 2800
run cores2-48000 48000 2 2800
run cores4-48000 48000 4 4200
run cores4-60000 60000 4 4200
echo DONE >> "$out"
