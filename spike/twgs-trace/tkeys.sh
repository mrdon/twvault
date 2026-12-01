#!/bin/bash
# Send keys to a tmux session one at a time with a pause, then show the screen.
#   tkeys.sh SESSION KEY... (a KEY of "Enter" sends Enter; "SP" sends a space)
set -u
s=$1; shift
for k in "$@"; do
  case "$k" in
    SP) tmux send-keys -t "$s" " " ;;
    Enter) tmux send-keys -t "$s" Enter ;;
    *) tmux send-keys -t "$s" -l "$k" ;;
  esac
  sleep "${DELAY:-2}"
done
tmux capture-pane -p -t "$s" | grep -v '^\s*$' | tail -"${LINES_SHOWN:-14}"
