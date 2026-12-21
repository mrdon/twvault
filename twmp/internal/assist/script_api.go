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
        "runs_from": ["planet"],            # optional: more prompts it can start
                                            # from, or "any" (see below)
        "sectors": [],                      # optional: only in these sectors
        "stop_on": {"damage": True, "turns": 100,   # optional; these are the defaults.
                    "density": False, "anomaly": True},  # A fighting script sets "damage": False
        "asks": [                           # optional questions, up to 6
            {"id": "home", "prompt": "Home sector", "kind": "sector", "remember": True},
            {"id": "mode", "prompt": "Mode", "default": "fast", "choices": ["fast", "slow"]},
        ],
    }

    def main(answers):
        trade(sell = ["fuel_ore", "organics", "equipment"])
        r = goto(answers["home"])
        return "Home: " + r.note             # a returned string is the ending note

stop_on: "damage" the ship hurt; "turns" this many spent by the run (0:
no limit); "density" a scan shows density nothing known explains
(likely someone's ship: off by default, as moves route around such
"suspect" sectors by themselves and the run goes on); "anomaly" a scan
shows an anomaly or nav hazard. Any key left out keeps its default.

"when" is the script's main prompt: where the menu lists it. The helper
never travels to make it so. at_port: the command prompt in a sector
with a trading port. on_planet: landed on one of the player's own
planets (the planet prompt).

"runs_from" lists other prompts the script can also start from:
"command", "planet", "citadel", "stardock", "computer", "corp", or "any"
for all of them. There it isn't listed but "More scripts..." offers it.
A script that has runs_from must adapt to where it starts: check
prompt() first, and call to_command() before actions that start at the
command prompt (move, trade, land, scan, plot, probe, buy, and the
errands). Use landed() to tell whether the ship is already on the
planet the script wants, and skip landing then:

    def main(answers):
        p = answers["home"]
        on = landed()
        if on == None or on.key != p.key:
            r = to_command()
            if not r.ok:
                stop("Can't get to the command prompt: " + (r.error or r.reason), kind = "failed")
            goto(p.sector)
            land(planet = p.number)
        planet(take = {"fuel_ore": "max"})

An action started at a prompt it doesn't start from isn't sent: it
returns not ok, reason "wrong_prompt"; an errand is refused the same way
(kind "failed"). Leave runs_from out when the script only makes sense
from its main prompt.

