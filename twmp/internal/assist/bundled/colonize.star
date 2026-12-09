# The menu's Colonize items: ferry colonists from Terra to your planet.
meta = {"name": "Colonize", "description": "Ferry colonists from Terra to one of your planets."}

def main(a):
    return colonize(a["sector"], a["planet"], a["name"], trips = a["trips"], work_on = a["work_on"])
