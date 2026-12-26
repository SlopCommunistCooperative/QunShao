#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOMAXPROCS=1
mkdir -p bin data
go version
uptime
go build -trimpath -ldflags="-s -w" -o bin/adbot ./cmd/adbot
go test -run '^$' -bench 'Benchmark(Score|Judge|ScanQR)$' -benchmem -count=5 ./internal/model ./internal/guard ./internal/media
awk '{ sample[NR]=$0 }
END {
    for(i=0;i<1000;i++){
        for(j=1;j<=NR;j++){
            line=sample[j]
            match(line, /"time":[0-9]+/)
            stamp=substr(line,RSTART+7,RLENGTH-7)+10000*i
            sub(/"time":[0-9]+/, "\"time\":" stamp, line)
            print line
        }
    }
}' examples/replay.jsonl >data/bench-input.jsonl
case "$(uname)" in
    Darwin) option=-l ;;
    Linux) option=-v ;;
    *) echo "Requires BSD or GNU time"; exit 1 ;;
esac
for run in 1 2 3 4 5; do
    /usr/bin/time "$option" bin/adbot -replay data/bench-input.jsonl >data/bench-result.jsonl
    awk -F '"action":"' '
        BEGIN {split("allow delete mute delete review delete allow ban",want," ")}
        {split($2,a,"\""); if(a[1]!=want[1+(NR-1)%8]) bad++}
        END {print NR " decisions, " bad+0 " errors"; if (NR!=8000 || bad) exit 1}
    ' data/bench-result.jsonl
done
