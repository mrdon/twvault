#!/bin/bash
# Set user 1's credits to each VALUE with TEDIT (scripted, on a copy of the
# play334.sh game) and print what TEDIT then shows.   tedit_credits.sh VALUE...
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
cmd='TW3 SITE=twvault DATA=C%3A%5CTWGS%5CGAME%5CGAMEA CPU=80  SYSOP GLOBALIP=00000000 '
for v in "$@"; do
  rm -rf "$S/tc" && cp -r "$S/xdg/tw/3.34b" "$S/tc"
  "$S/w32run" -seconds 40 -root "$S/tc" -log "$S/tc.log" -screen "$S/tc.ans" -cmd "$cmd" \
    -keys "U|1\r|H|$v\r|X|U|1\r|X|Q" "$S/tc/tedit.exe" >/dev/null
  got=$(sed 's/\x1b\[[0-9;]*[A-Za-z]//g' "$S/tc.ans" | tr -d '\r' | grep -a "Credits" | tail -1)
  echo "typed $v -> $got"
done
