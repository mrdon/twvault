#!/bin/bash
# Two sessions on one game directory: first KEYS1 (ends with Q or {hangup}),
# then a returning login with KEYS2. Prints both outcomes and the 2nd screen.
#   session2.sh KEYS1 KEYS2
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
rm -rf "$S/two"
cp -r "$S/TWGS" "$S/two"
for k in "$1" "$2"; do
  "$S/w32run" -seconds 150 -root "$S/two" -log "$S/two.log" -screen "$S/two.ans" \
    -login Tracer -keys "$k" "$S/two/Game/tw2002.exe" | grep -m1 stopped
done
sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$S/two.ans" | tr -d '\r' | grep -a -v '^\s*$' | tail -"${LINES_SHOWN:-14}"
