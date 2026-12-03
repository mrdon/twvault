# Design direction: clever, not fast

This note records the direction agreed in December 2026: twmp games are
short, casual and won by using turns well, more like chess than like a
real-time game that rewards fast hands. It builds on `vision.md` (the
product) and the research in `player-research.md` and `rivals-and-fun.md`.

The evidence comes from a full archive of the classictw.com forums
(2001–2026, about 97,000 posts) and its analyses, kept outside this repo
in `~/dev/classictw/summaries/`. The most relevant are
`analysis-what-made-tradewars-fun.md`, `analysis-scripters-vs-casual.md`,
`analysis-what-killed-tradewars.md` and `eras-gameplay.md`. Quotes below
were checked against the original posts.

## The direction

* **Short games.** A game lasts days, not months. It has a start date and
  an end date, so nobody is locked out by joining late and nobody loses
  months of work while asleep.
* **Turns are the scarce resource.** Small daily budgets make every warp,
  trade and haggle a decision. Winning means using turns better, not
  being online more or reacting faster.
* **Clever beats fast.** Play rewards planning, deduction and efficiency.
  Speed, reflexes and hours played don't decide games.
* **Casual-friendly frame, deep game.** Easy to start and to fit around a
  life, with real depth for players who want to master it.

## Why

* **The developer agreed.** John Pritchett: "the key is fewer turns, not
  faster moves" (2010). Also: "TW was more fun for more people when it
  was 'one at a time'" (2011).
* **Players loved the thinking.** A veteran wrote: "I love that this is a
  'thinking' game… the most turn efficient method." About scripted play:
  "Like reading a good book, it unfolds over time. Not a Nascar race."
  Solving the game ran through what players said they loved.
* **Speed and commitment drove the decline.** Reactive scripts, scripts
  that attacked while their owners were away, and the need to be online
  24/7 were the most resented things in 25 years of posts. The
  scripters-vs-casual analysis found the long, persistent game design was
  the root problem and scripting made it worse.
* **Short formats lasted longest.** From 2005 on, scheduled events
  (drafts, tournaments, and chess-style formats such as Dupe Chess and TW
  Chess) outlasted open-ended games. "If you miss the first day, you are
  dead" was a standing complaint about long games.

## What it means for the design

* **One at a time already removes speed.** Nobody else is online during
  your turn, so there is nothing to react to faster. Automations become
  convenience rather than an edge, because every move costs the same
  turns whether a human or a script makes it. Keep it that way.
* **Hidden information is the board.** Uncharted maps and hidden sector
  contents turn play into deduction: reading an opponent from where
  their fighters are. This argues for **uncharted universes by default**,
  which reverses the current "charted by default" decision in
  `player-research.md`. Exploring is also what returning veterans say
  they miss most.
* **Savepoints as puzzles.** Shared savepoints ("can you do better?")
  become the chess puzzle of twmp: "best net worth from this position in
  50 turns." Frame and surface them that way.
* **Score efficiency.** Alongside the winner, rank results by what turns
  bought, e.g. net worth per turn spent, so a clever short game beats a
  long grind.
* **Replays as annotated games.** Seeing how another player did it in
  fewer turns is how players improve, the way chess players study games.
  Make it easy to compare two replays from the same savepoint.
* **Variety keeps it unsolved.** Players hit a ceiling once they've
  learned the game ("once you're done learning, what is left?"). Rotating
  presets, edits and themed ship sets work like Chess960: memorised lines
  go stale while the rules stay the same.
* **Ship choice as a trade-off.** Ship stats, including turns per warp,
  live in `SHIPSTAT.DAT`, an ordinary data file (see
  `docs/tw103d-edits.md`). Tune turns per warp, holds and combat per class
  so that choosing a ship becomes a meaningful decision for a short game.
  Ship class names need an opt-in, length-preserving patch of the game
  programs; that is the one place twmp departs from the unmodified binary.

## Guardrails

* **Automations remove tedium; they never choose for you.** Pair trading,
  exploring and buying down a port are fine. Anything that picks the
  best move erodes the "clever" part.
* **No unlimited turns.** They turn the game back into a contest of hours
  played. Turn banks are fine, since they let busy players catch up.
* **Bots act only on their own turns** and never for an absent player.
* **Keep some suspense.** The overnight wait ("will my cloak hold?") was
  part of the thrill. Aim for games of a few days, not single sessions.

## Open questions

* What length and daily turn budget feel right? Test a few presets with
  real players.
* How to score efficiency without encouraging players to stop playing
  once ahead.
* Whether players use savepoint puzzles on their own, or only once they
  are shared by friends.
