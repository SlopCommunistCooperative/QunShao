#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
export GOMAXPROCS=1
unset BOT_TOKEN MODEL_PATH
program=${1:-./adbot}
test -x "$program"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
uname -sm
uptime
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
}' examples/replay.jsonl >"$work/input"
for run in 1 2 3 4 5; do
    if [ -x /usr/bin/time ]; then
        case "$(uname)" in
            Darwin) option=-l ;;
            Linux) option=-v ;;
            *) exit 1 ;;
        esac
        /usr/bin/time "$option" "$program" -replay "$work/input" >"$work/result"
    else
        start=$(date +%s%N)
        "$program" -replay "$work/input" >"$work/result" &
        pid=$!
        while [ -r "/proc/$pid/status" ]; do
            awk '/VmHWM/ {print $2}' "/proc/$pid/status" 2>/dev/null || :
            sleep 0.02
        done >"$work/hwm"
        wait "$pid"
        echo "$((($(date +%s%N)-start)/1000000)) ms elapsed"
        awk '$1>peak {peak=$1} END {print peak+0 " KiB sampled peak RSS"}' "$work/hwm"
    fi
    awk -F '"action":"' '
        BEGIN {split("allow delete mute delete review delete allow ban",want," ")}
        {split($2,a,"\""); if(a[1]!=want[1+(NR-1)%8]) bad++}
        END {print NR " decisions, " bad+0 " errors"; if (NR!=8000 || bad) exit 1}
    ' "$work/result"
done
