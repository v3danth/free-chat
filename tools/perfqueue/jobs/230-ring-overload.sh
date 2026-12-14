set -uo pipefail
# io_uring under overload: one core, 44,000 people joining at 400 a second
# (one core holds 24,000 cleanly), plain writes against SEND_MODE=ring.
export RATE=400
$S/abr.sh $S/results/ring-overload-ab.txt $S/src-head 44000 1 2800 3 "writes@true@" "ring@true@SEND_MODE=ring"
cat $S/results/ring-overload-ab.txt
