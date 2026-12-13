#!/bin/bash
# pg PATTERN [WIDTH] [MAX]: plan rows matching PATTERN
cd $REPO
echo "--- $1"
grep -nEi "$1" docs/test-plan.md | grep -E '^[0-9]+:\| *[A-Z]+-[0-9]+' | awk -F'|' -v w="${2:-160}" '{printf "%s|%s|%s|%s\n", $2, substr($3,1,50), substr($4,1,80), substr($6,1,w)}' | head -${3:-8}
