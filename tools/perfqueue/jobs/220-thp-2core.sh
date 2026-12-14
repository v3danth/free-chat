set -uo pipefail
# Huge pages on two cores again: round 3 last time dropped 70 people. Watch for it.
thp=/sys/kernel/mm/transparent_hugepage/enabled
$S/ab.sh $S/results/thp2-ab.txt $S/src-head 36000 2 2800 3 "madvise@echo madvise | sudo tee $thp@" "always@echo always | sudo tee $thp@"
echo madvise | sudo tee $thp
cat $S/results/thp2-ab.txt
