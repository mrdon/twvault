# Bridge: a voice-first layout for Kelvin Helper (plan)

Status: plan. Prototype in `spike/voice-bridge/` (static mock-up and the
route scene, `scene-route.html`).

## What it is

A reimagining of the helper as a starship's bridge: the player speaks
goals, the computer writes a script, shows what the script will do as an
animated plan, and runs it on a spoken "engage". No typing and no
clicking. It is a new **layout** of Kelvin Helper, beside Classic and
HUD in the layout picker, so the player can switch back and forth; it
wears only the LCARS skin.

The existing helper stays as it is. Bridge is a new front end on
Kelvin's engine: it sends the same Inputs the HUD's buttons send.

## The loop

1. The player switches to Bridge: the session starts and the mic is
   live (a visible "listening" state; "mute" by voice or key).
2. "Explore a few sectors, trading as you go." Bridge hears it, decides
   it is addressed to the computer, and asks Kelvin for a script
   (the existing New script flow, `scriptai.Writer`).
3. The viewscreen shows the plan: plain steps and an animation of what
   the script will do, over what the player knows of the map.
4. "Make sure to scan first." A change to the plan: Kelvin's Change
   draft, same writer with the conversation so far. Back to 3.
5. "Engage." The draft runs (Run draft). The terminal moves to centre
   stage; the plan shrinks to a strip showing the step under way.
6. "Stop!" Kelvin's Stop: the errand ends once the action under way is
   done (one warp, one trade), not when the script would have ended.

## Addressing: no required wake word

Like Skydive, the session being on means it listens, and a model
decides what was meant for it:

* Each finished utterance goes to a small classifier (Haiku) with what
  is on screen (idle, a plan waiting, a run under way) and the View's
  items. It answers one of: quick order, plan, change, approve,
  question, ignore (see Quick orders and plans).
* "Computer, ..." is optional: it marks the utterance as addressed,
  which makes the classifier slow to ignore it. The classifier still
  decides what kind of order it is.
* "Stop" and "engage" are spotted in the browser, no model call. Stop
  fires on the first interim transcript that has it, wake word or not.
  Engage counts only while a plan waits for approval.
* What was ignored stays on screen, dimmed, so the player sees it was
  heard and why nothing happened. A wrong guess costs a draft, never an
  action: nothing runs without "engage" (quick orders below aside).

## Quick orders and plans

The same classifier says how big the order is, because most orders are
small and shouldn't wait seconds for a script:

