#!/usr/bin/env bash
# knobs.sh OUTFILE PEOPLE ROUNDS NAME=SETUP_CMD::ENV... : interleaved trials.
# Each arm is "name|setup shell command|extra server env (space separated)".
set -uo pipefail
out=$1 people=$2 rounds=$3; shift 3
for round in $(seq 1 "$rounds"); do
  for arm in "$@"; do
    IFS='@' read -r name setup envs <<< "$arm"
    label="knob-$name-$round"
    bash -c "$setup" >/dev/null 2>&1
    sleep 3
    # shellcheck disable=SC2086
    ~/drift/trial.sh "$label" "$people" MEMORY_LIMIT_MB=1400 $envs > /dev/null 2>&1
    line=$(grep -E "pass|fail" ~/drift/out/$label/trial.txt | tail -1)
    cpu=$(awk '{s+=$1} END {printf "%.1f", s*5/100}' ~/drift/out/$label/usage.txt)
    hold=$(tail -16 ~/drift/out/$label/usage.txt | awk '{s+=$1; n++} END {printf "%.1f", s/n}')
    rss=$(awk '{gsub("MB","",$2); if ($2>m) m=$2} END {print m}' ~/drift/out/$label/usage.txt)
    echo "$name r$round cpu_s=$cpu hold_cpu%=$hold peak_rss=${rss}MB :: $line" >> "$out"
  done
done
echo DONE >> "$out"
