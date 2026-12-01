"""Print each TWGSGate.dll export's stdcall argument count (from its `ret N`).

  python3 -I gate_sigs.py TWGSGate.dll

An export's code runs from its address to the next export's; the largest
`ret N` in that range gives N/4 arguments (0 if it only has a bare `ret`).
"""
import re
import subprocess
import sys

import pefile

dll = sys.argv[1]
pe = pefile.PE(dll)
base = pe.OPTIONAL_HEADER.ImageBase
exps = sorted((base + e.address, e.name.decode()) for e in pe.DIRECTORY_ENTRY_EXPORT.symbols)
asm = subprocess.run(['objdump', '-d', '--no-show-raw-insn', '-M', 'intel', dll],
                     capture_output=True, text=True).stdout
rets = [(int(m.group(1), 16), int(m.group(2) or '0', 16))
        for m in re.finditer(r'^\s+([0-9a-f]+):\tret\s*(?:0x([0-9a-f]+))?\s*$', asm, re.M)]
for i, (a, name) in enumerate(exps):
    end = exps[i + 1][0] if i + 1 < len(exps) else a + 0x100
    ns = [n for ra, n in rets if a <= ra < end]
    print('%s %d' % (name, max(ns) // 4 if ns else 0))