An ask whose default is a whole number gives main a number; else a string.
The player's last answer becomes an ask's next default, except for
"remember": False. "kind": "sector" asks for a sector number and isn't
remembered unless it says "remember": True: say it for a fixed place
the player reuses (home, a source or a base), leave it off for a
destination that is new each time.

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
               (moved by the StarDock's bounties as they land)
  underground_known() -> bool   the helper remembers the Underground's
               password for this game (underground_password() buys it)
  fighters() -> int or None     fighters on the ship, as last shown
  shields() -> int or None      shields on the ship, as last shown
  ship() -> .type ("Merchant Cruiser"...) .fighters_per_attack (None if
               not shown yet)
  gear_shop() -> int or None    the nearest sector where buy() sells
               holds, fighters and shields: a class 0 port (Sol is
               sector 1) or the StarDock; here counts; None if none known
  stardock() -> int or None     the StarDock's sector; not known yet, it
               first asks the game's info (V, no turns, at most once a
               session, from the command prompt), which names it if the
               sysop allows; None if still unknown
  probes() -> int               ether probes aboard
  gear() -> .genesis_torpedoes .atomic_detonators .ether_probes .mines
               .beacons .corbomite .cloaks .mine_disruptors .scanner
               .psychic_probe .planet_scanner, as the ship's info last
               showed it (genesis, destroy_planet and buy look again);
               None if never shown: call info()
  prompt() -> str               where the game waits: "command", "planet",
               "citadel", "stardock", "computer", "corp", "port_haggle"...
  scanner() -> "density", "holo", "" (none) or None (not known yet)
  sector(n) -> .number .seen (visited) .warps [int] .hops (from here, or None)
               .age (game days since last displayed up close, by holo
               or by probe; None if never; one last displayed before
               the helper kept days counts from when it began)
               .port (None or .name .kind (the port class: 0 sells
               holds, fighters, shields, like Sol in sector 1; 1-8
               trade; 9 the StarDock; "class" is reserved in Starlark,
               so read .kind) .shop (True at class 0 and the StarDock:
               buy() works there) .trade like "BSS": buys/sells
               fuel ore, organics, equipment, "" at class 0 and 9; .stock .fuel_ore .organics
               .equipment, each None if never shown, else .amount
               .percent as last shown, less trades since, regrown daily;
               .busted: it caught the player stealing or robbing;
               .last_steal: the player's last steal or rob was here)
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
  sell_steal_ports() -> [.sector .hops] ports Sell-steal may work: they
               buy equipment, reachable, none busted, in FedSpace or a
               hazard; nearest first
  last_steal() -> .sector (None if none known) .remembered .guarded: where
               the player last stole or robbed, whatever came of it.
               .remembered: the game has 2.0's last-steal memory, which
               busts a steal or rob there again before thieving anywhere
               else, until the call ends; .guarded: that holds now (the
               steal was this call)
  path_to(n, through_suspects=False) -> [sectors from here to n] or None
               (known warps, around hazards; through_suspects: through
               sectors only a density scan doubts, never known hazards;
               a list of sectors: only through those)
  nearest_unexplored() -> int or None
  known_map(near=None, max_hops=None) -> [.number .warps .seen .hops]
               every sector whose warps the player knows (the game's
               warp map gives the whole universe's: any player can plot
               them for no turns), nearest first; .seen as sector(n)'s
               (a sector known only from the map is unexplored, its port
               unknown); .hops from near (default here) over known warps
               around hazards, None if unreachable; max_hops drops
               sectors further or unreachable
  dead_ends() -> [.kind ("dead_end" or "bubble") .sector .entrance .sectors
               .size .hops] the dead ends and bubbles the player knows
               that a script can go to (reachable, out of FedSpace, no
               hazard), nearest first, then biggest. A bubble: sectors
               whose only connection to the rest of the universe (warps
               both ways, one-way included) is the one .entrance sector,
               every one with its warps fully known; a dead end: one
               sector, one warp out, no other warp in. A sector with an
               unexplored neighbour is never in one: explore, then ask
               again. .sector is the one to go to (a bubble's deepest);
               a sector a density scan suspects is never it: ask again
               after scanning. The only way to find these: never work
               them out from known_map()
  bubbles() -> dead_ends() with the bubbles only
  probe_plan(n, near=None, skip=None, weights=None, launches=None)
               -> .targets [.sector .path .shows .new .gain] .value
               .sectors .exact .near .launches: where to send n ether
               probes from near (default here) so that between them they
               show the most sectors worth seeing. Each target's .path is
               the game's own course (exact True: predicted from the
               warp map; False: from known warps only), .shows what that
               probe should display (none past a sector where others'
               fighters would destroy it, which no target risks; the
               destination is hidden when your own fighters sit just
               before it), .new those no earlier target shows, .gain
               their weight. Targets come best first: probe_plan(1) is
               the best next probe. skip: sectors worth nothing (ones
               already seen). weights: a dict over the defaults
               {"sector": 1, "unexplored": 3, "dead_end": 1, "port": 0,
               "sighting": 2, "fedspace": 0, "shown": 0, "stale": 1}: a
               sector is worth "sector", plus "unexplored" if never
               displayed nor scanned, "dead_end" if it has one warp out
               (and "stale" a day for a seen one, its .age up to 3 days:
               where traders park, worth more the longer unwatched),
               "port" if it has a known port, "sighting" if another
               trader was last seen there; FedSpace and the StarDock are worth
               "fedspace" instead, and a sector displayed this call (up
               close, holo or probe: no one else has moved since)
               "shown". launches=h: also .launches [.sector .hops .value
               .sectors], the sectors within h hops (known routes around
               hazards, nearest 60) ranked by what n probes would show
               from each
  last_probe() -> None, or .shows [the sectors the latest probe
               displayed, in order] .destroyed_in (None, or the sector
               it was destroyed entering)
  planets() -> [the player's own planets, nearest first]: each .name
               .number (0 for one made today and not landed on since)
               .sector .kind ("M"...) .citadel (level) .building (the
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
                       first, no turns); call again until here() == n.
                       When the course runs through a sector only a density
                       scan doubts, it goes round by a known route instead.
                       Not ok, reason "hazard", when n itself is one, or
                       the course runs through a sector the helper keeps
                       out of with no way round (.error names it);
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
  to_command()         back to the command prompt from wherever the game
                       waits: lifts off a planet, leaves a citadel, the
                       StarDock, the computer or a menu, spending no
                       turns, credits or cargo; at the command prompt
                       already it sends nothing (ok). At a fighter
                       encounter or a ship's hail it is not ok, reason
                       "blocked": attack, retreat, pay_toll or surrender
  info()               look at the ship's info (no turns): refreshes gear()
  buy(items)           at a class 0 port or the StarDock (gear_shop() is
                       the nearest, here counting): be in its sector,
                       buy docks and lands by itself. At the StarDock
                       "holds", "fighters", "shields" come from its
                       Shipyards, the rest from the Emporium: one buy()
                       for each:
                       {item: count or "max"}; items "holds", "fighters",
                       "shields", "genesis_torpedoes", "atomic_detonators",
                       "ether_probes", "mines", "beacons", "corbomite",
                       "cloaks", "mine_disruptors", "photon_missiles";
                       one each of "density_scanner", "holo_scanner",
                       "planet_scanner", "psychic_probe", "transwarp" (an
                       Imperial StarShip's only); .bought lists them.
                       One-of-a-kind gear the ship already has is left
                       out (it checks the ship's info first): with
                       nothing left it sends nothing, ok, .bought empty
  genesis(name)        launch a Genesis torpedo here, making a planet of
                       that name (unique in the sector, up to 39 characters);
                       the run's ending note says the planet was made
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
