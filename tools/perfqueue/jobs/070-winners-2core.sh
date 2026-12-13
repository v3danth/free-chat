set -uo pipefail
thp=/sys/kernel/mm/transparent_hugepage/enabled
$S/ab.sh $S/results/winners2-ab.txt $S/src-knobs2 36000 2 2800 3 "base@echo madvise | sudo tee $thp@" "thp-always@echo always | sudo tee $thp@" "ring@echo madvise | sudo tee $thp@SEND_MODE=ring"
echo madvise | sudo tee $thp
cat $S/results/winners2-ab.txt
