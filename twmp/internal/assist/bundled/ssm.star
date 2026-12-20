# The menu's Sell-steal-move (SSM) works an SSM pair: two ports a warp
# apart both ways that both buy equipment, as Reports › SSM pairs lists
# them. ssm_pairs() gives the ones it may work, nearest first: neither
# port busted the player, lies in FedSpace or is a hazard. At one port
# it sells the equipment aboard and steals it back, warps to the other
# and does the same, and back. In 1.03d stealing back what was just
# sold leaves the port's buying amount where it was. A port that won't
# buy (sales haggle exact, whatever the haggle setting; a sale the
# haggle lost is tried once more at the port's price)
# or be stolen from is left, with its pair, for the next nearest pair;
# with none left it stops and says so. It never goes to a port outside
# a pair. Steals are the "safe" size, experience / the divisor (20 is
# about 1-3% a bust). Getting busted ends it: the port took holds and
# cargo. When the safe size covers every empty hold, the steal takes
# them all ("max": the game's own default); otherwise it asks for the
# safe size, which the game may cut (its swipe prompt reads three
# digits, or two with an early twvault fix), so the tally counts what
# each steal took.
meta = {
    "name": "Sell-steal-move",
    "description": "Sell equipment, steal it back, warp to the other port of an SSM pair; again.",
    "when": "at_port",
    "asks": [
        {"id": "rounds", "prompt": "Rounds", "default": 50},
        {"id": "divisor", "prompt": "Safe holds: experience /", "default": 20},
    ],
}

NONE = "No SSM pair to work: two ports a warp apart both ways that both buy equipment, outside FedSpace, not busted and not a hazard. Reports › SSM pairs lists the pairs known."

def next_pair(skip):
    # The nearest pair SSM may work, not given up on: [port, other].
    # It starts at the nearer port (here, if here is in it), unless the
    # player last stole or robbed there: a game with 2.0's last-steal
    # memory busts a second steal in a row at one port.
    last = last_steal().sector
    for p in ssm_pairs():
        if [p.a, p.b] not in skip and [p.b, p.a] not in skip:
            if p.a == last:
                return [p.b, p.a]
            return [p.a, p.b]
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
    # Always exact ("best"), whatever the haggle setting: on lots past
    # 1.03d's 16-bit break-off edge (250 holds of equipment) it is the
    # one mode that still gains and never breaks off (docs/events.md: in
    # a scratch universe auto, hard and good broke off 12 of 12 such
    # sales, exact none).
    r = trade(sell = {"equipment": "all"}, haggle = "best")
    if r.reason == "busted":
        stop("Busted docking at %d, after %d rounds." % (port, rounds), kind = "stopped")
    if not r.ok and aboard() > 0:
        r = trade(sell = {"equipment": "all"}, haggle = "quick")
        if r.reason == "busted":
            stop("Busted docking at %d, after %d rounds." % (port, rounds), kind = "stopped")
    return aboard() < 1

def main(a):
    div = max(1, a["divisor"])
    skip = []
    stolen = 0
    rounds = 0
    pair = next_pair(skip)
    if pair == None:
        stop(NONE, kind = "stopped")
    port, other = pair[0], pair[1]
    why = ""
    for _ in range(a["rounds"] + 100):
        if rounds >= a["rounds"]:
            break
        if why != "":
            skip.append([port, other])
            pair = next_pair(skip)
            if pair == None:
                stop("Stole %d holds in %d rounds. %s, and there's no other SSM pair to work." % (stolen, rounds, why), kind = "stopped")
            status("%s: on to %d ⇄ %d (%d rounds)" % (why, pair[0], pair[1], rounds))
            port, other = pair[0], pair[1]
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
        port, other = other, port
    # Sell the last haul here.
    sell(here(), rounds)
    return "Stole %d holds in %d rounds." % (stolen, rounds)
