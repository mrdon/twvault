# The menu's Explore: visit sectors you haven't seen, nearest first.
meta = {"name": "Explore", "description": "Visit sectors you haven't seen, nearest first."}

def main(a):
    return explore(a["sectors"], blind = a["blind"])
