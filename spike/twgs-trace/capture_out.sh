#!/bin/bash
# Log the strings the real TW2002.EXE play process passes to GS_sendString,
# starting once ADDR executes.   capture_out.sh ADDR COUNT OUT [NAME] [CONTAINER]
set -u
addr=$1 count=$2 out=$3 name=${4:-Newbie} c=${5:-twgs-dbg}
here=$(dirname "$0")
docker exec "$c" rm -f /tmp/ready2 /tmp/send2
"$here/rehold.sh" "$c" "--login $name" >/dev/null
docker exec "$c" touch /tmp/send
for _ in $(seq 1 90); do
  docker exec "$c" test -e /tmp/ready2 && break
  sleep 1
done
pid=$(docker exec "$c" bash -c 'WINEDEBUG=-all winedbg --command "info proc" 2>&1' | awk '/tw2002/ {print $1}' | tail -1)
# GS_sendString = TWGSGate base 0x3d0000 + 0x12108
docker exec "$c" bash -c "(printf 'attach 0x$pid\nbreak *0x$addr\ncont\n'; sleep 20; printf 'delete 1\nbreak *0x3e2108\ncont\n'; for i in \$(seq 1 $count); do sleep 0.3; printf 'x /s *(int*)(\$esp+4)\ncont\n'; done; printf 'detach\nquit\n') | WINEDEBUG=-all timeout 300 winedbg > /tmp/out.log 2>&1 & sleep 4; touch /tmp/send2; wait; cat /tmp/out.log" > "$out"
