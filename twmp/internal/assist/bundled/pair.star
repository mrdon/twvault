# The menu's Pair items: trade back and forth between two ports.
meta = {"name": "Pair trade", "description": "Trade back and forth between two ports."}

def main(a):
    return pair(a["buy"], a["sell"], rounds = a["rounds"], stop_at = a["stop_at"])
