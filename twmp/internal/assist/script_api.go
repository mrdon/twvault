package assist

import "strings"

// ScriptAPI documents what a script can use. It is the scripts page's
// help and all the model is told of the API when it writes one, so it
// must stay true to script_builtins.go. The game actions' section comes
// from their table (script_actions.go).
var ScriptAPI = func() string {
	before, after, _ := strings.Cut(scriptAPI, "\nErrands (")
	return before + gameActionsDoc() + "\nErrands (" + after
}()

const scriptAPI = `TW Kelvin helper scripts (TradeWars 2002 v1.03d)

A script is Starlark (a small Python dialect: def, if, for, while,
lists, dicts, % formatting; no imports, classes, try/except, recursion
or top-level loops). It runs as the player's helper errand: every
action costs the player's turns as typing it would, moves go one warp
at a time around known hazards, and it stops on what meta's "stop_on"
names, when the turn reserve the player chose is reached, or when the
player presses Esc (the next call raises and the script ends).

A script has a top-level meta dict and a main function:

    meta = {
        "name": "Sell and return",          # required, up to 40 characters
        "description": "What it does.",
        "when": "at_port",                  # at_command (default), at_port,
                                            # at_stardock, on_planet
        "sectors": [],                      # optional: only in these sectors
        "stop_on": {"damage": True, "turns": 100,   # optional; these are the defaults.
                    "density": True, "anomaly": True},  # A fighting script sets "damage": False
        "asks": [                           # optional questions, up to 6
            {"id": "home", "prompt": "Home sector", "default": 1},
            {"id": "mode", "prompt": "Mode", "default": "fast", "choices": ["fast", "slow"]},
        ],
    }

    def main(answers):
        trade(sell = ["fuel_ore", "organics", "equipment"])
        r = goto(answers["home"])
        return "Home: " + r.note             # a returned string is the ending note

stop_on: "damage" the ship hurt; "turns" this many spent by the run (0:
no limit); "density" a scan shows density nothing known explains;
"anomaly" a scan shows an anomaly or nav hazard. Any key left out keeps
its default.

"when" says where the script can start; the helper never travels to make
it so. at_port: the command prompt in a sector with a trading port.
on_planet: landed on one of the player's own planets (the planet prompt).
An ask whose default is a whole number gives main a number; else a string.
The player's last answer becomes an ask's next default, except for
"remember": False, and for "kind": "sector" (a number, never remembered:
use it for a destination).

An ask with "kind": "planet" picks one of the player's own planets
(their corporation's count too), nearest first; main gets that
planet's record as planets() gives it, fresh when the script starts,
not text. "citadel": n offers only planets with a citadel of level n
or more; "optional": True adds "None" (main gets None). It takes no
"default" or "choices": the last pick is the next default while that
planet is still known, else the nearest. With no planet to offer the
script doesn't run: the player must land on one first.

    {"id": "home", "prompt": "Planet", "kind": "planet", "citadel": 1}

Products are "fuel_ore", "organics", "equipment".

Queries (no turns; only what the player has seen):
  here() -> int                 the ship's sector
  turns() -> int                turns left (-1 unknown)
  credits() -> int
  holds() -> .total .empty .fuel_ore .organics .equipment .colonists (None if unknown)
  experience() -> int or None   the trader's experience, as last shown
  alignment() -> int or None    the trader's alignment, as last shown
  fighters() -> int or None     fighters on the ship, as last shown
  shields() -> int or None      shields on the ship, as last shown
  ship() -> .type ("Merchant Cruiser"...) .fighters_per_attack (None if
               not shown yet)
  stardock() -> int or None     the StarDock's sector, if known
  probes() -> int               ether probes aboard
  gear() -> .genesis_torpedoes .atomic_detonators .ether_probes .mines
               .beacons .corbomite .cloaks .mine_disruptors .scanner
               .psychic_probe .planet_scanner, as the ship's info last
               showed it (genesis, destroy_planet and buy look again);
               None if never shown: call info()
  prompt() -> str               "command", "planet", ...
  scanner() -> "density", "holo", "" (none) or None (not known yet)
  sector(n) -> .number .seen (visited) .warps [int] .hops (from here, or None)
               .port (None or .name .class .trade like "BSS": buys/sells
               fuel ore, organics, equipment; .stock .fuel_ore .organics
               .equipment, each None if never shown, else .amount
               .percent as last shown, less trades since, regrown daily;
               .busted: it caught the player stealing or robbing)
               .planets [names] .stardock .fedspace (policed: 1-10, the
               StarDock's, or shown as The Federation)
               .fighters .mines (None, or .count .owner .mode: deployed
               there as the sector display last showed them; owner
               "yours", a trader or a corp)
               .traders [.name .kind .ship_type .fighters]: other ships
               as the latest display or holo scan showed them there
               (kind "" a player, "ferrengi", "alien", "federal";
               fighters None if not shown); a ship the game said left
               the ship's sector, or that the player destroyed, is gone
               .hazard (the helper keeps out of it)
               .suspect (None, or why its density is more than its
               known port and planets explain, from a density scan)
               .density (None, or its density as the latest density
               scan read it)
  pairs(include_unsure=False) -> [.buy .sell .product .back .unsure .hops .low]
               adjacent known ports where one sells what the other buys;
               .low is "" or why pair() would refuse it now (a port's
               product under a load or under the player's "Stop at" %)
  ssm_pairs() -> [.a .b] the SSM pairs report's pairs (ports a warp apart
               both ways that both buy equipment) sell-steal-move may
               work: neither busted, in FedSpace or a hazard; nearest
               first, .a the nearer port
  path_to(n, through_suspects=False) -> [sectors from here to n] or None
               (known warps, around hazards; through_suspects: through
               sectors only a density scan doubts, never known hazards;
               a list of sectors: only through those)
  nearest_unexplored() -> int or None
  planets() -> [the player's own planets, nearest first]: each .name
               .number (0 for one made today and not landed on since)
               .sector .class ("M"...) .citadel (level) .building (the
               level under construction, 0 none) .build_days .colonists
               .daily .amounts, each {product: n}: colonists working on
               it in thousands as its display shows them (a hold carries
               one), daily production, the amount on it; .fighters
               .treasury .military .atmos .sect_lvl .shields (citadel
               defences, 0 if never shown) .seen (the game date it was
               last displayed) .age (days since) .hops (from here, None
               if no known route) .here (in this sector) .robbed (None,
               or the date its display showed its treasury emptied by
               someone else) .corp (its corporation's) .key (names it,
               for comparing two). Products, treasury and a build are
               projected from that display to today (production a day,
               4% interest a night); the rest stands as last shown. Only
               planets the helper saw the player land on or make: land on
               one to add or refresh it. land(planet=p.number) lands on
               exactly it (land(name=p.name) when .number is 0).
  landed() -> None, or the player's planet the ship is on, as planets()
               gives it

Actions (each waits for the game; returns .ok .action .reason .error
.sector .planet .path .trades [.product .side .quantity .price]
.moved [.product .side .count .group] .bought [.item .count .price]
.combat .left .destroyed .stolen; check .ok. .combat: None, or the attack's
report .who .sent .lost .left .killed .enemy_left (None when the game
didn't say); .left: who left the sector meanwhile (a ship that
survives an attack warps to a neighbouring sector; the game doesn't say
which: density-scan before the attack and again after, and the one
neighbour whose .density rose is where it went; a holo scan (1 turn)
shows it too); .destroyed: whose ships you destroyed; .stolen: the
holds a steal took):
  move(n)              one warp toward n along the game's course (plotted
                       first, no turns); call again until here() == n. Not
                       ok, reason "hazard", when the course runs through a
                       sector the helper keeps out of (.error names it);
                       "no_route" when the game has no course.
                       move(n, through_suspects=True) flies into and
                       through sectors only a density scan doubts, never
                       known hazards; through_suspects=[a, b] only those
                       (say a colonist run's ends, whose density you know)
  trade(buy=None, sell=None, haggle=None)
                       dock at the port here and trade; buy/sell: a product,
                       a list of products (as many as possible), or a dict
                       {product: count or "max"/"all"}; haggle: "best"
                       (EP's exact), "good" (stepwise), "quick", "auto",
                       "hard", "none" (default: the player's setting)
  scan(kind="density") long range scan, "density" (free) or "holo" (1 turn)
  plot(to)             the computer's course to a sector (no turns), .path;
                       not ok, reason "hazard", when it runs through a
                       hazard (.error names it; not a suspect: check
                       sector(n).suspect)
  probe(n)             send an ether probe to sector n (no turns)
  land(planet=None, name=None)   land on a planet in this sector
  planet(take=None, leave=None)  on a planet: {good: count or "max"/"all"},
                       goods fuel_ore, organics, equipment, fighters,
                       colonists; colonists left on a planet go by
                       production: {"colonists": {"organics": "all"}}
  liftoff()            leave the planet
  info()               look at the ship's info (no turns): refreshes gear()
  buy(items)           at a class 0 port or the StarDock's Hardware Emporium
                       (dock there first: move to the StarDock's sector):
                       {item: count or "max"}; items "holds", "fighters",
                       "shields", "genesis_torpedoes", "atomic_detonators",
                       "ether_probes", "mines", "beacons", "corbomite",
                       "cloaks", "mine_disruptors", "photon_missiles";
                       one each of "density_scanner", "holo_scanner",
                       "planet_scanner", "psychic_probe", "transwarp" (an
                       Imperial StarShip's only); .bought lists them
  genesis(name)        launch a Genesis torpedo here, making a planet of
                       that name (unique in the sector, up to 39 characters)
  destroy_planet()     landed on a planet, blow it up with an Atomic
                       Detonator (planet busting: genesis, land(name=...),
                       destroy_planet())

Errands (run the helper's own errand to its end, as its menu item does;
return .ok .kind ("done", "stopped", "failed") .note .reason; returning
that result from main ends the script the same way. A failed errand is
an ordinary result, not an error: the script decides what to do next):
  explore(n=5, blind=False)   the nearest unexplored sectors, n of them;
                              fails "Nothing unexplored in reach" when none
                              is left that it may reach safely
  goto(n)                     fly the game's course to n a warp at a time;
                              refuses a course through a hazard
  pair(a, b, rounds=30, stop_at=None)
                              pair-trade two known adjacent ports, until
                              rounds are done or a port runs low. Refused
                              at once (ok False, kind "failed", reason
                              "low", note "Not started: ...") if a port's
                              product is already low: check pairs()' .low
                              first. Running low part way ends it ok True,
                              reason "low"; every round done: reason "".
                              stop_at: the "Stop at" % (default the
                              player's, 30)
  trade_here(buy=None)        sell what the port here buys, then buy a load
                              (buy: a product, or "nothing"; default the
                              dearest)
  trade_to(sector)            trade here, then at the pair's other port
  colonize(sector, planet, name="", trips=None, work_on=None)
                              ferry colonists from Terra to your planet
  send_probes(n=1, to=None)   launch ether probes, to a sector or unexplored

Control:
  status(text)         show progress to the player
  stop(note="Stopped.", kind="done")
                       end the script now, with a note; kind "stopped" or
                       "failed" says it didn't finish

A script can do anything the player can: the player chose to run it.
The helper's own menu items are scripts written with this API too
(Smart move in full); any of them can be read under Reports › Scripts.
Limits: 500 actions and about 2 million Starlark steps per run; no clock
or randomness. A script does what the player asked and no more:
it doesn't choose strategy for them.
`
