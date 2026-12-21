# The menu's Make a planet: launch a Genesis torpedo in the sector the
# ship is in and name the planet it makes. A name already taken here
# gets a number after it.
meta = {
    "name": "Make a planet",
    "description": "Launch a Genesis torpedo here and name the planet.",
    "when": "at_command",
    "asks": [
        {"id": "name", "prompt": "Planet name", "default": "Kelvin"},
    ],
}

def free_name(name):
    taken = sector(here()).planets
    if name not in taken:
        return name
    for i in range(2, 50):
        n = "%s %d" % (name[:35], i)
        if n not in taken:
            return n
    stop("No free planet name here.", kind = "failed")

def main(a):
    g = gear()
    if g == None:
        info()  # no turns: the ship's info shows the gear
        g = gear()
    if g != None and g.genesis_torpedoes == 0:
        stop("No Genesis torpedo aboard: the StarDock sells them.", kind = "failed")
    name = free_name(a["name"])
    r = genesis(name)
    if not r.ok:
        stop("No planet made in %d: %s" % (here(), r.reason or r.error), kind = "failed")
    return "Made planet %s in sector %d." % (name, here())
