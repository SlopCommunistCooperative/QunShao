#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOMAXPROCS=1
mkdir -p bin data
go version
uptime
go build -trimpath -ldflags="-s -w" -o bin/adbot ./cmd/adbot
go test -run '^$' -bench 'Benchmark(Score|Judge|ScanQR)$' -benchmem -count=5 ./internal/model ./internal/guard ./internal/media
./scripts/replay-benchmark.sh ./bin/adbot
