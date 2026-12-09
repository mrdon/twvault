# The menu's Probe: launch ether probes, to a sector or into unexplored space.
meta = {"name": "Probe", "description": "Launch ether probes into unexplored space, or to a sector."}

def main(a):
    return send_probes(a["probes"], to = a["to"])
