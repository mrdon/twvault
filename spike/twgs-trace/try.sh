#!/bin/bash
# One dev-loop iteration: fresh copy of the game tree, run w32run with KEYS,
# diff against a Wine single-step log (if given), show the screen tail.
#   try.sh KEYS [SECONDS] [WINE_SI_LOG START_HEX]
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
keys=$1
secs=${2:-6}
rm -rf "$S/run1"
cp -r "$S/TWGS" "$S/run1"
"$S/w32run" -seconds "$secs" -root "$S/run1" -log "$S/w32.log" -screen "$S/screen.ans" \
  -trace "$S/trace.txt" -trace-max 600000 ${EXTRA:-} -keys "$keys" "$S/run1/Game/tw2002.exe" | tail -1
if [ $# -ge 4 ]; then
  python3 -I "$(dirname "$0")/stepdiff.py" "$3" "$S/trace.txt" "$4" | head -3
fi
echo "--- screen tail:"
tail -c "${TAIL:-300}" "$S/screen.ans" | cat -v
echo
