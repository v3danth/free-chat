#!/usr/bin/env bash
# Runs the job scripts in $S/queue one at a time, in name order, for as long
# as the file $S/queue/KEEP exists. Each job's output goes to results/.
until grep -q DONE $S/trials/cores.txt 2>/dev/null; do sleep 15; done
while [ -e $S/queue/KEEP ]; do
  job=$(ls $S/queue/*.sh 2>/dev/null | head -1)
  if [ -z "$job" ]; then sleep 10; continue; fi
  name=$(basename "$job" .sh)
  mv "$job" $S/queue-done/
  bash $S/queue-done/$name.sh > $S/results/$name.txt 2>&1
  echo "EXIT $?" >> $S/results/$name.txt
done
