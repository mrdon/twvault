# Smart move: fly to a sector a warp at a time, density-scanning before
# each warp. Where the next sector shows more density than its known
# port and planets explain, stop there instead of going round it, so
# you decide.
meta = {
    "name": "Smart move",
    "description": "Fly to a sector, scanning ahead; stop at anything odd.",
    "asks": [{"id": "to", "prompt": "Sector", "kind": "sector"}],
}

def main(a):
    to = a["to"]
    if scanner() == "":
        stop("Smart move scans ahead: it needs a long range scanner.", kind = "failed")
    while here() != to:
        # Straight on, through suspects too: going round one would hide it.
        path = path_to(to, through_suspects = True)
        if path == None:
            plot(to)  # the computer's course teaches the warps; no turns
            path = path_to(to, through_suspects = True)
            if path == None:
                stop("No route to %d." % to, kind = "failed")
        hop = path[1]
        odd = sector(hop).suspect  # suspected earlier today
        if not odd:
            if not scan("density").ok:
                stop("Stopped in %d: no scanner to look ahead." % here(), kind = "failed")
            odd = sector(hop).suspect
        if odd:
            stop("Stopped in %d: %s" % (here(), odd), kind = "stopped")
        warp = move(hop)
        if not warp.ok:
            stop("Stopped in %d: %s" % (here(), warp.error or warp.reason), kind = "failed")
    return "Arrived at %d." % to
