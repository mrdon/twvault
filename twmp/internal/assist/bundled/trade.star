# The menu's Trade here: sell what the port buys, then fill the holds.
meta = {"name": "Trade here", "description": "Sell what this port buys, then buy a load.", "when": "at_port"}

def main(a):
    return trade_here(buy = a["buy"])
