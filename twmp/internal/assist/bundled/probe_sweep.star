# The menu's Probe sweep: hunt other traders with ether probes. Each
# probe goes where probe_plan says its course shows the most sectors no
# earlier probe of the sweep showed (the game's own course, predicted
# exactly from the warp map), and every trader a probe sees is
# reported. Probes cost no turns. When they run out it can restock at
# the StarDock, while credits stay above "Keep credits", and come back:
# mid-sweep to send the rest, and when the last one aboard went out, so
# the next sweep has some (the count asked is usually all aboard, so
# restocking only mid-sweep never happened).
meta = {
    "name": "Probe sweep",
    "description": "Send probes where they show the most unseen sectors; report traders seen.",
    "when": "at_command",
    "asks": [
        {"id": "probes", "prompt": "Probes", "default": 5},
        {"id": "stop_at_sighting", "prompt": "Stop at a sighting", "default": "yes", "choices": ["yes", "no"]},
        {"id": "stop_at_loss", "prompt": "Stop if one is destroyed", "default": "no", "choices": ["yes", "no"]},
        {"id": "restock", "prompt": "Restock at StarDock", "default": "no", "choices": ["yes", "no"]},
        {"id": "keep_credits", "prompt": "Keep credits", "default": 0},
        {"id": "stop_at_planet", "prompt": "Stop at a planet", "default": "no", "choices": ["yes", "no"]},
    ],
}

PROBE_PRICE = 3000  # the Hardware Emporium's price
MOST_ABOARD = 25    # 1.03d's limit

def restock(home, keep, sent):
    # Fly to the StarDock, buy what the credits above keep pay for, and
    # come back. Returns why it couldn't, or "".
    dock = stardock()
    if dock == None:
        return "the StarDock's sector isn't known"
    can = min(MOST_ABOARD - probes(), (credits() - keep) // PROBE_PRICE)
    if can <= 0:
        return "keeping %d credits" % keep
    status("Restocking probes at the StarDock (%d sent)" % sent)
    if here() != dock:
        r = goto(dock)
        if not r.ok:
            return "no way to the StarDock: " + r.note
    b = buy({"ether_probes": can})
    if probes() == 0:
        return "none bought: " + (b.reason or b.error or "?")
    if here() != home:
        r = goto(home)
        if not r.ok:
            return "no way back to %d: %s" % (home, r.note)
    return ""

def count(n, word):
    return "%d %s" % (n, word if n == 1 else word + "s")

def summary(sent, saw):
    return "Sent %s, saw %s." % (count(sent, "probe"), count(saw, "sector"))

def sightings(sectors):
    # The traders the probe's display showed, as "Name (sector)".
    out = []
    for s in sectors:
        for t in sector(s).traders:
            if t.kind == "":
                out.append("%s (%d)" % (t.name, s))
    return out

def strange_planets(sectors, mine):
    # The planets a probe's display showed that aren't the player's (or
    # their corporation's) and aren't Terra in Sol, as "Name (sector)".
    out = []
    for s in sectors:
        if s == 1:
            continue
        for p in sector(s).planets:
            if (s, p) not in mine:
                out.append("%s (%d)" % (p, s))
    return out

def planets_seen(found):
    return " Planets: " + ", ".join(found) + "." if found else ""

def main(a):
    home = here()
    want = a["probes"]
    left = probes()  # counted here too: the status showing them may lag a launch
    seen = {}        # sectors the sweep's probes showed, and where it sent them: worth nothing again
    saw = 0
    spotted = []
    mine = {(p.sector, p.name): True for p in planets()}
    found_planets = []
    sent = 0
    for _ in range(2 * want):  # room for a refused launch
        if sent >= want:
            break
        if left == 0:
            if a["restock"] != "yes":
                break
            why = restock(home, a["keep_credits"], sent)
            if why != "":
                stop(summary(sent, saw) + " Restock: %s." % why, kind = "stopped")
            left = probes()
        # One probe planned at a time: the best next probe is the first of
        # the best plan anyway, and planning afresh takes in what the last
        # one showed (a probe destroyed on the way marks fighters to avoid).
        plan = probe_plan(1, skip = list(seen))
        if not plan.targets:
            return summary(sent, saw) + " Nothing left worth a probe from here." + planets_seen(found_planets)
        t = plan.targets[0]
        status("Probe %d of %d to %d (%d new sectors)" % (sent + 1, want, t.sector, len(t.new)))
        r = probe(t.sector)
        if not r.ok:
            if sent > 0 and r.reason == "refused":
                left = 0  # out of probes after all
                continue
            stop(summary(sent, saw) + " Probe to %d: %s" % (t.sector, r.reason or r.error), kind = "stopped")
        sent += 1
        left -= 1
        shown = t.shows
        lp = last_probe()
        if lp != None:
            shown = lp.shows
            if lp.destroyed_in != None:
                status("Probe destroyed entering %d" % lp.destroyed_in)
                if a["stop_at_loss"] == "yes":
                    # Someone's fighters are there: the player may want
                    # to look before sending more (and the owner now
                    # knows who probed them).
                    for s in lp.shows:
                        if s not in seen:
                            saw += 1
                    return "Probe destroyed entering %d. " % lp.destroyed_in + summary(sent, saw)
        for s in shown:
            if s not in seen:
                saw += 1
            seen[s] = True
        seen[t.sector] = True  # shown or not: not worth another probe
        found = [f for f in sightings(shown) if f not in spotted]
        spotted += found
        if found and a["stop_at_sighting"] == "yes":
            return "Spotted %s. " % ", ".join(found) + summary(sent, saw)
        new_planets = [p for p in strange_planets(shown, mine) if p not in found_planets]
        found_planets += new_planets
        if new_planets and a["stop_at_planet"] == "yes":
            return "Found planet %s. " % ", ".join(new_planets) + summary(sent, saw)
    note = summary(sent, saw)
    if spotted:
        note += " Spotted " + ", ".join(spotted) + "."
    else:
        note += " No traders seen."
    note += planets_seen(found_planets)
    if left == 0 and sent > 0 and a["restock"] == "yes":
        why = restock(home, a["keep_credits"], sent)
        if why != "":
            return note + " Restock: %s." % why
        note += " Restocked: %s aboard." % count(probes(), "probe")
    return note
