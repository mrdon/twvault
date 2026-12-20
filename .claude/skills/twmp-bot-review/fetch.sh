#!/usr/bin/env bash
# Fetch a TW Kelvin game from production for a look at its rivals:
# the universe row, rivals and recordings (game.json), every snapshot,
# each snapshot rebuilt into a whole game directory (full/NN), and each
# trader's state per snapshot (state.txt). Read-only on production.
#
#   fetch.sh "<game name or universe id>" [out-dir]   # default dist/botreview/<id>
set -euo pipefail
game=${1:?usage: fetch.sh "<game name or universe id>" [out-dir]}
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
ssh_=(ssh -o BatchMode=yes dokku@apps.twdata.org)
# sql prints a query's rows, bare (one JSON value per row here).
sql() {
  printf '\\pset format unaligned\n\\pset tuples_only on\n%s;\n' "$1" |
    "${ssh_[@]}" postgres:connect twkelvin-db | grep -v '^\(Output format\|Tuples only\)'
}

q=${game//\'/\'\'}
id=$(sql "select id from universes where id::text = '$q' or lower(name) = lower('$q') order by created_at desc limit 1")
[ -n "$id" ] || { echo "no game named or with id '$game'" >&2; exit 1; }
out=${2:-$root/dist/botreview/$id}
mkdir -p "$out"; out=$(realpath "$out")
mkdir -p "$out/blobs"
echo "game $id -> $out"

sql "select json_build_object(
  'universe', (select row_to_json(u) from (select id, name, preset, turn_mode, bank_days, grant_hours, rival_seed,
     rival_cloaks, victory, settings, mods, fixes, days_played, last_day, created_at, ends_at, ended_at
     from universes where id = '$id') u),
  'rivals', (select coalesce(json_agg(r order by slot), '[]') from (select slot, name, preset, boldness, forgiveness,
     loyalty, chattiness, last_run_at, last_error from universe_rivals where universe_id = '$id') r),
  'recordings', (select coalesce(json_agg(t order by snapshot_seq), '[]') from (select snapshot_seq, started_at, duration_ms
     from turn_recordings where universe_id = '$id') t),
  'turns', (select coalesce(json_agg(l order by started_at), '[]') from (select started_at, ended_at, turns_used
     from universe_turn_log where universe_id = '$id') l),
  'scores', (select coalesce(json_agg(s order by day), '[]') from (select day, game_date, seq, scores
     from game_scores where universe_id = '$id') s))" | jq . > "$out/game.json"

# One tar stream: snapshots and screens (recordings are big; fetch one
# by hand if a player session needs replaying).
dir=/data/blobs/universes/$id
files=$("${ssh_[@]}" enter twkelvin web ls "$dir" | grep -E '^(initial|snap-[0-9]+)\.zip$|\.screen\.gz$' | tr '\n' ' ')
"${ssh_[@]}" enter twkelvin web tar -C "$dir" -cf - $files | tar -C "$out/blobs" -xf -

# Snapshots with a manifest hold only what differs from their base
# install (docs/server.md); older ones are whole directories.
for z in "$out"/blobs/snap-*.zip; do
  n=$(basename "$z" .zip); n=${n#snap-}; n=$((10#$n)); nn=$(printf %02d "$n")
  d=$out/full/$nn; rm -rf "$d"; mkdir -p "$d"
  base=$(unzip -p "$z" twmp-state.json 2>/dev/null | jq -r '.base // empty' || true)
  if [ -n "$base" ]; then
    b=$out/blobs/base-$base.zip
    [ -s "$b" ] || "${ssh_[@]}" enter twkelvin web cat "/data/blobs/bases/$base.zip" > "$b"
    unzip -qo "$b" -d "$d"
  fi
  unzip -qo "$z" -d "$d"
done

# Which save is whose: a seq with a recording is the player's call,
# the others are rivals' days (or catch-up).
players=$(jq -r '[.recordings[].snapshot_seq] | map(tostring) | join(" ")' "$out/game.json")
{
  printf 'seq\tby\tnight-run\n'
  for d in "$out"/full/*; do
    n=$((10#$(basename "$d"))); by=rivals
    [[ " $players " == *" $n "* ]] && by=player
    printf '%s\t%s\t%s\n' "$(basename "$d")" "$by" "$(cat "$d/.tw-maintenance" 2>/dev/null)"
  done
} > "$out/timeline.tsv"

(cd "$root/twmp" && go run ./cmd/twmp-botdiag state "$out"/full/*) > "$out/state.txt"
column -t "$out/timeline.tsv"
echo "wrote $out/{game.json,timeline.tsv,state.txt} and full/NN"
