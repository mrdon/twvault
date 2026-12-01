"""Log into TWGS until the game asks "What is your name?", then hold.

Runs inside a twx/twgs container. Prints READY once at the prompt, then
waits for /tmp/send. Then:
  hold_at_name.py KEYS          sends KEYS (\\r = Enter) once
  hold_at_name.py --login NAME  answers the login prompts as NAME (new player)
Keeps the session open afterwards so a debugger can inspect TW2002.EXE.
"""
import os
import re
import sys
import time

sys.path.insert(0, '/opt/twgs')
from twgs_term import ExpectTimeout, Term  # noqa: E402

t = Term('127.0.0.1', 23)
steps = [
    (r'Please enter your name \(ENTER for none\): ', '\r'),
    (r'Selection \(\? for menu\): ', 'A'),
    (r'Enter your choice: ', 'T'),
]
for _ in range(40):
    try:
        i, out = t.expect_any([p for p, _ in steps] + [r'What is your name\? '], timeout=6)
    except ExpectTimeout:
        t.send('\r')  # the hidden ENTER after 'T'
        continue
    if i == len(steps):
        break
    t.send(steps[i][1])
print('READY', flush=True)
open('/tmp/ready', 'w').close()
while not os.path.exists('/tmp/send'):
    time.sleep(0.2)

if len(sys.argv) > 2 and sys.argv[1] == '--login':
    name = sys.argv[2]
    rules = [
        (r'What is your name\? ', name + '\r'),
        (r'Use ANSI graphics\? ', 'Y'),
        (r'Enter your choice: ', 'T'),
        (r"Show today's log\? \(Y/N\) \[N\] ", 'N'),
        (r'start a new character in this game\?\s+\(Type Y or N\) ', 'Y'),
        (r'Repeat password to verify\.\s+Password\? ', 'pw1234\r'),
        (r'Password\? ', 'pw1234\r'),
        (r'Use \(N\)ew Name or \(B\)BS Name \[B\] \? ', 'B'),
        (r'What do you want to name your ship\? \(30 letters\)\s+', 'Traceship\r'),
        (r'is what you want\? ', 'Y'),
        (r'\[Pause\]', ' '),
    ]
    t.send(name + '\r')
    sent_t = False
    for _ in range(60):
        try:
            i, out = t.expect_any([p for p, _ in rules], timeout=6 if sent_t else 20)
        except ExpectTimeout as e:
            if sent_t:  # the hidden ENTER after 'T'
                sent_t = False
                t.send('\r')
                continue
            print('STALLED:', repr(str(e)[-300:]), flush=True)
            break
        print('PROMPT:', rules[i][0], flush=True)
        if rules[i][0].startswith('Show today'):
            # TWGS has started a fresh TW2002.EXE for play: let a debugger
            # attach to it before going on.
            open('/tmp/ready2', 'w').close()
            print('READY2', flush=True)
            while not os.path.exists('/tmp/send2'):
                time.sleep(0.2)
        sent_t = rules[i][1] == 'T'
        t.send(rules[i][1])
else:
    keys = sys.argv[1].replace('\\r', '\r') if len(sys.argv) > 1 else ''
    if keys:
        t.send(keys)
        time.sleep(3)
        try:
            t.expect_any([r'@@never@@'], timeout=3)
        except ExpectTimeout as e:
            print('AFTER KEYS:', repr(str(e)[-600:]), flush=True)
time.sleep(600)
