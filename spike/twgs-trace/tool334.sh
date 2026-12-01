#!/bin/bash
# Start `twvault tool KEY --mode 3.34b` in tmux session tw334tool, on the
# isolated data dir play334.sh uses.   tool334.sh KEY
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
go build -o "$S/twvault" ./cmd/twvault || exit 1
tmux kill-session -t tw334tool 2>/dev/null
tmux new-session -d -s tw334tool -x 80 -y 25 \
  "export XDG_DATA_HOME=$S/xdg; $S/twvault tool $1 --mode 3.34b --log $S/tool.log; echo EXITED \$?; sleep 600"
