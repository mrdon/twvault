#!/usr/bin/env python3
"""Score rival seasons: python3 score.py RUN_DIR... (each holding season.tsv).

Net worth per rival on the last day = credits + bank + holds*500 +
(fighters + shields)*100 (a rough value of the ship and gear).
planets copy: + citadel treasuries (as the rival reckons them) +
25,000 a planet (a Genesis torpedo's price); rows without the columns
score as before. The score
is the mean net worth over every rival of every run given. Also shows
destructions (holds falling to 5 or fewer), pod days, failed days and
errors, which a good change must not raise.
"""
import csv, sys, statistics

nets, pods, deaths, bad, errs, lines = [], 0, 0, 0, 0, []
kills, loot, pk, by_persona = 0, 0, 0, {}
for d in sys.argv[1:]:
    rows = list(csv.DictReader(open(d.rstrip('/') + '/season.tsv'), delimiter='\t'))
    if not rows:
        continue
    last = max(int(r['day']) for r in rows)
    by = {}
    for r in rows:
        by.setdefault(r['rival'], []).append(r)
    for name, rs in by.items():
        rs.sort(key=lambda r: int(r['day']))
        f = rs[-1]
        g = lambda k: int(f.get(k) or 0)
        net = g('credits_after') + g('bank') + g('holds') * 500 + (g('fighters') + g('shields')) * 100
        net += g('treasury') + g('planets') * 25000
        nets.append(net)
        prev = 20  # a new trader starts with 20 holds
        for r in rs:
            h = int(r['holds'])
            pods += h <= 5
            if prev > 5 and h <= 5:
                deaths += 1
            prev = h
            bad += r['stopped'] not in ('out of turns', 'turn budget spent', 'parked', 'resting')
            errs += bool(r['error'])
            kills += int(r.get('kills') or 0)
            loot += int(r.get('loot') or 0)
            pk += bool(r.get('killed_by'))
        by_persona.setdefault(f.get('persona') or '-', []).append(net)
        lines.append(f"  {d.rstrip('/').split('/')[-1]:>12} {name:14} {f.get('persona') or '-':9} day {f['day']:>3} net {net:>9,} ship {f.get('ship','')[:28]:28} holds {f['holds']:>3} bank {g('bank'):>7,} planets {g('planets')} citadel {g('citadel')} treasury {g('treasury'):>9,} colonists {g('colonists')}k")
print("\n".join(lines))
if nets:
    print(f"SCORE mean_net={statistics.mean(nets):,.0f} median_net={statistics.median(nets):,.0f} "
          f"rivals={len(nets)} deaths={deaths} pod_days={pods} bad_days={bad} errors={errs} kills={kills} loot={loot:,} killed_by_players={pk}")
    for p, ns in sorted(by_persona.items()):
        print(f"PERSONA {p} n={len(ns)} mean_net={statistics.mean(ns):,.0f} median_net={statistics.median(ns):,.0f}")
