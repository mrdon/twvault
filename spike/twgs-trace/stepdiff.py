"""Find where our instruction trace diverges from winedbg single-steps.

  python3 -I stepdiff.py wine_si.log our_trace.txt START_HEX [THREAD]

Both sequences are cut to addresses in tw2002.exe or Vcl40.bpl (system DLL
code differs by design), minus IGNORE ranges (timing code whose branches
depend on the clock), and aligned at the first START address. Differences
are shown as difflib blocks so a timing wobble doesn't hide later ones.
"""
import difflib
import re
import sys

wine_log, ours_log, start = sys.argv[1], sys.argv[2], int(sys.argv[3], 16)
thread = sys.argv[4] if len(sys.argv) > 4 else 'T3'

IGNORE = [
    (0x4ea798, 0x4ea8a0),  # tw2002 millisecond clock (QueryPerformanceCounter)
    (0x40003240, 0x40003260),  # Vcl40 Trunc/Round helper used by it
    (0x401c00, 0x402400),  # tw2002 Delphi memory manager (heap layout differs)
    (0x40002fa0, 0x40002fe0),  # Vcl40 Move: copy direction depends on addresses
]


def game(a):
    if any(lo <= a < hi for lo, hi in IGNORE):
        return False
    return 0x400000 <= a < 0x520000 or 0x40000000 <= a < 0x40200000


# Only the stop address at the start of each line (not branch targets in the disassembly).
w = [int(m.group(1), 16) for m in re.finditer(
    r'^(?:Wine-dbg>)*(?:Stopped on breakpoint \d+ at )?0x0*([0-9a-f]+) (?:tw2002|vcl40)',
    open(wine_log, errors='replace').read(), re.M)]
# winedbg prints the stop address twice at a breakpoint; collapse repeats.
w = [a for i, a in enumerate(w) if i == 0 or a != w[i - 1]]
o, lines = [], []
for line in open(ours_log):
    p = line.split()
    if len(p) > 1 and p[0] == thread:
        o.append(int(p[1], 16))
        lines.append(line.rstrip())
w = [a for a in w if game(a)]
keep = [i for i, a in enumerate(o) if game(a)]
o = [o[i] for i in keep]
lines = [lines[i] for i in keep]
w = w[w.index(start):]
oi = o.index(start)
o, lines = o[oi:oi + len(w) + 2000], lines[oi:oi + len(w) + 2000]

sm = difflib.SequenceMatcher(None, w, o, autojunk=False)
shown = 0
for tag, i1, i2, j1, j2 in sm.get_opcodes():
    if tag == 'equal':
        continue
    if i1 >= len(w) - 5:
        break  # the wine capture just ended
    print('[wine %d-%d ours %d-%d of %d/%d] ' % (i1, i2, j1, j2, len(w), len(o)), end='')
    print('%s at wine step %d: wine %s | ours %s' % (
        tag, i1, ' '.join('%x' % a for a in w[i1:min(i2, i1 + 6)]),
        ' '.join('%x' % a for a in o[j1:min(j2, j1 + 6)])))
    for l in lines[max(0, j1 - 8):j1 + 2]:
        print('   ', l[:150])
    shown += 1
    if shown >= int(__import__("os").environ.get("SHOW", "3")):
        break
if not shown:
    print('all %d wine steps match' % len(w))
