set -uo pipefail
# The sender pinned to one core, two cores, 36,000 people (44,000 was too near the edge).
$S/ab.sh $S/results/pin36-ab.txt $S/src-head 36000 2 2800 3 "base@true@" "pinned@true@SENDER_CORE=0"
cat $S/results/pin36-ab.txt
