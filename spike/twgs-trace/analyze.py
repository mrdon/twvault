"""Reduce a Wine +relay trace of TWGS to the API surface the game programs use.

  python3 -I analyze.py TRACE GAMEDIR OUTDIR

Only calls whose return address lies inside one of the game's own modules
(the program, Vcl40.bpl, TWGSGate.dll) count; Wine-internal calls are dropped.
Writes:
  surface.tsv   dll.func, total calls, programs, callers (exe/vcl/gate)
  gate.txt      per-process sequence of TWGSGate (GS_*) calls, first N
  summary.txt   counts per program and per DLL
"""
import collections
import os
import re
import sys

import pefile

trace, gamedir, outdir = sys.argv[1:4]
os.makedirs(outdir, exist_ok=True)

LOAD = re.compile(r'^([0-9a-f]{4}):[0-9a-f]{4}:trace:loaddll:build_module Loaded L"(.+?)" at ([0-9A-Fa-f]+): native')
CALL = re.compile(r'^([0-9a-f]{4}):([0-9a-f]{4}):Call ([\w.]+)\.(\w+)\((.*)\) ret=([0-9a-f]+)$')
RET = re.compile(r'^([0-9a-f]{4}):([0-9a-f]{4}):Ret  ([\w.]+)\.(\w+)\(\) retval=([0-9a-f]+) ret=([0-9a-f]+)$')

sizes = {}


def image_size(winpath):
    name = winpath.split('\\')[-1].lower()
    if name not in sizes:
        for root in (gamedir, os.path.dirname(gamedir.rstrip('/'))):
            for f in os.listdir(root):
                if f.lower() == name:
                    sizes[name] = pefile.PE(os.path.join(root, f), fast_load=True).OPTIONAL_HEADER.SizeOfImage
                    break
            if name in sizes:
                break
    return sizes.get(name)


GAME_EXES = {'tw2002.exe', 'tedit.exe', 'extern.exe', 'bigbang.exe', 'nonpserv.exe', 'twshell.exe'}
procs = {}            # pid -> program name
ranges = collections.defaultdict(list)  # pid -> [(lo, hi, tag)]
surface = collections.defaultdict(lambda: {'n': 0, 'progs': set(), 'from': set()})
per_prog = collections.defaultdict(lambda: collections.Counter())
gate_seq = collections.defaultdict(list)
GATE_MAX = 400


def tag_of(mod):
    m = mod.lower()
    if m == 'vcl40.bpl':
        return 'vcl'
    if m == 'twgsgate.dll':
        return 'gate'
    return 'exe'


with open(trace, 'rb') as fh:
    for raw in fh:
        line = raw.decode('latin-1').rstrip('\r\n')
        m = LOAD.match(line)
        if m:
            pid, path, base = m.group(1), m.group(2), int(m.group(3), 16)
            mod = path.split('\\')[-1].lower()
            if mod in GAME_EXES:
                procs[pid] = mod
            if pid in procs and (mod in GAME_EXES or mod in ('vcl40.bpl', 'twgsgate.dll')):
                sz = image_size(path)
                if sz:
                    ranges[pid].append((base, base + sz, tag_of(mod)))
            continue
        if 'Call ' not in line:
            continue
        m = CALL.match(line)
        if not m:
            continue
        pid, tid, dll, fn, args, ret = m.groups()
        if pid not in procs:
            continue
        r = int(ret, 16)
        src = next((t for lo, hi, t in ranges[pid] if lo <= r < hi), None)
        if src is None:
            continue  # called from inside Wine
        dll = dll.lower()
        key = dll + '.' + fn
        s = surface[key]
        s['n'] += 1
        s['progs'].add(procs[pid])
        s['from'].add(src)
        per_prog[procs[pid]][dll] += 1
        if dll in ('twgsgate', 'twgsgate.dll') and len(gate_seq[pid]) < GATE_MAX:
            gate_seq[pid].append('%s %s(%s)' % (tid, fn, args[:160]))

with open(os.path.join(outdir, 'surface.tsv'), 'w') as f:
    f.write('func\tcalls\tprograms\tcalled_from\n')
    for k in sorted(surface, key=lambda k: (k.split('.')[0], k)):
        s = surface[k]
        f.write('%s\t%d\t%s\t%s\n' % (k, s['n'], ','.join(sorted(s['progs'])), ','.join(sorted(s['from']))))

with open(os.path.join(outdir, 'gate.txt'), 'w') as f:
    for pid, seq in gate_seq.items():
        f.write('=== pid %s (%s)\n' % (pid, procs[pid]))
        f.write('\n'.join(seq) + '\n')

by_dll = collections.defaultdict(set)
for k in surface:
    by_dll[k.split('.')[0]].add(k)
with open(os.path.join(outdir, 'summary.txt'), 'w') as f:
    f.write('processes: %s\n\n' % ', '.join('%s=%s' % kv for kv in sorted(procs.items())))
    f.write('distinct functions called from game code, by DLL (non-game DLLs only):\n')
    total = 0
    for d in sorted(by_dll):
        if d in ('vcl40', 'vcl40.bpl'):
            continue
        total += len(by_dll[d])
        f.write('  %-12s %4d\n' % (d, len(by_dll[d])))
    f.write('  %-12s %4d\n' % ('TOTAL', total))
    f.write('  %-12s %4d  (calls into the Delphi library; real code, loaded not reimplemented)\n'
            % ('vcl40', sum(len(v) for d, v in by_dll.items() if d.startswith('vcl40'))))
    f.write('\ncalls per program per DLL:\n')
    for p, c in sorted(per_prog.items()):
        f.write('  %s: %s\n' % (p, dict(c.most_common())))
print(open(os.path.join(outdir, 'summary.txt')).read())
