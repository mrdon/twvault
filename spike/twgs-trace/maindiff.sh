#!/bin/bash
# List files in the main checkout whose content differs from the main
# branch (uncommitted work there), comparing read-only; also new files.
#   maindiff.sh [CHECKOUT]
set -u
co=${1:-/home/mrdon/dev/twvault}
for f in $(git ls-tree -r --name-only main); do
  if [ -f "$co/$f" ] && ! git show "main:$f" | cmp -s - "$co/$f"; then
    echo "modified $f"
  fi
done
find "$co" -path "$co/.git" -prune -o -path "$co/.claude" -prune -o -path "$co/bin" -prune -o -type f -print |
  sed "s|^$co/||" | sort > /tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad/co_files
git ls-tree -r --name-only main | sort > /tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad/main_files
comm -23 /tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad/co_files \
  /tmp/claude-1000/-home-mrdon-dev-twvault/315c00e2-4cd8-44a6-a472-29357f5ea037/scratchpad/main_files | sed 's/^/new /' | head -40
