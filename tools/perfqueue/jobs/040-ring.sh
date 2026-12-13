set -uo pipefail
$S/ab.sh $S/results/ring-ab.txt $S/src-knobs 24000 1 1400 3 "base@true@" "ring@true@SEND_MODE=ring"
cat $S/results/ring-ab.txt
