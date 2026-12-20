---
name: twmp-bot-review
description: Review how TW Kelvin (twmp) computer rivals (bots) played a real game on production: fetch the game's snapshots, see each trader's state day by day, and replay any rival's day locally with its decision log on. Use when asked why the bots/rivals played badly or oddly in a game, what a rival did on a day, or to check a rival fix against a real game.
---

# Review a game's rivals

Rivals don't record their sessions, and production logs only their
one-line summary (`twmp: rival played ... turns= stopped=`). But each
rival's day ends in a snapshot, and rivals are deterministic: playing
the day again from the snapshot before it, with the game's seed, gives
the same day (or very nearly), now with the decision log
(`Logf`) and the event stream. Everything here reads production only.

The tools are referee tools: they read every trader's records. Their
output is for the developer, never for players or rivals (CLAUDE.md's
fog of war).

## 1. Fetch the game

```bash
.claude/skills/twmp-bot-review/fetch.sh "Race to the Galaxy"   # name or universe id
```

Writes `dist/botreview/<id>/` (gitignored):

* `game.json`: universe row (seed, victory, settings, mods), rivals and
  presets, the player's recordings, turn log and daily public scores.
* `timeline.tsv`: each snapshot seq, whose save it is (`player` if it
  has a recording, else `rivals`) and the night it was played on.
* `full/NN/`: each snapshot rebuilt into a whole game directory.
* `state.txt`: per snapshot, each trader's sector, turns, fighters,
  shields, holds, credits, experience, alignment, deaths, deployed
  fighters and planets (`twmp-botdiag state`).

Read `state.txt` first: it shows at a glance who ended days in which
sector, with what aboard, and who killed whom (`killedBy`, `blown`).

## 2. Replay a rival's day

```bash
.claude/skills/twmp-bot-review/replay.sh dist/botreview/<id> 14 "Juno Ashby" [turns]
```

`14` is a `rivals` seq from `timeline.tsv`: the day is played on a
copy of `full/13`, pinned to seq 14's night. It prints prod's result
and the replay's side by side; if they differ a lot, fix `turns`.
Rolling games grant turns just before play, so the default (turns left
in seq 14 + `turns_per_day`) is a guess; the exact figure is prod's
`turns=` plus the turns left, from:

```bash
ssh dokku@apps.twdata.org logs twkelvin -n 5000 | grep 'rival played' | grep <universe-id>
```

The replay uses the preset only, not dial overrides
(`universe_rivals.boldness` etc.); pass them through
`twmp/cmd/twmp-botdiag` if a game sets any. Several rivals can replay
in parallel (each gets its own copy).

Output in `replay/<seq>/`: `<name>.log` (decisions) and
`<name>.events` (the event stream it saw).

## 3. Read the log

The first lines say why the day went as it did:

* `ambition ...` / `focus ...`: what it chose to chase and the scores
  behind the choice.
* `day over: ... turns by goal map[...]`: where the turns went (e.g.
  colonize 273 of 648).
* `REPORT`: the day's numbers (credits, holds, fighters, bank, planets).

Useful greps:

```bash
L=dist/botreview/<id>/replay/14/juno_ashby.log
grep -E 'park|guard' $L                 # where and how it slept
grep -E 'shop|armour|outfit|shipyard' $L # what it bought
grep -E 'estate|genesis|citadel' $L     # planet work
grep -vE 'trade: dock|colonize:|haul:' $L | less   # everything but the routine
```

Then find the code from the log's prefix: `park:` is
`twmp/internal/rivals/internal/goals/park.go`, `shop:` is `holds.go`,
and so on; tunables are in `twmp/internal/rivals/knobs/knobs.go`.
Design notes: `twmp/docs/bots.md`, `bot-architecture.md`,
`bot-playbook.md`.

## Testing a fix

Rebuild and replay the same seq: `replay.sh` rebuilds `twmp-botdiag`
from the working tree each run, so the old and new logs compare
directly. Keep the old log first (`cp` it aside).
