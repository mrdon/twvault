# The menu's Haul: land on your planet here, take a load of a product,
# lift off, sell it at the nearest known port that buys it (around
# hazards, never one that busted you), and back for the next load.
meta = {
    "name": "Haul from planet",
    "description": "Take a product from your planet and sell it at the nearest port that buys it.",
    "asks": [
        {"id": "planet", "prompt": "Planet number", "default": 0},
        {"id": "name", "prompt": "Planet name", "default": ""},
        {"id": "product", "prompt": "Product", "default": "fuel_ore", "choices": ["fuel_ore", "organics", "equipment"]},
        {"id": "trips", "prompt": "Trips", "default": 1},
    ],
}

COLUMN = {"fuel_ore": 0, "organics": 1, "equipment": 2}

def buys(n, prod):
    p = sector(n).port
    return p != None and not p.busted and len(p.trade) == 3 and p.trade[COLUMN[prod]] == "B"

def nearest_buyer(prod):
    seen = {here(): True}
    frontier = [here()]
    for _ in range(30):
        found = None
        nxt = []
        for n in frontier:
            if buys(n, prod) and (found == None or n < found):
                found = n
            for w in sector(n).warps:
                if w not in seen and not sector(w).hazard:
                    seen[w] = True
                    nxt.append(w)
        if found != None or not nxt:
            return found
        frontier = nxt
    return None

def took(r, prod):
    n = 0
    for m in r.moved:
        if m.product == prod and m.side == "take":
            n += m.count
    return n

def main(a):
    home = here()
    prod = a["product"]
    sold = 0
    earned = 0
    for trip in range(a["trips"]):
        if here() != home:
            r = goto(home)
            if not r.ok:
                return r
        if a["planet"] > 0:
            r = land(planet = a["planet"])
        else:
            r = land(name = a["name"])
        if not r.ok:
            stop("Couldn't land on %s: %s." % (a["name"], r.reason or r.error), kind = "failed")
        r = planet(take = {prod: "max"})
        liftoff()
        n = took(r, prod) if r.ok else 0
        if n == 0:
            if sold > 0:
                return "Sold %d holds of %s for %d credits; %s has no more." % (sold, prod, earned, a["name"])
            stop("Took no %s from %s." % (prod, a["name"]), kind = "stopped")
        to = nearest_buyer(prod)
        if to == None:
            stop("No known port buys %s; %d holds aboard." % (prod, n), kind = "stopped")
        status("Selling %d %s at %d (trip %d)" % (n, prod, to, trip + 1))
        if here() != to:
            r = goto(to)
            if not r.ok:
                return r
        t = trade(sell = {prod: "all"})
        for x in t.trades:
            if x.side == "sell":
                sold += x.quantity
                earned += x.price
        if not t.ok:
            stop("The port at %d didn't buy it all: %s. Sold %d holds." % (to, t.reason or t.error, sold), kind = "stopped")
    return "Sold %d holds of %s for %d credits." % (sold, prod, earned)
