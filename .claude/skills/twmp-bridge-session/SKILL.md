---
name: twmp-bridge-session
description: Read back a TW Kelvin (twmp) Bridge voice session from the local debug log as a compact timeline. Use when a player says Bridge (the voice computer) did the wrong thing, misheard, wouldn't do something, or asks you to "look at my transcript/logs/session", before reading any code.
---

# Read a Bridge session

Don't grep the raw log or go hunting through code first. One command
turns `twmp/twmp-data/debug.log` (written by `make -C twmp serve-debug`)
into a timeline, one turn per utterance:

```bash
go run ./twmp/cmd/twmp bridge-log --since 30m        # from the repo root
go run ./twmp/cmd/twmp bridge-log --since 00:40 --last 20 --grep holds
```

Flags: `--since 30m|HH:MM`, `--last N` turns, `--user <id prefix>`,
`--grep text`, `--source` (script source), `--full` (no truncation),
`--verbose` (every browser event: mode changes, hear requests),
`--file path`. If it says there are no turns, the server wasn't run
with `serve-debug`; ask the player to reproduce under it.

Each turn:

```
01:10:16  SAID "encage" (planning) → APPROVE say="Engaging the plan." · why
          PLAN:   the plan Bridge had when it heard this (when changed)
          SCRIPT: what the script writer says it wrote
          RAN:    what the page sent the helper (draft:run, ask "...")
          RESULT: the helper's note (kind: done/failed/stopped)
          ANSWER: "question" → answer
          ERR:    warnings and errors
```

## Where it usually goes wrong

Read the timeline and name the first wrong step, then go to its code:

* **Classification**: wrong KIND or mode in the SAID line (an order heard
  as IGNORE, a fresh order taken as CHANGE of the old plan, a misheard word
  as APPROVE). The `why` says what it thought. Code: `twmp/internal/bridge/`.
* **Script written vs intended**: the RAN `ask "..."` is what Bridge asked
  for; SCRIPT is what got written. Re-run with `--source` to see whether the
  script does what the ask says. Code: `twmp/internal/scriptai/`.
* **Helper state**: RESULT `[ready]` or a prompt still waiting means the
  helper wanted input Bridge never gave; a `draft:run` with no RESULT means
  it never finished. Code: `twmp/internal/assist/`, `internal/web/play_assist.go`.
* **Errand results**: RESULT notes like "port refused 2 actions" come from
  the errand/API layer (`twmp/internal/assist/`), not Bridge: the script
  called the right thing and the game said no, or the API did the wrong
  action (e.g. trading at a port instead of landing on StarDock).
* **Answers**: an ANSWER that's wrong or `(deferred to the planner)` when it
  shouldn't be. Code: `twmp/internal/bridge/answer.go`.
