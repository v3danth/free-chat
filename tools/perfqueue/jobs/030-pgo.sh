set -uo pipefail
# A profile of the server under a real crowd, from the huge-page baseline runs.
rm -rf $S/src-pgo && cp -a $S/src-knobs $S/src-pgo
go tool pprof -proto ~/drift/out/knob-thp-madvise-2/cpu-*.pb.gz > $S/src-pgo/cmd/server/default.pgo
ls -la $S/src-pgo/cmd/server/default.pgo
$S/ab.sh $S/results/pgo-ab.txt $S/src-knobs 24000 1 1400 3 "base@true@" "pgo@true@@$S/src-pgo"
cat $S/results/pgo-ab.txt
