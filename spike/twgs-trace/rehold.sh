#!/bin/bash
# Restart the held TWGS session in container $1 (default twgs-dbg) with keys
# $2 (sent once /tmp/send exists) and print tw2002.exe's Wine pid.
set -u
name=${1:-twgs-dbg}
keys=${2:-T}  # driver args, e.g. T or '--login Newbie'
docker exec "$name" pkill -f "spike/hold_at_name" >/dev/null 2>&1
sleep 5
docker exec "$name" rm -f /tmp/ready /tmp/send
docker exec -d "$name" bash -c "python3 /spike/hold_at_name.py $keys > /tmp/hold.log 2>&1"
for _ in $(seq 1 60); do
  docker exec "$name" test -e /tmp/ready && break
  sleep 1
done
docker exec "$name" bash -c 'WINEDEBUG=-all winedbg --command "info proc" 2>&1' | awk '/tw2002/ {print $1}'
