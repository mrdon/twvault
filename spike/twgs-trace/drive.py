"""Drive a traced TWGS through the game, TEDIT, EXTERN and BIGBANG.

Runs inside a twx/twgs container (uses /opt/twgs helpers). Each phase writes
a marker file with a timestamp so the trace can be split by phase later.
"""
import re
import subprocess
import sys
import time

sys.path.insert(0, '/opt/twgs')
import twgs_player  # noqa: E402
from twgs_term import Term  # noqa: E402

MARKS = open('/out/phases.txt', 'a')


def mark(name):
    MARKS.write('%f %s\n' % (time.time(), name))
    MARKS.flush()
    print('== phase', name, flush=True)


def play():
    mark('play-start')
    t = Term('127.0.0.1', 23)
    sector = twgs_player.login(t, timeout=120, name='Tracer', password='pw1234',
                               ship='Traceship', planet='Tracehome')
    print('in sector', sector, flush=True)
    out = twgs_player.command(t, 'D', timeout=60)
    twgs_player.command(t, 'I', timeout=60)
    warps = re.search(r'Warps to Sector\(s\) :\s*([^\r\n]+)', re.sub(r'\x1b\[[0-9;]*m', '', out))
    if warps:
        dest = re.findall(r'\d+', warps.group(1))[0]
        twgs_player.command(t, 'M' + dest + '\r', timeout=60)
        twgs_player.command(t, 'D', timeout=60)
    twgs_player.command(t, 'CQ', timeout=60)  # open the ship computer, then leave it
    twgs_player.quit_game(t, timeout=60)
    time.sleep(3)
    mark('play-end')


def run(name, cmd):
    mark(name + '-start')
    r = subprocess.run(cmd, cwd='/opt/twgs', capture_output=True, text=True, timeout=900)
    print(r.stdout[-2000:], r.stderr[-2000:], flush=True)
    time.sleep(3)
    mark(name + '-end')


if __name__ == '__main__':
    phases = sys.argv[1:] or ['play', 'tedit', 'extern', 'bigbang']
    for p in phases:
        try:
            if p == 'play':
                play()
            elif p == 'tedit':
                run('tedit', ['python3', 'tedit.py', 'show', 'user', '1'])
            elif p == 'extern':
                run('extern', ['python3', 'tedit.py', 'extern'])
            elif p == 'bigbang':
                run('bigbang', ['python3', 'twgs_admin.py', 'create-game', '--slot', 'B',
                                '--title', 'Trace', '--seed', '7', '--sectors', '1000'])
        except Exception as e:  # keep going: a partial trace is still useful
            print('phase', p, 'failed:', repr(e), flush=True)
            mark(p + '-failed')
