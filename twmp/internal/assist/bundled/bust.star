# The menu's Planet bust: make a planet with a Genesis torpedo, land on
# it, blow it up with an Atomic Detonator, and again, for the
# experience. When either runs out it can restock at the StarDock and
# come back here. Each planet is named "Bust" and a number not already
# in the sector.
meta = {
    "name": "Planet bust",
    "description": "Genesis, land, detonate, repeat; restock at the StarDock.",
    "when": "at_command",
    "asks": [
        {"id": "until", "prompt": "Until experience", "default": 0},
        {"id": "restock", "prompt": "Restock at StarDock", "default": "yes", "choices": ["yes", "no"]},
        {"id": "keep_credits", "prompt": "Keep credits", "default": 0},
    ],
}

def stock():
    g = gear()
    if g == None:
        info()  # no turns: the ship's info shows the gear
        g = gear()
    return g

def fresh_name(n):
    taken = sector(here()).planets
    for i in range(n, n + 50):
        name = "Bust %d" % i
        if name not in taken:
            return name
    stop("No free planet name here.", kind = "failed")

def bust_here(n, until):
    # Busts until the gear runs out (False) or experience reaches until (True).
    for _ in range(1000):
        if until > 0 and (experience() or 0) >= until:
            return n, True
        g = stock()
        if g == None or g.genesis_torpedoes == 0 or g.atomic_detonators == 0:
            return n, False
        name = fresh_name(n + 1)
        r = genesis(name)
        if not r.ok:
            stop("Busted %d. No planet made in %d: %s" % (n, here(), r.reason or r.error), kind = "stopped")
        status("Busting %s (%d so far)" % (name, n))
        r = land(name = name)
        if not r.ok:
            stop("Busted %d. Couldn't land on %s: %s" % (n, name, r.reason), kind = "stopped")
        r = destroy_planet()
        if not r.ok:
            stop("Busted %d. %s still stands: %s" % (n, name, r.reason), kind = "stopped")
        n += 1
    return n, False

def main(a):
    home = here()
    n = 0
    for _ in range(100):
        n, reached = bust_here(n, a["until"])
        if reached:
            return "Busted %d planets; experience %d." % (n, experience())
        if a["restock"] != "yes":
            return "Busted %d planets; out of Genesis torpedoes or Atomic Detonators." % n
        dock = stardock()
        if dock == None:
            stop("Busted %d planets. Restock: the StarDock's sector isn't known." % n, kind = "stopped")
        if credits() <= a["keep_credits"]:
            stop("Busted %d planets. Restock: keeping %d credits." % (n, a["keep_credits"]), kind = "stopped")
        status("Restocking at the StarDock (%d busted)" % n)
        r = goto(dock)
        if not r.ok:
            return r
        b = buy({"genesis_torpedoes": "max", "atomic_detonators": "max"})
        g = stock()
        if g == None or g.genesis_torpedoes == 0 or g.atomic_detonators == 0:
            stop("Busted %d planets. Couldn't restock: %s" % (n, b.reason or "none bought"), kind = "stopped")
        r = goto(home)
        if not r.ok:
            return r
    return "Busted %d planets." % n
