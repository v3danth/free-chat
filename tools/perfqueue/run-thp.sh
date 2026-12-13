#!/usr/bin/env bash
thp=/sys/kernel/mm/transparent_hugepage/enabled
$S/knobs.sh $S/trials/thp.txt 24000 2 \
  "thp-madvise@echo madvise | sudo tee $thp@" \
  "thp-always@echo always | sudo tee $thp@"
echo madvise | sudo tee $thp
