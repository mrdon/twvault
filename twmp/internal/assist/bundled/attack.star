# The menu's Attack: attack a ship in this sector with the fighters
# its display (or a holo scan) showed it needs, round after round, and
# follow it a warp if it flees. Fighters needed is about its fighters x
# its ship's odds / yours (game facts; a ship type not in the table
# counts as 1). A ship that survives an attack warps next door, and the
# game doesn't say where. A density scan (free) just before each attack
# and another after it flees show where: the one neighbour whose
# density rose. When none or several rose, a holo scan (1 turn), with a
# holo scanner, looks for it; else it isn't followed. It never follows
# into a hazard, FedSpace or someone's fighters, and stops when your
# fighters or shields would fall below what you keep.
meta = {
    "name": "Attack",
    "description": "Attack a ship here with the fighters it needs; follow it if it flees.",
    "when": "at_command",
    # It fights: being hit is expected; and the ship it hunts makes a
    # neighbour's density more than its port and planets explain.
    "stop_on": {"damage": False, "density": False},
    "asks": [
        {"id": "target", "prompt": "Target", "default": "", "remember": False},
        {"id": "keep_fighters", "prompt": "Keep fighters", "default": 0},
        {"id": "keep_shields", "prompt": "Follow with shields of", "default": 0},
        {"id": "follows", "prompt": "Follow it", "default": 3},
    ],
}

# Odds in tenths, by what the ship type ends with.
ODDS = [
    ("Ferrengi Assault Trader", 10),
    ("Ferrengi BattleCruiser", 12),
    ("Ferrengi DreadNaught", 14),
    ("Merchant Cruiser", 10),
    ("Scout Marauder", 20),
    ("StarMaster", 14),
    ("Imperial StarShip", 15),
]

def odds(ship_type):
    for name, o in ODDS:
        if ship_type.endswith(name):
            return o
    return 10

def same(a, b):
    # A notice may name the trader with a title, or in another case.
    a, b = a.lower(), b.lower()
    return a == b or a.endswith(" " + b) or b.endswith(" " + a)

def named(who, names):
    for n in names:
        if same(n, who):
            return True
    return False

def find(who, n):
    for t in sector(n).traders:
        if same(t.name, who):
            return t
    return None

def need(theirs, their_type):
    # Their fighters x their odds / ours, and a tenth more to be sure.
    n = (theirs * odds(their_type) + odds(ship().type) - 1) // odds(ship().type)
    return n + n // 10 + 1

def look():
    # The neighbours by a density scan (free): {sector: (density,
    # hazard, suspect)}, or None with no scanner.
    if scanner() == "":
        return None
    if not scan().ok:
        return None
    out = {}
    for w in sector(here()).warps:
        s = sector(w)
        if s.density != None:
            out[w] = (s.density, s.hazard, s.suspect)
    return out

def where_fled(who, before):
    # Where the ship went, how it was found, or why not. The one
    # neighbour whose density rose since just before the attack; when
    # none or several did, a holo scan (1 turn) shows it.
    why = "you have no long range scanner to see where"
    if before != None:
        now = look()
        if now != None:
            rose = [w for w in before if w in now and now[w][0] > before[w][0]]
            if len(rose) == 1:
                return rose[0], "density", ""
            changed = "no sector changed"
            if len(rose) > 1:
                changed = "%d sectors changed" % len(rose)
            why = "can't tell where it went (%s)" % changed
    if scanner() != "holo":
        return None, "", why
    if not scan("holo").ok:
        return None, "", "the holo scan failed"
    for w in sector(here()).warps:
        if find(who, w) != None:
            return w, "holo", ""
    return None, "", "the holo scan doesn't show it next door"

def unsafe(n, before):
    # Found by density, the sector is judged as it was before the
    # ship's own mass made it a suspect: one already suspect may hold
    # fighters or mines.
    s = sector(n)
    hazard = s.hazard
    if before != None:
        if before[2] != None:
            return "its density was unexplained before"
        hazard = before[1]
    if hazard:
        return "it is a hazard"
    if s.fedspace:
        return "it is FedSpace"
    if s.fighters != None and s.fighters.owner != "yours":
        return "fighters guard it"
    return ""

def plural(n, what):
    if n == 1:
        return "1 " + what
    return "%d %ss" % (n, what)

def main(a):
    who = a["target"]
    keep = a["keep_fighters"]
    t = find(who, here())
    if t == None:
        stop("%s's ship isn't here." % who, kind = "failed")
    theirs = t.fighters
    their_type = t.ship_type
    rounds = 0
    lost = 0
    follows = 0
    for _ in range(100):
        tally = "%s, %s lost." % (plural(rounds, "round"), plural(lost, "fighter"))
        spare = (fighters() or 0) - keep
        if theirs != None and spare < need(theirs, their_type):
            stop("%s has %s: about %d needed, %d to spare. %s" % (
                who, plural(theirs, "fighter"), need(theirs, their_type), max(spare, 0), tally), kind = "stopped")
        if spare < 1:
            stop("Down to the %d fighters you keep. %s" % (keep, tally), kind = "stopped")
        send = spare
        if theirs != None:
            send = min(send, need(theirs, their_type))
        per = ship().fighters_per_attack
        if per != None:
            send = min(send, per)
        before = look()  # to see where it goes, should it flee
        status("Attacking %s with %d fighters (round %d)" % (who, send, rounds + 1))
        r = attack(who = who, fighters = send)
        if r.combat != None:
            rounds += 1
            lost += r.combat.lost
            if r.combat.enemy_left != None:
                theirs = r.combat.enemy_left
        tally = "%s, %s lost." % (plural(rounds, "round"), plural(lost, "fighter"))
        if named(who, r.destroyed):
            return "Destroyed %s's ship. %s" % (who, tally)
        fled = named(who, r.left) or r.reason == "no_target"
        if not r.ok and not fled:
            stop("Attack stopped: %s. %s" % (r.reason or r.error, tally), kind = "stopped")
        if not fled:
            if r.combat == None:
                stop("The attack on %s didn't fight. %s" % (who, tally), kind = "stopped")
            continue
        # It warped out: follow it a warp, if it can be seen and is safe.
        if follows >= a["follows"]:
            return "%s got away. %s" % (who, tally)
        to, how, why = where_fled(who, before)
        if to == None:
            return "%s fled; not following: %s. %s" % (who, why, tally)
        prior = None
        if how == "density":
            prior = before[to]
        why = unsafe(to, prior)
        if why != "":
            return "%s fled to %d; not following: %s. %s" % (who, to, why, tally)
        if (shields() or 0) < a["keep_shields"] or (fighters() or 0) - keep < 1:
            return "%s fled to %d; not following with these fighters and shields. %s" % (who, to, tally)
        status("Following %s to %d" % (who, to))
        r = move(to, through_suspects = how == "density")
        if not r.ok or here() != to:
            stop("Following %s to %d: %s. %s" % (who, to, r.reason or r.error, tally), kind = "stopped")
        follows += 1
        t = find(who, here())
        if t == None:
            return "%s isn't in %d after all. %s" % (who, to, tally)
        if t.fighters != None:
            theirs = t.fighters
    return "%s against %s, %s lost." % (plural(rounds, "round"), who, plural(lost, "fighter"))
