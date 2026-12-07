---
name: twmp-feedback
description: Read and triage player feedback from TW Kelvin (twmp), the feedback box under the play page's terminal, on production (Dokku app twkelvin on apps.twdata.org) or a local dev server. Use when asked to check, read, triage, reproduce or fix player/tester feedback, or to mark feedback entries handled.
---

# Triage TW Kelvin feedback

Each entry is a player's words plus a snapshot of the moment: screen
text, the terminal as a PNG, viewport, page regions, the helper's View
and the server's recent helper events. The fields are described in
`twmp/docs/helper.md`, "Feedback for agents": read that table before
you dig into an entry; don't guess field meanings.

## Where to run the CLI

All commands are `twmp feedback ...`. Pick one prefix and use it for
every step below as `$FB`.

* **Production** (needs the Dokku ssh key; DATABASE_URL is already set in
  the app; the binary is `/usr/local/bin/twmp` in the image, on PATH):

  ```bash
  FB="ssh dokku@apps.twdata.org run twkelvin twmp feedback"
  ```

  Read-only steps are safe. `handle` writes to the production database:
  only run it once the fix is merged (or the user says so).
* **Local dev server**:

  ```bash
  FB="env DATABASE_URL=postgres://twmp:twmp@localhost:5491/twmp_try?sslmode=disable /home/mrdon/dev/twvault-helper/dist/devserver/twmp feedback"
  ```

  The CLI runs migrations on connect, so point it only at a database
  whose server runs the same or a newer build.

A browser view of the same data is `/admin/feedback` (admins only).

## Workflow

1. **List what's open:**

   ```bash
   $FB list --open        # or: list --open 50, list --handled, list
   ```

2. **Dump one entry** (keep it out of the repo's tracked files):

   ```bash
   mkdir -p dist/feedback && $FB show 12 > dist/feedback/12.json
   jq '{body, layout, skin, url: .state.url, viewport: .state.viewport, connected: .state.connected}' dist/feedback/12.json
   ```

3. **Extract the picture** and look at it (Read the PNG):

   ```bash
   jq -r '.state.picture' dist/feedback/12.json | sed 's|^data:image/png;base64,||' | base64 -d > dist/feedback/12.png
   ```

   An empty `picture` means it was too big or not the play page. The
   picture is the terminal only; layout problems outside it show in
   `.state.regions` (boxes in CSS pixels).

4. **Reproduce** on a local server (`make -C twmp serve` is on :8090) at the recorded viewport, DPR, layout
   and skin. Never against production.

   ```bash
   jq '{browser: {contextOptions: {viewport: {width: .state.viewport.w, height: .state.viewport.h}, deviceScaleFactor: .state.viewport.dpr}}}' \
     dist/feedback/12.json > dist/feedback/12-pw.json
   playwright-cli -s=fb12 open --config=dist/feedback/12-pw.json http://localhost:8090/signin
   ```

   Sign in (dev login), open the game's `/play`, and set the layout
   and skin the entry names (`layout`, `skin`; the page keeps them in
   localStorage, see helper.md). Get the game into the state the screen
   text shows, then screenshot and compare with the picture and regions.

5. **Find the code** from what the entry shows:
   * `.state.helper.view`: the helper's last View (`twmp/internal/assist/view.go`
     builds it); the item ids and labels in it lead to the errand or menu code.
   * `.state.server.events`: the last 100 helper records; `event` lines are
     the turn's event stream (`docs/events.md`), `input` lines what the page
     sent the helper.
   * `.state.regions`: which page part (`helper`, `port`, `playbar`, ...) is
     misplaced, and by how much; the layout's and skin's CSS/JS are named in
     helper.md's layout and skin sections.
   * `.state.screen.lines` and `.state.transcript`: what the game printed.

6. **Fix it**, with a test where the project has one for that code, and
   mark the entry handled once the fix is in:

   ```bash
   $FB handle 12          # reopen 12 to undo
   ```

   Entries handled over 30 days ago are pruned when new feedback arrives.
