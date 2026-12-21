# The menu's Buy holds, fighters or shields: fly to the nearest place
# that sells them (a class 0 port like Sol, or the StarDock's
# Shipyards) unless the ship is already there, and buy them.
meta = {
    "name": "Buy holds, fighters or shields",
    "description": "Buy holds, fighters or shields at the nearest class 0 port or StarDock.",
    "asks": [
        {"id": "item", "prompt": "Buy", "default": "holds"},
        {"id": "count", "prompt": "How many (or max)", "default": 10},
        {"id": "shop", "prompt": "Where (0: the nearest)", "kind": "sector", "default": 0},
    ],
}

def main(a):
    shop = a["shop"] or gear_shop()
    if shop == None:
        stop("No class 0 port or StarDock known yet.", kind = "failed")
    if here() != shop:
        r = goto(shop)
        if not r.ok:
            stop("Couldn't reach %d: %s" % (shop, r.error or r.reason or r.note), kind = "failed")
    before = holds().total if a["item"] == "holds" else None
    b = buy({a["item"]: a["count"]})
    if not b.ok:
        stop("Not bought: %s." % (b.error or b.reason), kind = "failed")
    got = 0
    for x in b.bought:
        got += x.count
    if got == 0:
        stop("Bought no %s." % a["item"], kind = "stopped")
    if before != None:
        return "Bought %d holds: %d now." % (got, holds().total)
    return "Bought %d %s." % (got, a["item"])
