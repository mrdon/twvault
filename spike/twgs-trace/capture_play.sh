#!/bin/bash
# Single-step the real TW2002.EXE (under TWGS/Wine) from ADDR in the play
# process (the one TWGS starts after menu choice T), logging in as NAME.
#   capture_play.sh ADDR STEPS OUT [NAME] [CONTAINER]
set -u
addr=$1 steps=$2 out=$3 name=${4:-Newbie} c=${5:-twgs-dbg}
here=$(dirname "$0")
docker exec "$c" rm -f /tmp/ready2 /tmp/send2
"$here/rehold.sh" "$c" "--login $name" >/dev/null
docker exec "$c" touch /tmp/send
for _ in $(seq 1 90); do
  docker exec "$c" test -e /tmp/ready2 && break
  sleep 1
done
pid=$(docker exec "$c" bash -c 'WINEDEBUG=-all winedbg --command "info proc" 2>&1' | awk '/tw2002/ {print $1}' | tail -1)
echo "play pid $pid" >&2
docker exec "$c" bash -c "(printf 'attach 0x$pid\nbreak *0x$addr\ncont\n'; sleep 20; printf 'delete 1\n'; for i in \$(seq 1 $steps); do printf 'si\n'; done; printf 'detach\nquit\n') | WINEDEBUG=-all timeout 580 winedbg > /tmp/si.log 2>&1 & sleep 4; touch /tmp/send2; wait; cat /tmp/si.log" > "$out"
grep -m1 "Stopped" "$out" >&2 || echo "breakpoint not hit" >&2
