# The menu's Deposit: land on your planet here, put the credits above
# what you keep in its citadel's treasury, and lift off.
meta = {
    "name": "Citadel deposit",
    "description": "Put your credits in your planet's citadel treasury.",
    "asks": [
        {"id": "planet", "prompt": "Planet number", "default": 0},
        {"id": "name", "prompt": "Planet name", "default": ""},
        {"id": "keep", "prompt": "Keep credits", "default": 0},
    ],
}

def main(a):
    amount = credits() - a["keep"]
    if amount < 1:
        stop("Nothing above the %d credits you keep." % a["keep"], kind = "stopped")
    if a["planet"] > 0:
        r = land(planet = a["planet"])
    else:
        r = land(name = a["name"])
    if not r.ok:
        stop("Couldn't land on %s: %s." % (a["name"], r.reason or r.error), kind = "failed")
    t = treasury(deposit = amount)
    liftoff()
    if not t.ok:
        stop("Not deposited: %s." % (t.error or t.reason), kind = "failed")
    return "Deposited %d credits in %s's treasury." % (amount, a["name"])