* **Quick**: one thing Kelvin already has as an item: "move to sector
  123", "trade here", "haggle best", "attack trader Bob", "probe 655",
  "explore", "scan". The classifier answers with the item's ID and its
  answers, from the View it is given (only items the View offers, so it
  can't invent one), and Bridge sends that Input directly: no script, no
  writer, no preview. The viewscreen follows what happens as it happens
  (the ship moving, the fight's exchange) from the live events.
* **Plan**: more than one step, a loop or a condition ("explore a few
  sectors, trading as you go", "go back to StarDock and buy holds"):
  the script loop above, previewed and approved.
* **Question**: "what's at 317?", "how many turns do I have?": answered
  by Kelvin's existing answerer (`scriptai.Answerer`), spoken and shown;
  nothing runs.

A quick order runs at once, with "stop" live: the player named the
action, so it needs no approval, attacks included. It waits for
"engage" only when what would happen isn't what was said: an
ambiguous target (two Bobs), a target not here (attacking Bob means
flying to him first), or a surprise on the way (a hazard on the route,
far more turns than the player could expect). Then the computer says
what's different in one line and asks. When unsure whether something is
quick, treat it as a plan: a preview costs a few seconds, a wrong action
costs turns.

Speech to text: the browser's Web Speech API (continuous, interim
results) to start. It sends audio to Google in Chrome; say so where the
mic is switched on. A server-side model can replace it later behind the
same interface.

## Talking back

Simple to start: the screen carries the detail, the voice the moment.

* **Tones** (step 1): a few short sounds made in the browser with Web
  Audio, our own, not the show's: heard, working, plan ready, engaged,
  stopped, alert.
* **Speech** (step 2): the browser's speech synthesis, a few words at a
  time: "Four steps, 24 turns. Engage?", "Bob is two sectors away. Fly
  there and attack?", the short form of an answer, a run's result, an
  alert while the player watches the terminal. A neutral voice; never
  an imitation of a real person's.
* **It must not hear itself.** While it speaks, transcripts are dropped
  except stop phrases, and so is anything matching the line it is
  saying. When the player starts talking it falls silent and listens.
* "Computer, quiet" / "speak up" turns speech off and on; tones stay.

## Standing orders

What the player means by things, kept on their account and used every
time the computer interprets them. It learns when taught, never
silently: a wrong rule nobody saw would bend every plan after it.

* **Teach** is a classifier kind: "when I say pair, I mean two ports
  trading equipment and organics, or failing that, equipment and fuel
  ore" becomes a standing order (phrase, meaning, the player's words),
  read back in one line.
* **Clarify**: when an order leans on a word it can't place, the
  classifier asks ("What do you mean by a pair?") instead of guessing;
  the answer is offered as a standing order.
* A change to a plan that redefines something ("no, by pair I meant
  ...") is offered as one ("Remember that?"); saved only on a yes.
* Applied visibly: the hear endpoint gets the player's standing orders
  and returns the order expanded with them. The comm panel shows what
  was heard and what it was taken to mean (and that a standing order
  did it); the expanded words are what go to the script writer, so
  `internal/assist` stays as it is.
* Three kinds: **terms** ("pair"), **preferences** ("always scan before
  moving", "keep 20 turns in reserve": sent with every plan), and
  **shortcuts** ("run the loop" = one of the player's saved scripts: a
  quick order, no writer).
* Managed by voice: "what do you mean by pair?", "forget pair", "list
  standing orders"; a panel lists them with when each was last used.
* Storage: a new table (`bridge_orders`: user, kind, phrase, meaning,
  the player's words, created, last used), per account so they follow
  the player to every game; capped in number and length, since they
  ride along with every utterance.

Built so far, for one session only: preferences heard in passing. The
classifier returns `remember` with any kind when the player states a
lasting preference ("just avoid sectors with ships", "keep 20 turns");
`static/bridge-session.js` keeps up to 8 and sends them as `prefs` with
every utterance and after every new plan's goal for the script writer.
They're gone on reload; the table above is the next step.

## The screen

Three modes, animated into each other (elbows extend, panels slide, the
terminal grows from its corner on engage), never swapped:

* **Idle**: the viewscreen large (the sector map at rest), the terminal
  small, the comm panel with a few phrases that fit where the ship is.
* **Planning**: the comm panel shows the words as heard, then
  "plotting" while the model writes, then the plan: numbered plain
  steps, the cost (turns, credits), and what makes it stop. The
  viewscreen plays the plan.
* **Engaged**: the terminal, 80x24, centre stage; the plan as a strip
  with the live step; "stop" always live.

Show each fact once (the sector number in one place). Sentence case for
the plan, capitals for labels.

## Scenes

A scene is a pure function of time, `renderAt(t)`, in SVG (canvas only
for particles if it gets heavy), so it can be scrubbed, replayed, and
driven by the real run's progress. It renders a **scene document** in
three layers:

* **world**: the known sectors that matter (on the route, one jump off
  it, or what the plan reacted to): ports, hazards, StarDock, FedSpace,
  unexplored fog, the player's notes. From the same data as the HUD's
  sector map (`nearby`, `known_map`, `hazards`). Fog of war holds.
* **plan**: timed beats of what the script does: moves, docks, trades,
  scans, loops (folded: "x 40 rounds").
* **reasons**: why: sectors avoided and their hazard, where a stop rule
  might fire, a price set against known alternatives.

The engine is building blocks on a timeline (map, draw path, fly,
camera focus, hazard, pop, counters, red alert), so a new situation is
a short document, not new drawing code. The same document gives the
plain steps, so the words and the animation can't disagree. During the
run, live events (docs/events.md) advance the same scene.

## The dry run

The scene document comes from running the draft against a predicted
world, not from the model's account of it. Scripts are Starlark with no
clock, randomness or I/O, and every action goes through one channel, so:

* A stand-in for the game answers actions with predicted events, built
  from the notebook: moves exact (the warp map is player knowledge),
  trades estimated from the last port report (shown with "~"), unknowns
  (combat, what a scan shows) a "may stop here" beat.
* Past the explored map it goes on, illustrated: the ship enters the
  unexplored sector, and since its warps out are unknown, each further
  sector explored is a placeholder (no number, drawn as a grey "?").
  A script looking for a pair "finds" one after a few of them (two
  placeholders become ports) and trades it, so "explore until you find
  a pair and trade it" shows the search, the find and the trading, not
  one hop. A course back to a known sector is assumed to be the way in.
  Every beat out there is marked a guess; at most 12 placeholders.
* Queries are recorded too: `path_to` beside the game's own shortest
  path gives what was avoided, and the notebook says why.
* Loops run a few rounds and fold.
* Not a fork of the real emulator: that would be exact, but it would
  show what lies in sectors the player hasn't seen.

Play is one caller at a time, so nothing changes between the preview and
the player's "engage": the prediction stays good while they decide.

## Where the code goes

New:

* `internal/web/static/assist-bridge.js/.css`: the layout.
* `internal/web/static/bridge-voice.js`: listening, spotting, sending.
* `internal/web/static/bridge-scene*.js`: the scene engine and blocks.
* `internal/bridge/`: the classifier, the dry run, the scene document.

Touched, minimally:

* `static/assist-prefs.js` `LAYOUTS` and `users/helper_prefs.go`
  `HelperLayouts`: add "bridge".
* `templates/play.html`: load the Bridge files.
* `internal/assist`: one exported hook for the dry run (the script
  runner is internal today); nothing else.
* A route for the classifier, beside the existing script-writing ones
  (`internal/web/scripts.go`).

## Build order

1. **Shell**: the layout in the picker, its three modes and their
   transitions; always-on listening, the classifier, local stop and
   engage; quick orders become their item's Input, plans become New
   script, Change draft and Run draft, questions go to the answerer,
   and Stop is Stop; the tones. The plan shows as the model's reply.
   Done when a quick order, a whole plan loop (order, change, engage,
   stop) and a question all work by voice in a real game.
2. **Speech**: talk-back per Talking back, with the self-hearing
   guard and quiet/speak up. Done when a whole loop works on speakers
   without the computer hearing itself.
3. **Standing orders**: teach, clarify and the offer after a change;
   the table; the expanded order in the hear response and the comm
   panel; the panel and the voice commands. Done when "find a pair"
   plans what the player taught, and says so.
4. **Scenes**: the engine and blocks, fed by hand-written scene
   documents (the StarDock run, and "safely explore for a pair", which is
   mostly fog and risk). Done when both read clearly without the steps.
5. **Dry run**: `internal/bridge` runs the draft against the predicted
   world and writes the scene document and the steps; the live run
   drives the same scene. Done when a drafted script's preview matches
   what it then does, on a recorded session.

## Open questions

* Mobile is deferred for the whole product; Bridge is desktop and
  Chrome first (Web Speech).
* Cost: a classifier call per utterance while the mic is live. Fine for
  a beta; watch it.

## What the open-source clones teach

From reading the source of Freefall (walidboulanouar/freefall, the most
starred clone, Swift app over a Python brain) and Opensky
(saadkamal/opensky, Electron), December 2026:

* **Neither shows a plan before acting.** Both stream actions as the
  model produces them and only stop to ask before risky ones. Preview,
  change, engage is ours; keep the draft a real object that changes are
  applied to, not only chat history.
* **Addressing.** Freefall's app is push-to-talk; its continuous mode
  asks a fast model whether each chunk "is a request or instruction
  addressed to the computer assistant (as opposed to background talk,
  a phone call, or the user talking to someone else)", needs p >= 0.5
  on a final transcript and 0.7 on a partial, and fails closed. Opensky
  has no classifier: the mic is on while its bar is open, and it relies
  on policy instead. Ours: Freefall's question, failing closed, plus the
  order kinds above.
* **Stop.** Both match it locally as a *whole utterance* ("stop",
  "cancel", "never mind", "stop listening", with "ok/hey/please"
  stripped), so "stop at the next port" stays an order, and both act on
  it before any model call. Ours: the same list, matched on interim
  transcripts that are nothing but a stop phrase, plus Esc.
* **Cancel with an epoch.** Opensky bumps a counter on stop and every
  async step checks it, so a model reply that arrives late can't act.
  Bridge does the same for its own calls (classifier, writer, answerer)
  and sends Kelvin's Stop for the errand.
* **Approval words.** Opensky's spoken "Allow" counts only as the whole
  sentence, only after the question is shown, and silence means no.
  "Engage" follows the same rules, bound to the plan on screen. Opensky
  also wants a click for paying or deleting because "a video playing on
  your computer could say Allow too". Here the worst case is a TV line
  that the classifier takes for an order; quick orders run without
  approval, so watch for this in play, and mute is one word away.
* **Don't refuse while busy.** Freefall rejects new requests during a
  task. Bridge takes changes while a plan is shown; during a run it
  takes "stop" and questions, and queues nothing.
* **Hearing.** An energy gate on an adaptive noise floor (Freefall:
  open 12 dB over it, after 90 ms of speech; close after 500 ms of
  silence, which they found was the shortest that didn't cut words
  off; Opensky waits 1.2 s). Both transcribe early in the pause and
  throw it away if the speaker carries on, and end sooner when the words
  so far are a complete short command. Only relevant once we move off
  Web Speech, which does its own endpointing.
* **Motion.** Both drive animation from a few tokens: Freefall's
  springs and 120/180/240/400 ms, things flying along Bezier arcs
  (0.55-1.2 s by distance), an idle "breathe", a shake on error;
  Opensky's 200/400/700/1400 ms on `cubic-bezier(0.2, 0.8, 0.2, 1)`, a
  mic-level wave with fast attack and slow release. Both honour reduced
  motion. Bridge: the same token approach for its mode changes and
  scenes.
* **Talk-back** is off by default in Freefall and absent in Opensky
  outside realtime models; when on, a few words, cut off the moment the
  player speaks. The detail belongs on the viewscreen.

## Step 1 interfaces

Three pieces, built separately against these contracts. Shared wiring
(done): "bridge" in `assist-prefs.js` `LAYOUTS`, `assist.js` `LABELS`
and `users.HelperLayouts`; `play.html` loads `assist-bridge.css`,
`bridge-voice.js` and `assist-bridge.js`; `Permissions-Policy` allows
the microphone for this site.

### Voice: `static/bridge-voice.js`

`window.TwBridgeVoice`, a class with no DOM of its own:

    const v = new TwBridgeVoice({
      onState(state),        // "off" | "listening" | "muted" | "denied" | "unsupported"
      onLevel(level),        // 0..1 mic level, ~30/s, fast attack slow release
      onInterim(text),       // live partial transcript, for display
      onUtterance(text, {addressed}), // a finished utterance not taken below;
                             // addressed: it began with "computer" (stripped)
      onStop(),              // a stop phrase: fires on the first interim or
                             // final transcript that is only that phrase
      onEngage(),            // an engage phrase, only while engageArmed()
      engageArmed: () => bool,
    });
    v.start(); v.stop(); v.mute(on); v.state;

* Web Speech API, `continuous` and `interimResults`, restarted when the
  browser ends it, unless stopped or muted.
* Stop phrases (whole utterance, after stripping "ok", "hey",
  "please", "computer" and punctuation): stop, stop it, stop now,
  cancel, abort, belay that, never mind, halt, all stop. "stop at the
  next port" is not one: it goes to `onUtterance`.
* Engage phrases, the same way, only while `engageArmed()`: engage,
  make it so, approve, approved, do it, go, execute.
* "mute" / "unmute" / "stop listening" / "resume listening" are the
  voice's own: they change the state, nothing is sent on.
* The level comes from a separate `getUserMedia` stream through an
  `AnalyserNode` (Web Speech gives none).

### Hearing: `POST /account/bridge/hear`

The classifier, on the player's own Claude key (as scripts and
questions use it), with a fast model (Haiku class). JSON in and out,
with the site's usual CSRF protection for fetches.

Request:

    {"text": "attack trader bob",
     "addressed": false,
     "mode": "idle" | "planning" | "running" | "prompt",
     "plan": "the draft's plain summary, when planning",
     "items": [{"id": "...", "label": "...", "more": "...",
                "asks": [{"prompt": "...", "choices": ["..."], "default": "..."}]}],
     "answer": "an answer on screen, in any mode",
     "screen": ["the terminal's last lines, plain text"],
     "recent": ["what just happened, oldest first"],
     "prefs": ["the session's standing orders"]}

`items` is what the View offers now (the layout sends it). Mode
`prompt`: the helper isn't ready and nothing runs; the game itself asks
something (a pause, a login question). `screen` is up to 8 lines of the
80x25 terminal, trailing spaces trimmed (more are dropped, each cut to
100 characters); like item labels it is untrusted data. `recent` is
the last 12 lines of the session log (`static/bridge-session.js`):
orders heard and how they were read, plans drafted, how runs ended,
refusals. It lets "go anyway" after a refusal become a plan that
accepts the risk (a script's `move(n, through_suspects=...)`). A
`change` carries only what the player changed, so the script writer
keeps the rest of the draft; a change to a plan that failed before a
draft was written becomes a new plan of the old goal with the change.
An answer on screen is mode `idle` with `answer`: it waits for nothing,
so "engage" there runs the last plan again if its run stopped or failed,
or says nothing waits. "Ignore that and continue" after a stopped run is
a plan that repeats it with the override, like "go anyway".

Response:

    {"kind": "quick" | "plan" | "change" | "approve" | "question" | "keys" | "ignore",
     "run": "item id",          // quick only: one of the given items
     "answers": ["..."],        // quick only: one per ask, "" for the default
     "confirm": "one line",     // quick only, when what would happen isn't
                                // what was said (docs: Quick orders and plans)
     "keys": "y",               // keys: what to type into the game; plan in
                                // mode prompt: what backs out of it first
     "say": "a few words",      // optional, for the comm panel
     "remember": "one line",    // any kind: a standing order the player gave
     "why": "short reason"}     // always; shown for "ignore"

Fails closed: no key, a model error, a reply that doesn't parse, or
`keys` outside mode `prompt` (but for one of I, D or V, which only show
something, at the command prompt in idle or planning) or not 1-32
printable ASCII characters and "\r" gives `{"kind": "ignore", "why": ...}` with
status 200. A quick order whose answers leave off asks that have
defaults gets those defaults; one whose `run` isn't among the items or
whose answers still don't fit is not dropped but drafted as a `plan` of
the words. `addressed` raises the bar for "ignore", it doesn't skip
the call. In mode `prompt` an answer to the game is `keys`: "continue"
at a pause is "\r", yes or no is "y" or "n" (single-key prompts take no
Enter), a name or number line is the text and "\r". An order there
(not an answer to the prompt) is a `plan` with a `goal` and `keys` that
back out of the prompt (declining or aborting, never agreeing); a quick
order or a change becomes such a plan, and one without both is ignored.
The layout (`static/assist-bridge-prompt.js`) types the keys, waits up
to 6 s for the helper to be ready, pressing Enter at pauses, then runs
the plan, or says the game still asks something. Code: `internal/bridge` (prompt in `prompts/`, the call, the
parsing) and `internal/web/bridge.go` (the handler).

### Answering: `POST /account/bridge/answer`

The classifier only sorts: for `question` it says nothing. The layout
sends the question with the whole session log (up to 40 lines) and the
ship's state, `{"question", "log", "state"}`, and gets `{"answer"}` for
a question about this session (why a run stopped, why nothing
happened) or `{"defer": true}` for one about the game, which then goes
to Kelvin's own answerer (guides and notebook). Same key, limit and
CSRF rules as hearing; a problem is an answer saying so. Code:
`internal/bridge/answer.go` and `internal/web/bridge_answer.go`.

### Layout: `static/assist-bridge.js/.css`

`window.TwHelperLayouts.bridge`, per the layout interface in
`assist.js`; `static skins = ["lcars"]`, `static statusLine = false`.
It owns a `TwBridgeVoice` (started on mount, stopped on unmount) and:

* utterance -> `POST /account/bridge/hear` (aborted by stop) ->
  * quick: `h.run(item, answers)`; with `confirm`, show it and wait
    for engage.
  * plan: run item `ask` with the words; change: `draft:change`.
  * approve, or `onEngage`: `draft:run` (or the quick order waiting).
  * question: item `question` with the words.
  * ignore: a dimmed "ignored" line.
* `onStop`: `h.stop()`, and abort whatever request is in flight (an
  epoch: a late answer can't act).
* Modes idle, planning, engaged, animated between (motion tokens:
  180/400/700 ms on `cubic-bezier(0.2, 0.8, 0.2, 1)`; reduced motion
  respected). Engaged: the terminal centre stage, 80x24.
* The plan, while planning: the draft's report (`view.report`, its
  chat), the model's latest reply as the steps.

## Scene interfaces

How the server's dry run (Go) and the browser's scene engine
(`static/bridge-scene*.js`) meet. One document, two producers: the dry
run of a draft (a plan waiting for "engage") and, for a move order, the
course the move will take.

### Delivery

`View.scene` (assist.View, JSON `scene`, omitted when none): the scene
for what is on screen. Set when a draft is ready (and again after each
change), and when an errand that moves the ship starts (Go to, Smart
move: its course). Cleared with the draft, or when that errand ends.
Other layouts ignore it. A draft's scene is made once for the sector
the ship is in: made again if the ship moves while nothing runs, kept
while the draft itself runs (so the live run follows it). A move
errand's scene is the dry run of its own script (Go to, Smart move), so
it meets fog the same way; Smart move's scan before each warp is not
a beat, `unknown` says it.

### The document

```json
{
  "id": "a hash of the script and the world it was predicted on",
  "kind": "plan" | "move",
  "title": "Explore and trade",
  "here": 3,
  "world": {
    "sectors": [
      {"s": 3, "explored": true, "fed": true,
       "port": "BSS", "port_name": "Koenig",
       "stardock": false, "planets": 0,
       "hazard": "", "hazard_why": "",
       "fog": false},
      {"s": -1, "explored": false, "fog": true, "guess": true, "port": "???"}
    ],
    "warps": [[3, 4], [4, 5]]
  },
  "beats": [
    {"t": "move",    "path": [3, 4, 5], "turns": 2},
    {"t": "avoid",   "at": 112, "why": "mines (Bob's)", "instead": [87, 3]},
    {"t": "trade",   "at": 5, "label": "sell 20 Equipment ~4,200", "estimate": true},
    {"t": "buy",     "at": 1, "label": "density scanner, 2,000 cr"},
    {"t": "scan",    "at": 5, "label": "holo scan"},
    {"t": "explore", "at": 715, "label": "the map ends here; past it is a guess"},
    {"t": "move",    "path": [715, -1], "turns": 1, "guess": true},
    {"t": "find",    "at": -2, "path": [-1, -2], "label": "a trading pair (illustrative)", "guess": true},
    {"t": "risk",    "at": 655, "why": "stops if fighters"},
    {"t": "act",     "at": 5, "label": "land on Home"},
    {"t": "loop",    "from": 2, "to": 5, "times": 40, "label": "x 40 rounds"},
    {"t": "end",     "label": "Explored 10 sectors", "turns": 24, "kind": "done"}
  ],
  "steps": [{"text": "Fly to 5 (2 turns)", "beats": [0]}],
  "unknown": "what the dry run couldn't predict, in a line, or empty"
}
```

* `world` holds only known sectors that matter: on a path, one warp off
  it, or named by a beat. Fog of war: nothing the player hasn't seen;
  an unexplored sector is `"fog": true` with no contents (it may still
  say `fed`/`stardock`, rules everyone knows, and a `hazard` the player
  marked). Fields that are false or empty are left out; `s` and
  `explored` are always there. `hazard` is a word ("mines",
  "fighters", "avoided", "noted avoid", "others' fighters", "suspect"),
  `hazard_why` the helper's few words on it.
* A negative `s` is a placeholder past the explored map (`"guess":
  true`, always fog): no real sector, so it is shown as "?" and never
  by its number. A placeholder that is one of an illustrative pair's
  ports has `"port": "???"`.
* `warps` are the known warps between those sectors, each a -> b as
  `[a, b]`: a two-way warp is listed both ways.
* `beats` are in order; a loop beat folds the beats `from`..`to`
  (indexes) that repeat; it comes after them, and `times` counts the
  rounds in all (the first included). A last round cut short stays as
  plain beats after the loop. "x 200+ rounds": the dry run stopped at
  its cap while the loop went on. `estimate: true` marks a guess from
  an old port report ("~"); every trade is one.
* An `avoid` comes before the move that goes round it, with `instead`
  the way round; without `instead` the helper refused the course and
  the script went no further that way. `risk` says where the run may
  stop or what can't be foreseen (a fight, no known course). `act` is
  any other action (land, deploy, a probe), `at` where.
* `guess: true` on a beat marks it past the explored map: an
  illustration of the plan's shape (drawn grey and dashed, the tag
  "SEARCHING · ILLUSTRATIVE"), not a prediction. `find` is such a
  find: `path` the two placeholders that become the pair's ports. A
  run of guessed scans, moves and explores is one step ("Explore ~4
  unknown sectors past the map (illustrative)").
* `end` is the last beat: how the script ends (`label`, the helper's
  note; `kind` done, stopped or failed), or, when the dry run stopped
  early, "The rest can't be predicted" (or, at the action cap, "It
  goes on like this") with no `kind`. `turns` is the whole plan's.
* `steps` are the plain-words list Bridge shows beside the animation,
  each pointing at its beats, so the words and the picture agree.
* Coordinates are the browser's business: it lays the world out itself
  (rings out from `here` along `warps`), stable for the same document.

### Live

During a run the engine follows the real ship: `View.sector` (and
`nearby`) as each View arrives. The beat whose `at` (or path's last
sector) is reached is done; the ship flies the warp between the last
sector and the new one. A run that leaves the predicted path just
draws the new warp.
