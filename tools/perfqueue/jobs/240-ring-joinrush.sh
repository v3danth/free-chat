set -uo pipefail
# io_uring under overload that fits the 8 GB VM: one core, 30,000 people
# joining at 800 a second (normal runs join 100 a second). The 44,000 run
# ran the VM out of memory and the kernel killed the load generator.
export RATE=800
$S/abr.sh $S/results/ring-rush-ab.txt $S/src-head 30000 1 2000 3 "writes@true@" "ring@true@SEND_MODE=ring"
cat $S/results/ring-rush-ab.txt
