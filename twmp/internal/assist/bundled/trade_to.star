# The menu's Trade → items: trade here, sail to the pair's other port
# and trade there.
meta = {"name": "Trade to", "description": "Trade here, then at the other port of a pair.", "when": "at_port"}

def main(a):
    return trade_to(a["to"])
