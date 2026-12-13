cd $REPO
ulimit -n 200000
go test ./internal/fanout/ -run xxx -bench BenchmarkSendPath -benchtime 300x -count 3 2>&1 | grep -E "^Benchmark|FAIL|ok|skip|panic|\.go:"
