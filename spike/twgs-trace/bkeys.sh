#!/bin/bash
# Type keys into the twvault web page's terminal (playwright-cli session
# "tw"), pausing between them, then screenshot to OUT.
#   bkeys.sh OUT KEY...   (KEY: Enter, SP, or text typed as-is)
set -u
S=${SCRATCH:-/tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad}
out=$1; shift
cd "$S" || exit 1
playwright-cli -s=tw click ".xterm" >/dev/null 2>&1
for k in "$@"; do
  case "$k" in
    Enter) playwright-cli -s=tw press Enter >/dev/null 2>&1 ;;
    SP) playwright-cli -s=tw press Space >/dev/null 2>&1 ;;
    *) playwright-cli -s=tw type "$k" >/dev/null 2>&1 ;;
  esac
  sleep "${DELAY:-2}"
done
playwright-cli -s=tw screenshot --filename="$out" >/dev/null 2>&1
echo "$S/$out"
