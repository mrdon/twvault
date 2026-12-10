# The menu's Go to: fly the game's course a warp at a time; refuse one
# through a known hazard.
meta = {"name": "Go to", "description": "Fly the game's course to a sector, past no known hazard."}

def main(a):
    return goto(a["to"])
