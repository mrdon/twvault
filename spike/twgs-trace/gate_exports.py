"""Classify TWGSGate.dll exports by how much code sits behind each one.

  python3 -I gate_exports.py TWGSGate.dll TW2002.EXE

Disassembles with objdump. A "setter" only stores its arguments into the
gate's singleton channel object; "getter" reads one field; "logic" calls
deeper. '*' marks exports the game program imports.
"""
import re
import subprocess
import sys

import pefile

dll, exe = sys.argv[1:3]
pe = pefile.PE(dll)
base = pe.OPTIONAL_HEADER.ImageBase
asm = [l for l in subprocess.run(['objdump', '-d', '--no-show-raw-insn', '-M', 'intel', dll],
                                 capture_output=True, text=True).stdout.splitlines()
       if re.match(r'\s+[0-9a-f]+:\t', l)]
idx = {int(l.split(':')[0], 16): i for i, l in enumerate(asm)}

used = set()
for d in pefile.PE(exe).DIRECTORY_ENTRY_IMPORT:
    if d.dll.decode().lower() == 'twgsgate.dll':
        used.update(i.name.decode() for i in d.imports)

rows = []
for e in pe.DIRECTORY_ENTRY_EXPORT.symbols:
    name = e.name.decode()
    i = idx[base + e.address]
    ins = []
    while True:
        t = asm[i].split('\t', 1)[1].strip()
        ins.append(t)
        i += 1
        if t.startswith('ret') or len(ins) > 80:
            break
    calls = [t for t in ins if t.startswith('call')]
    stores = [t for t in ins if re.match(r'mov\s+DWORD PTR \[eax\+0x[0-9a-f]+\],edx', t)]
    if stores and not calls:
        kind = 'setter'
    elif not calls and len(ins) < 8:
        kind = 'getter'
    else:
        kind = 'logic'
    rows.append((kind, name, len(ins), len(calls), ins[-1], '*' if name in used else ' '))

for r in sorted(rows):
    print('%-7s %s %-26s ins=%-3d calls=%d  %s' % (r[0], r[5], r[1], r[2], r[3], r[4]))
