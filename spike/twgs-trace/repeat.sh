#!/bin/bash
# Run a scripted login N times with KEYS on fresh copies; print each outcome.
#   repeat.sh N KEYS [SECONDS]
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
n=$1 keys=$2 secs=${3:-90}
for i in $(seq 1 "$n"); do
  rm -rf "$S/rep$i"
  cp -r "$S/TWGS" "$S/rep$i"
  "$S/w32run" -seconds "$secs" -root "$S/rep$i" -log "$S/rep$i.log" -screen "$S/rep$i.ans" \
    -login Tracer ${EXTRA:-} -keys "$keys" "$S/rep$i/Game/tw2002.exe" | grep "stopped\|stack" | tr "\n" " " | sed "s/^/run $i: /"; echo &
done
wait
