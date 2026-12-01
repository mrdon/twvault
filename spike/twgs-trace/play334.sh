#!/bin/bash
# Start `twvault --mode 3.34b` in tmux session tw334, with an isolated data
# dir and the site name from twxproxy-db's .env (never printed).
#   play334.sh [fresh]
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
envf=/home/mrdon/dev/twxproxy-db/.env
[ "${1:-}" = fresh ] && rm -rf "$S/xdg"
mkdir -p "$S/xdg"
go build -o "$S/twvault" ./cmd/twvault || exit 1
tmux kill-session -t tw334 2>/dev/null
tmux new-session -d -s tw334 -x 80 -y 25 \
  "export XDG_DATA_HOME=$S/xdg TWVAULT_SITE=\"\$(grep ^TWGS_Key= $envf | cut -d= -f2-)\"; $S/twvault --mode 3.34b --user Donplay --log $S/twvault.log; echo EXITED \$?; sleep 600"
