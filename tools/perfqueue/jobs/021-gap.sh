# The laptop needs to be quiet during trials, so its own benchmarks and the
# CI run in this gap. Trials go on when gap-done appears.
touch $S/gap-open
until [ -e $S/gap-done ]; do sleep 5; done
rm -f $S/gap-open $S/gap-done
