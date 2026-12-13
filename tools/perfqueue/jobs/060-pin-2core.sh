set -uo pipefail
$S/ab.sh $S/results/pin-ab.txt $S/src-knobs2 44000 2 2800 3 "base@true@" "pinned@true@SENDER_CORE=0"
cat $S/results/pin-ab.txt
