"""Diff a winedbg `x /Nx` dump against a w32run -dump of the same range.

  python3 -I memdiff.py wine_dump.txt our_dump.txt

Heap pointers differ by design (Wine ~0x01xxxxxx-0x03xxxxxx, ours
0x10xxxxxx+), so a pair where both look like heap pointers is ignored, as
are pairs that look like handles on both sides.
"""
import re
import sys

wine = {}
for line in open(sys.argv[1], errors='replace'):
    m = re.match(r'(?:Wine-dbg>)?0x0*([0-9a-f]+) \S+:\s+((?:[0-9a-f]{8}\s*)+)$', line.strip())
    if m:
        a = int(m.group(1), 16)
        for i, v in enumerate(m.group(2).split()):
            wine[a + 4 * i] = int(v, 16)
ours = {}
for line in open(sys.argv[2]):
    a, v = line.split()
    ours[int(a, 16)] = int(v, 16)


def heap_w(v):
    return 0x00100000 <= v < 0x04000000 and v not in range(0x400000, 0x520000)


def heap_o(v):
    return 0x10000000 <= v < 0x20000000


def handle(v):
    return 0 < v < 0x2000 and v % 4 == 0


n = 0
for a in sorted(wine):
    if a not in ours:
        continue
    w, o = wine[a], ours[a]
    if w == o or (heap_w(w) and heap_o(o)) or (handle(w) and handle(o)):
        continue
    n += 1
    print('%08x wine=%08x ours=%08x' % (a, w, o))
print('%d differing dwords of %d compared' % (n, len(set(wine) & set(ours))), file=sys.stderr)
