#!/usr/bin/env bash
# Replay one rival's day locally with its decision log on, from a game
# fetch.sh fetched. SEQ is a rivals' save in timeline.tsv: the day is
# played on a scratch copy of the snapshot before it (SEQ-1), pinned to
# SEQ's night. Logs: <out>/replay/<seq>/<name>.{log,events}.
#
#   replay.sh <out-dir> <seq> "<rival name>" [turns]
#
# turns: what the rival had to spend (rolling games grant them just
# before play). Default: its turns left in SEQ plus the turns_per_day
# setting; for the exact figure, prod's log line "twmp: rival played
# ... turns=N" (dokku logs twkelvin) plus the turns left in SEQ.
set -euo pipefail
out=${1:?usage: replay.sh <out-dir> <seq> "<rival name>" [turns]}
out=$(realpath "$out")
seq=$((10#${2:?seq}))
name=${3:?rival name}
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
g=$out/game.json
preset=$(jq -r --arg n "$name" '.rivals[] | select(.name == $n) | .preset' "$g")
[ -n "$preset" ] || { echo "no rival '$name'; rivals: $(jq -r '[.rivals[].name] | join(", ")' "$g")" >&2; exit 1; }
seed=$(jq -r '.universe.rival_seed' "$g")
days=$(jq -r '.universe.victory.days // 0' "$g")
cloaks=$(jq -r '.universe.rival_cloaks' "$g")
endless=$(jq -r '.universe.victory.endless // false' "$g")
before=$out/full/$(printf %02d $((seq - 1)))
after=$out/full/$(printf %02d "$seq")
date=$(cat "$after/.tw-maintenance")
began=$(cat "$(ls -d "$out"/full/* | head -1)/.tw-maintenance")
bin=$out/.botdiag
(cd "$root/twmp" && go build -o "$bin" ./cmd/twmp-botdiag)
turns=${4:-}
if [ -z "$turns" ]; then
  left=$("$bin" state "$after" | awk -v n="$name" 'index($0, n) == 1 { for (i = 1; i <= NF; i++) if ($i ~ /^turns=/) { sub("turns=", "", $i); print $i } }')
  turns=$(( ${left:-0} + $(jq -r '.universe.settings.turns_per_day' "$g") ))
fi
slug=$(tr '[:upper:] ' '[:lower:]_' <<<"$name")
work=$out/replay/$seq/$slug.dir
rm -rf "$work"; mkdir -p "$(dirname "$work")"; cp -r "$before" "$work"
"$bin" replay -dir "$work" -out "$out/replay/$seq" -date "$date" -seed "$seed" -rival "$name:$preset" \
  -turns "$turns" -began "$began" -days "$days" -cloaks="$cloaks" -endless="$endless"
"$bin" state "$after" | grep -F "$name" | sed 's/^/prod:   /'
"$bin" state "$work" | grep -F "$name" | sed 's/^/replay: /'
echo "log: $out/replay/$seq/$slug.log"
