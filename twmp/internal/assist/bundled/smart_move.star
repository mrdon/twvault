# Smart move: fly the game's course to a sector a warp at a time,
# density-scanning before each warp. Where the next sector shows more
# density than its known port and planets explain, stop there instead
# of going round it, so you decide.
meta = {
    "name": "Smart move",
    "description": "Fly to a sector, scanning ahead; stop at anything odd.",
    "asks": [{"id": "to", "prompt": "Sector", "kind": "sector"}],
}

def main(a):
    to = a["to"]
    if scanner() == "":
        stop("Smart move scans ahead: it needs a long range scanner.", kind = "failed")
    course = []
    while here() != to:
        if here() not in course:
            # The game's course: every warp, around the sectors it
            # avoids (no turns). Not ok through a known hazard.
            c = plot(to)
            if c.reason == "hazard":
                stop(c.error, kind = "failed")  # names the sector
            if not c.ok:
                stop("No course to %d: %s." % (to, c.error), kind = "failed")
            course = c.path
        hop = course[course.index(here()) + 1]
        # Straight on, up to a suspect: going round one would hide it.
        odd = sector(hop).suspect  # suspected earlier today
        if not odd:
            look = scan("density")
            if not look.ok:
                stop("Stopped in %d: couldn't scan ahead (%s)." % (here(), look.error), kind = "failed")
            odd = sector(hop).suspect
        if odd:
            stop("Stopped in %d: %s" % (here(), odd), kind = "stopped")
        warp = move(hop)
        if not warp.ok:
            stop("Stopped in %d: %s." % (here(), warp.error.rstrip(".")), kind = "failed")
    return "Arrived at %d." % to
