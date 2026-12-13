# The menu's Sell-steal-move (SSM): sell a product to a port that buys
# it, steal it back, and again. In 1.03d stealing back what was just
# sold leaves the port's buying amount where it was. A port that won't
# trade or be stolen from is left for the nearest other port outside
# FedSpace that buys, never one that busted the player. Steals are the
# "safe" size, experience / the divisor (20 is about 1-3% a bust).
# Getting busted ends it: the port took holds and cargo.
meta = {
    "name": "Sell-steal-move",
    "description": "Sell a product, steal it back, again; move on when a port refuses.",
    "when": "at_port",
    "asks": [
        {"id": "rounds", "prompt": "Rounds", "default": 50},
        {"id": "divisor", "prompt": "Safe holds: experience /", "default": 20},
    ],
}

# Equipment pays most.
PRODUCTS = ["equipment", "organics", "fuel_ore"]
COLUMN = {"fuel_ore": 0, "organics": 1, "equipment": 2}

# The most one steal takes: 1.03d's swipe prompt reads two digits.
MAX_STEAL = 99

def bought_here(n):
    # The best product the port in n buys, or None if it won't do.
    s = sector(n)
    p = s.port
    if p == None or p.busted or s.fedspace or s.hazard or len(p.trade) != 3:
        return None
    for prod in PRODUCTS:
        if p.trade[COLUMN[prod]] == "B":
            return prod
    return None

def nearest(skip):
    # The nearest port by known warps that SSM can work, around hazards.
    seen = {here(): True}
    frontier = [here()]
    for _ in range(30):
        found = None
        nxt = []
        for n in frontier:
            if n not in skip and bought_here(n) != None and (found == None or n < found):
                found = n
            for w in sector(n).warps:
                if w not in seen and not sector(w).hazard:
                    seen[w] = True
                    nxt.append(w)
        if found != None:
            return found
        if not nxt:
            return None
        frontier = nxt
    return None

def aboard(prod):
    return getattr(holds(), prod) or 0

def empty():
    h = holds()
    if h.empty != None:
        return h.empty
    return (h.total or 0) - (h.fuel_ore or 0) - (h.organics or 0) - (h.equipment or 0) - (h.colonists or 0)

def main(a):
    div = max(1, a["divisor"])
    skip = []
    stolen = 0
    rounds = 0
    port = here()
    prod = bought_here(port)
    for _ in range(a["rounds"] + 100):
        if rounds >= a["rounds"]:
            break
        if prod == None or here() != port:
            if prod == None and port not in skip:
                skip.append(port)
            port = nearest(skip)
            if port == None:
                stop("Stole %d holds in %d rounds. No other port to work." % (stolen, rounds), kind = "stopped")
            prod = bought_here(port)
            status("Moving on to %d (%d rounds)" % (port, rounds))
            r = goto(port)
            if not r.ok:
                skip.append(port)
                prod = None
                continue
        n = (experience() or 0) // div
        if n < 1:
            stop("Stole %d holds. Experience %d is too little to steal safely." % (stolen, experience() or 0), kind = "stopped")
        if aboard(prod) > 0:
            r = trade(sell = {prod: "all"})
            if r.reason == "busted":
                stop("Busted docking at %d, after %d rounds." % (port, rounds), kind = "stopped")
            if not r.ok:
                prod = None  # the port won't trade: the next one
                continue
        # The game reads two digits when told how many to steal: 100
        # typed steals 10.
        n = min(n, empty(), MAX_STEAL)
        if n < 1:
            stop("Stole %d holds. No empty holds to steal into." % stolen, kind = "stopped")
        status("Stealing %d %s at %d (round %d)" % (n, prod, port, rounds + 1))
        r = steal(prod, n)
        if r.reason == "busted":
            stop("Busted at %d after %d rounds, %d holds stolen." % (port, rounds, stolen), kind = "stopped")
        if not r.ok:
            prod = None
            continue
        stolen += n
        rounds += 1
    # Sell the last haul here.
    if prod != None and aboard(prod) > 0:
        trade(sell = {prod: "all"})
    return "Stole %d holds in %d rounds." % (stolen, rounds)
