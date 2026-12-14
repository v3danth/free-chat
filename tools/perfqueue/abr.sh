#!/usr/bin/env bash
# ab.sh OUT SRC PEOPLE CORES HEAPMB ROUNDS "name@setup@env..." ...: trials
# in turn, one line of numbers each.
set -uo pipefail
out=$1 src=$2 people=$3 cores=$4 heap=$5 rounds=$6; shift 6
for round in $(seq 1 "$rounds"); do
  for arm in "$@"; do
    IFS='@' read -r name setup envs armsrc <<< "$arm"
    label="ab-$name-c$cores-$people-$round"
    bash -c "$setup" >/dev/null 2>&1
    sleep 3
    # shellcheck disable=SC2086
    DRIFT_SRC=${armsrc:-$src} $S/trialr.sh "$label" "$people" "$cores" MEMORY_LIMIT_MB=$heap $envs > /dev/null 2>&1
    d=~/drift/out/$label
    cpu=$(awk '{s+=$1} END {printf "%.1f", s*5/100}' $d/usage.txt)
    hold=$(tail -16 $d/usage.txt | awk '{s+=$1; n++} END {printf "%.1f", s/n}')
    rss=$(awk '{v=$2+0; if (v>m) m=v} END {print m}' $d/usage.txt)
    echo "$name c=$cores n=$people r$round cpu_s=$cpu hold_cpu%=$hold peak_rss=${rss}MB :: $(grep -E 'trip p50' $d/trial.txt | tail -1 | sed 's/.*connects/connects/') :: $(grep -hE 'server sockets|^TCP:' $d/*.txt 2>/dev/null | tr '\n' ' ' | cut -c1-200)" >> "$out"
  done
done
