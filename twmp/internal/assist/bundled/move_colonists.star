# The menu's Move colonists: ferry colonists from one of your planets to
# another, a load a trip, each to the same production on the target as
# it worked on the source. Planets in the same sector take no warps:
# land, take, lift off, land on the other, leave. Landing names the
# planet by its number, so a sector of several lands on the right one.
# A planet's colonists are in thousands as its display shows them, and
# a hold carries one of those: the numbers below are holds. It starts
# from the command prompt or landed on a planet: landed on the source,
# the first load is taken there; anywhere else it lifts off first.
meta = {
    "name": "Move colonists",
    "description": "Ferry colonists from one of your planets to another.",
    "runs_from": ["command", "planet"],
    "asks": [
        {"id": "source", "prompt": "From", "kind": "planet"},
        {"id": "target", "prompt": "To", "kind": "planet"},
        {"id": "trips", "prompt": "Most trips", "default": 10},
    ],
}

GROUPS = ["fuel_ore", "organics", "equipment"]

def land_on(p):
    # There (no warps when it is here), then down on exactly that planet.
    # Already down on it: nothing to do. On another, or at any other
    # prompt: back to the command prompt first.
    on = landed()
    if on != None and on.key == p.key:
        return
    if prompt() != "command":
        r = to_command()
        if not r.ok:
            stop("Couldn't get back to the command prompt: %s" % (r.error or r.reason), kind = "failed")
    if here() != p.sector:
        r = goto(p.sector)
        if not r.ok:
            stop("Couldn't reach %s: %s" % (p.name, r.note), kind = "failed")
    r = land(planet = p.number) if p.number > 0 else land(name = p.name)
    if not r.ok:
        stop("Couldn't land on %s: %s" % (p.name, r.error or r.reason), kind = "failed")

def lift():
    r = liftoff()
    if not r.ok:
        stop("Couldn't lift off: %s" % (r.error or r.reason), kind = "failed")

def biggest_first(col):
    out = []
    for g in GROUPS:
        i = 0
        for _ in range(len(out)):
            if col[out[i]] >= col[g]:
                i += 1
        out.insert(i, g)
    return out

def take_load(col):
    # As many as the holds take, the largest group first: {group: holds}.
    # The game takes no more than the holds have room for, so a group
    # taken short means the holds are full.
    sent = {}
    for g in biggest_first(col):
        if col[g] == 0:
            continue
        r = planet(take = {"colonists": {g: "max"}})
        n = 0
        for m in r.moved:
            if m.side == "take":
                n += m.count
        if n > 0:
            sent[g] = n
        if not r.ok or n < col[g]:
            break  # the holds are full
    return sent

def leave_load(sent):
    # Leaves each group to the same production; what stays aboard is what
    # the target had no room for.
    left = 0
    for g in GROUPS:
        if sent.get(g, 0) == 0:
            continue
        r = planet(leave = {"colonists": {g: sent[g]}})
        for m in r.moved:
            if m.side == "leave":
                left += m.count
    return left

def total(d):
    n = 0
    for g in d:
        n += d[g]
    return n

def main(a):
    src, dst = a["source"], a["target"]
    if src.key == dst.key:
        stop("Pick two different planets.", kind = "failed")
    moved = 0
    trips = 0
    if (holds().colonists or 0) > 0:
        # Colonists already aboard go to the target first, to the
        # production it has most of.
        land_on(dst)
        col = landed().colonists
        g = biggest_first(col)[0]
        n = holds().colonists
        if leave_load({g: n}) < n:
            lift()
            stop("%s is full: colonists still aboard." % dst.name, kind = "failed")
        lift()
    for _ in range(a["trips"]):
        land_on(src)
        col = landed().colonists
        if total(col) == 0:
            lift()
            return "%s has no colonists left. Moved %d in %d trips." % (src.name, moved, trips)
        sent = take_load(col)
        lift()
        if total(sent) == 0:
            stop("Took no colonists from %s (no empty holds?)." % src.name, kind = "failed")
        status("Trip %d: %d colonists to %s, %d moved so far" % (trips + 1, total(sent), dst.name, moved))
        land_on(dst)
        left = leave_load(sent)
        moved += left
        trips += 1
        lift()
        if left < total(sent):
            stop("%s is full: %d colonists still aboard. Moved %d in %d trips." %
                 (dst.name, total(sent) - left, moved, trips), kind = "failed")
        if total(sent) == total(col):
            return "Moved %d colonists from %s to %s in %d trips; %s is empty." % (moved, src.name, dst.name, trips, src.name)
    return "Moved %d colonists from %s to %s in %d trips." % (moved, src.name, dst.name, trips)
