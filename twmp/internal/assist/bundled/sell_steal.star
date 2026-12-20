# The menu's Sell-steal works one port: it sells the equipment aboard
# and steals it back, and again. Stock 1.03d remembers only a thief a
# port caught, and stealing back what was just sold leaves the port's
# buying amount where it was, so one port does: 2 turns a round, SSM's
# 3. (A game with the last-steal backport busts a second steal in a row
# at one port: the menu offers Sell-steal-move instead.)
# sell_steal_ports() gives the ports it may work, nearest first: they
# buy equipment, and none busted the player, lies in FedSpace or is a
# hazard. Away from the nearest, it goes there first. A port that won't
# buy or be stolen from is left for the next nearest; with none left it
# stops and says so. Selling and the steal's size are as in
# Sell-steal-move (its script says why): exact haggle, once more at the
# port's price; experience / the divisor, or "max" when that covers
# every empty hold. Getting busted ends it: the port took holds and
# cargo.
meta = {
    "name": "Sell-steal",
    "description": "Sell equipment, steal it back, at one port; again.",
    "when": "at_port",
    "asks": [
        {"id": "rounds", "prompt": "Rounds", "default": 50},
        {"id": "divisor", "prompt": "Safe holds: experience /", "default": 20},
    ],
}

NONE = "No port to work: one that buys equipment, outside FedSpace, not busted and not a hazard."

def next_port(skip):
    for p in sell_steal_ports():
        if p.sector not in skip:
            return p.sector
    return None

def aboard():
    return holds().equipment or 0

def empty():
    h = holds()
    if h.empty != None:
        return h.empty
    return (h.total or 0) - (h.fuel_ore or 0) - (h.organics or 0) - (h.equipment or 0) - (h.colonists or 0)

def sell(port, rounds):
    # Sell the equipment aboard: True if sold (or none aboard).
    if aboard() < 1:
        return True
    for haggle in ["best", "quick"]:
        r = trade(sell = {"equipment": "all"}, haggle = haggle)
        if r.reason == "busted":
            stop("Busted docking at %d, after %d rounds." % (port, rounds), kind = "stopped")
        if r.ok or aboard() < 1:
            break
    return aboard() < 1

def main(a):
    div = max(1, a["divisor"])
    skip = []
    stolen = 0
    rounds = 0
    port = next_port(skip)
    if port == None:
        stop(NONE, kind = "stopped")
    why = ""
    for _ in range(a["rounds"] + 100):
        if rounds >= a["rounds"]:
            break
        if why != "":
            skip.append(port)
            port = next_port(skip)
            if port == None:
                stop("Stole %d holds in %d rounds. %s, and there's no other port to work." % (stolen, rounds, why), kind = "stopped")
            status("%s: on to %d (%d rounds)" % (why, port, rounds))
            why = ""
        if here() != port:
            status("Moving to %d (%d rounds)" % (port, rounds))
            r = goto(port)
            if not r.ok:
                why = "Couldn't get to %d" % port
                continue
        n = (experience() or 0) // div
        if n < 1:
            stop("Stole %d holds. Experience %d is too little to steal safely." % (stolen, experience() or 0), kind = "stopped")
        if not sell(port, rounds):
            why = "%d wouldn't buy equipment" % port
            continue
        e = empty()
        if e < 1:
            stop("Stole %d holds. No empty holds to steal into." % stolen, kind = "stopped")
        count = n
        if n >= e:
            count, n = "max", e
        status("Stealing %d equipment at %d (round %d)" % (n, port, rounds + 1))
        r = steal("equipment", count)
        if r.reason == "busted":
            stop("Busted at %d after %d rounds, %d holds stolen." % (port, rounds, stolen), kind = "stopped")
        if not r.ok:
            why = "%d wouldn't be stolen from" % port
            continue
        if r.stolen < n:
            status("Stole %d equipment at %d, not %d: the game took no more" % (r.stolen, port, n))
        stolen += r.stolen
        rounds += 1
    # Sell the last haul here.
    sell(here(), rounds)
    return "Stole %d holds in %d rounds." % (stolen, rounds)
