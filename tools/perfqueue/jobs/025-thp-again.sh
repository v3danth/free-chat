$S/ab.sh $S/results/thp-ab.txt $S/src-knobs 24000 1 1400 3 \
  "thp-madvise@echo madvise | sudo tee /sys/kernel/mm/transparent_hugepage/enabled@" \
  "thp-always@echo always | sudo tee /sys/kernel/mm/transparent_hugepage/enabled@"
echo madvise | sudo tee /sys/kernel/mm/transparent_hugepage/enabled
cat $S/results/thp-ab.txt
