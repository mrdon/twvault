# Sysop edits for TradeWars 2002 v1.03d

What a 1990s sysop could change in a 1.03d game, where each thing lives,
and how twvault changes it. Findings from December 2026, checked against
the stock release (TW2002.EXE 08-19-92) on the emulator.

## Data files: edit freely

The game reads these at run time. Changing them is what TEDIT and the
period add-ons did, and needs no change to any program.

| Edit | File | Package / status |
|---|---|---|
| Game settings (turns, starting stake, corps, FedSpace, photons, Ferrengi and alien odds) | TWDATA.DAT general record | `internal/tw103d/settings` |
| Ship class stats: the four costs, max and starting holds, fighters, shields, combat odds, mines, beacons, genesis, photons, fighters per wave, scanner and TransWarp fitments, turns-per-warp | SHIPSTAT.DAT, 16 × 45 bytes | `internal/tw103d/ships` (stats.go) |
| Ship catalog pages (picture and description per class) | SHIP1.ANS … SHIP15.ANS | not built |
| Title, welcome and scene screens | TWHELLO*.ANS, TWHELLO.MSG, other *.ANS | not built |
| Menus and help text | MENUFILE.TXT | not built |
| Ferrengi, aliens, ports, planets, mail, daily log | FERRENGI.DAT, ALIENS.DAT, TWDATA.DAT, TWSMF.DAT, TWOPENG.DAT | layouts in TWFiles (see `twmp/docs/rivals-and-fun.md`) |

SHIPSTAT.DAT follows "TWFiles Version Two". BIGBANG deletes it and it
is back, with the stock values, once setup (BIGBANG, then EXTERN) has
run; after that, neither a game session nor EXTERN rewrites it. `TestShipEditsReachTheGame` (internal/game) writes new Merchant
Cruiser stats and the game's ship catalog shows them. The catalog is
the only place checked; that the game also enforces the new limits in
play (e.g. refuses fighters over the new maximum) is assumed, not tested.

## Inside the programs: patch a copy, opt-in

### Ship class names (built)

The names are a Turbo Pascal typed constant, `array[0..15] of
string[22]`, in a unit linked into three programs:

| File | SHA-256 (stock) | Table offset |
|---|---|---|
| TW2002.EXE | d81e91e5…7b9513 | 0x14D96 |
| TEDIT.EXE | 4a59b79a…888145 | 0xF2A6 |
| EXTERN.EXE | a63e0960…087157 | 0xC2D6 |

Each slot is 23 bytes: a length byte and up to 22 characters, stored
with TradeWars colour codes, e.g. `~cMerchant Cruiser~5`. Keeping the
codes leaves 18 visible characters. A rename changes the length byte and
the bytes inside its slot, so no file changes length. The slots are in
initialized data with no relocations, the MZ checksum is 0 (DOS ignores
it), and nothing in the game checks its own bytes. TW2002.OVR (a Turbo
Pascal "FBOV" overlay) holds no copy of the table.

The game stores class numbers, not names, in its data files, so a rename
shows wherever the table is used: christening, ship info, the catalog's
list, sector displays and mail. Stock names remain in two overlay
sentences ("A Scout Marauder can only carry a Density Scanner", the
Corporate Flagship rule), in SHIPn.ANS catalog pages, MENUFILE.TXT and
the docs.

`ships.PatchNames` patches only files whose hash is the stock one (no
stacking, nothing else touched), keeps each class's colour, and refuses
names with `~` (colour codes) or `(`, `)` and `,`, which the sector
display puts around ship types.

### Bug fixes (built)

AEDIT (Jason Boyd, 1992-93) patched four code bugs out of 1.03d. Its
patched release is lost (the 1992 AEDIT on shareware CDs predates
them), so `internal/tw103d/fixes` makes the same fixes from what AEDIT's
docs and Iago's War Manual say they did, found in the programs with a
Turbo Pascal overlay map (stubs in TW2002.EXE give each overlay
segment's offset in TW2002.OVR) and a disassembler:

| Fix | Where | Change |
|---|---|---|
| `negatives` | TW2002.EXE, resident unit 0x5E2: `IntVal` at +0x695 (122 callers) and `InputReal` at +0x577C (17 callers), the two routines every typed number goes through | Integers come back as their absolute value (0 for -32768); Reals get their sign bit cleared before `Int` |
| `steal-holds` (not as AEDIT) | TW2002.OVR, port overlay (0x5E3F) +0x1273, the busted path: `mul word [bp-2]` (the count tried times the product's worth per hold, ore 25, organics 50, equipment 90), then `cwd`, then LongInt to Real; the bust fines Trunc(worth/1000) holds | `cwd` → `nop`: the full 32-bit product goes to the Real, so 365 equipment fines 32 holds, not -32. AEDIT cut the prompt from 3 digits to 2 instead, which still wrapped on Enter (every empty hold) with 365+ empty holds; the prompt keeps its 3 digits |
| `colonists` | TW2002.OVR, busted routine (0x4B752) +0x5724: zeroes ore, organics, equipment | Also zeroes colonists (player +108) |
| `take-all` | TW2002.EXE image +0x4709: the planet menu's `cmp al,'A'; jnz` | Always jumps, so (A) shows the menu; MENUFILE.TXT still lists it, as under AEDIT |
| `path-walk` (not AEDIT's) | TW2002.OVR 0x509AD and EXTERN.EXE segment 0x45E +0x9D1: "is the path to sector N clear of fighters and mines?", +0xD0 the loop's `cmp ax,[bp+6]` | `cmp ax,0`: the walk ends at the path's end, not past it (see KNOWN_BUGS.md) |
| `cim-report` (not AEDIT's) | TW2002.OVR, Interrogate's overlay segment (0x25853) +0x5252: Interrogate's `R` (port report), per port `b[j2] := Trunc(Cargo[3][j2])`, a store nothing reads | `mov di,[bp-132h]` → `jmp short +25h`: skips the load, the Trunc (its fixup untouched) and the store, landing on the loop's `cmp [bp-132h],3` (see KNOWN_BUGS.md) |
| `hardware-max` (not AEDIT's) | The hardware prompts' `(Max N)` and the commerce report's "You can buy", all `MinInt(Trunc(credits/price), room left)` with only Trunc's low word pushed: TW2002.OVR Sol's overlay (0x3FD46) +0x35C3, +0x385D; the StarDock's (0x37C23) +0x6A4, +0x93E, +0x334A, +0x3730, +0x4CD8, +0x511D, +0x55A3, +0x5AA3, +0x5E9A, +0x6583, +0x6A95; the report's (0x4B752) +0xB36, +0xBD0. `MinInt` is TW2002.EXE resident unit 0x5E2 +0x1EBB | `MinInt`'s body is cut to 15 bytes, making room for a second entry, `MinSat` (+0x1ED5), that clamps DX:AX to 32,767 first; each site's call goes to it (offset only; the segment fixup stays). Sites indexed by ship class get `mov al,45; mul byte [shiptype]; nop` for `mov ax,45; mul word [shiptype]`, the same product without clearing DX |

Each is a same-length change inside one routine (`hardware-max`: one
routine and its call sites), touching no EXE
relocation or overlay fixup. A fix checks the bytes it replaces, not the
file's hash, so fixes stack with each other and with ship renames (which
must go first: `PatchNames` wants stock files).

TW Kelvin (twmp) applies every fix to a new universe by default; the
creator can switch any off, and `universes.fixes` keeps the list. To add
a fix: append it to `fixes.All` with a new ID (IDs are stored, so never
rename one or change what it patches), and add the bug, stock and fixed,
to `TestBugsInGame`. A fix that isn't a byte patch (a text or data file)
is a new `patch` kind. TWUNBUG-style repairs of bad records would run at
maintenance instead, and aren't built.

### Rolling turns (built; opt-in)

1.03d refills turns on a trader's first call of each day. In TW2002.OVR,
the login (0x47045–0x470F2) works out `daily` as the ship's share of
the base day (SHIPSTAT.DAT +12, `twdata.ShipClass.DayShare`: Scout 2,
Merchant Cruiser 1, Colonial Transport 0.583) times turns per day, then
`if turns <= daily and laston < today then turns := daily; laston :=
today`. The refill sets turns; it doesn't add to them. Last-on is player
record +84, a word counting days since 1988-01-01 (the general record's
day counter counts the same way).

The `rolling-turns` mode (`fixes.Modes`, never in `fixes.IDs()`) lets a
host hand out turns itself, by editing the trader's record between
calls. Two same-length edits:

| Offset | Stock | Patched | Why |
|---|---|---|---|
| TW2002.OVR 0x470E0 | `a3 dc 34` (`mov [turns],ax`) | `90 90 90` | The refill no longer stores turns. The last-on store after it stays |
| TW2002.OVR 0x470AC | `22 c2` (`and al,dl`: "turns <= daily" and "laston < today") | `90 90` | Last-on moves on every new day, even for a trader holding more than a day's turns: idle deletion and the daily +1 experience and alignment read it |

Deliberately unchanged: a new or restarted trader still gets a day's
turns, a destroyed trader is still locked out until the next day, and a
trade-in at the Shipyards (TW2002.OVR 0x3A40A) still cuts turns to the
new ship's day (rounded: a Colonial Transport at 60 a day leaves 35).
`TestRollingTurnsInGame` (internal/tw103d/fixes) plays each of these on
stock and patched registered 1.03d. EXTERN never touches turns or
last-on, so it needs no edit. Turns are a 16-bit word the game reads as
an integer: a host must keep them at most 32,767.

`internal/tw103d/rolling` reads and sets the caller's own turns for
such a host. TW Kelvin (twmp) patches the mode into games made with
rolling turns (see `twmp/docs/server.md`).

### Port trades (built; opt-in)

Later versions print what a port trades after its class: "Gitosy,
Class 2 (BSB)", B or S for fuel ore, organics and equipment. 1.03d
prints "Gitosy, Class 2" in one place only: the sector display (moves,
redisplay, holo scans, ether probes), in TW2002.OVR's overlay segment at
0xD1C6 (stub 0x5A4). There, +0xBE2..+0xC28 builds the line in a temp
string at `[bp-0x286]` ("~3Ports   ~2: ~1", the name, "~2, ~3Class ~1",
`Str(class)`) and writes it; " ~d(StarDock)" follows for class 9. No
other screen shows a port's class.

The `port-trade-display` mode (`fixes.Modes`) appends " (BSB)" for
classes 1-8; Sol (0) and the StarDock (9) are unchanged. Later versions
are said to show "(Special)" for those; not checked, and the StarDock
already says what it is. The segment has no free space, but it holds
two messages twice, word for word, each copy with one reader:

| Offset (TW2002.OVR) | Stock | Patched |
|---|---|---|
| 0xD1C6+0x36AD | `mov di,322Bh` ("Life Support knocked out!", 2nd copy) | `mov di,1F46h`, the 1st copy |
| 0xD1C6+0x3644 | `mov di,31E6h` ("battle points!", 2nd copy) | `mov di,1EFBh`, the 1st copy |
| 0xD1C6+0x322B | the freed message, 58 bytes | the routine, 57 bytes |
| 0xD1C6+0x31E6 | the freed message, 18 bytes | the table, 8 bytes: a byte per class, B/S as bits |
| 0xD1C6+0xC1A | `les di,[bp+6]` (the write's first argument) | `call` the routine, which appends to the temp and does the `les` |

The routine is near-called and calls nothing, so it needs no overlay
fixup; no patched byte is a fixup. It is about 70 bytes in all.
`TestPortTradeInGame` (internal/tw103d/fixes) shows Sol, two ports and
the StarDock on stock and patched registered 1.03d.

The event decoder's port pattern already took a bracket after the class
(the StarDock's), and reads the trade from the class, so a patched line
decodes to the same `sector` event (`twtext.TestPortTradeDisplay`, from
those sessions).

### Backports (built; opt-in)

Every patch set in `internal/tw103d/fixes` has a kind (`fixes.Kind`):
**bug fixes** (`fixes.All`, on by default), **modes** (`fixes.Modes`,
a different game) and **backports** (`fixes.Backports`): behaviours
from later official TradeWars versions, patched into 1.03d. Modes and
backports are opt-in. A new category (our own new features, say) is a
new kind. `fixes.Of(kind)` lists a kind and `fixes.KindOf(id)` names
one; `Kind.Title()` is its heading.

#### Single-step autopilot (`single-step`)

1.03d's autopilot asks `Engage the Autopilot? (Y/N/Single step/Express)`.
**S** makes one hop ("Auto Warping to sector N"), shows the sector and
drops back to the Command prompt. TradeWars 2002 2.0 beta 0.18 (8-15-93,
README.WB2 in `archives/tw2002/2002V2B2.ZIP`) changed it: "Single step
has been modified per user suggestion so that it doesn't drop out of
Autopilot but instead drops to the function menu with each sector you
enter". 3.09 does the same: **S** asks `Stop in this sector` at every
sector on the course, empty ones too; the destination arrives without
asking.

The autopilot is resident code, TW2002.EXE's main segment (image
+0x2E63, `autopilot(single)`). After each hop, "if single: stop :=
true; engaged := false; exit". Otherwise it asks when stop (`[9955]`)
is set, which the sector display does for a port, planet or trader
while an alert flag is on (`[9947]`, `[9952]`, `[9946]`: Y and S set
all three, Express clears them).

| Offset (TW2002.EXE) | Stock | Patched |
|---|---|---|
| 0x4F04 (image +0x2F74), 19 bytes | `mov byte [9955],1; mov byte [9941],0; mov ax,[34E0]; mov [3D88],ax; jmp exit` | `mov al,[9947]; or al,[9952]; or al,[9946]; or [9955],al; nop ×4` |

Single step then goes on down Alert mode's path with stop forced on:
it asks at every sector, N goes on, Y stops there, and the destination
(which Alert never asks at) arrives silently. Express chosen at a stop
clears the flags and runs on to the end, as Express does. The replaced
code is DS-relative moves and a near jump, with no relocation, and no
jump lands inside it. `TestSingleStepInGame` (internal/tw103d/fixes)
plays Alert and Express (the same on stock and patched), stock Single
step's one hop, and patched Single step: asked at empty sectors, S at
the stop scans, Y stops, Express at a stop runs on.

The event stream needs nothing new: the stops are the autopilot's
usual prompt (`twtext.TestSingleStepBackport`, from a patched session).
The helper's `move` action answers Express, and moves next door
without the autopilot, so it and Kelvin Helper's Go to and Smart move
are unchanged (`TestMoveWithSingleStep`).

#### Guards remember the last steal (`last-steal`)

A 1.03d port remembers only the thief it last **caught** (port record
+116, `Robber`): a repeat rob or steal there is a certain bust for
5,000 ("You suddenly remember that you were caught stealing here
before"), and docking to trade there is a 1-in-4 bust. A successful
steal records nothing, so a trader can sell and steal at one port all
day.

2.0 adds a second memory, found in the overlays of wide betas 1
(12-18-93), 8 and A (disassembled; no README mentions it): a global
word, the sector of the last Thievery menu. The menu sets it when its
loop ends, after one rob, steal or Q (not when it refuses for want of
holds or a port); the game zeroes it when it starts and never saves
it. Rob and steal both open with "Robber = me **or** last = here":
busted for 5,000, with "You realize the guards saw you last time!"
when it was the sector. Thieving at any other port moves it on, so
sell-steal-move between two ports works; trading never reads it. v3
(REVISION.TXT, "Added LastSectRobbed to user record ... This will fix
the ability to exit the game and reenter to rob the same port twice in
a row. Should slow down the Steal-Sell cycle") saved it in the
trader's record; TWGS 2.20b has the same message. 1.03d's trader
record has no free word, so the backport is 2.0's: a new call forgets.

The patch is in TW2002.OVR's thievery segment (file 0x5E3F: menu
+0x142A, RobPort +0x1B0, StealFromPort +0x7F4). DS:3DB8 holds the
sector record (`SectorRecNo`, DS:3D7E); no code in TW2002.EXE or .OVR
touches that word. StealFromPort's own copies of two RobPort messages
point at RobPort's, and their room holds the new code and message.
Offsets are within the segment.

| Offset | Stock | Patched |
|---|---|---|
| +0x12E7 | `mov di,7C3` ("Maybe some other day", steal's copy) | `mov di,17F` (rob's) |
| +0x5A9, 72 bytes | steal's copy of "remember ... caught stealing" | 2.0's message; check: `cmp ax,[3DB8]; je r; mov ax,[3D74]; cmp ax,[bp-26]; r: ret` |
| +0x7C3, 49 bytes | steal's copy of "Maybe some other day" | pick: the message (+0 or +5A9) for the bust; leave: `or al,al; je r; mov ax,[3D7E]; mov [3DB8],ax; mov sp,bp; pop bp; retf; r: ret` |
| +0x1F9, +0x83D | `mov ax,[3D74]; cmp ax,[bp-26]` (PlayerNum = Robber) | `mov ax,[3D7E]; call check` |
| +0x217, +0x85B | `mov di,` the bust message | `call pick` |
| +0x16BA | `or al,al; jnz exit` (the menu's loop) | `call leave; nop` |

The caves are near-called within the segment and touch no fixup.
`TestLastStealInGame` (internal/tw103d/fixes) steals at 4, at 7, at 4
again (each works), then at 4 straight after (busted, 2.0's message);
in a new call a steal at 4 works and a rob after it is busted.

The event stream needs nothing new: the bust is the usual `busted`
notice. Kelvin Helper keeps the sector of the player's own last
`stole`, `robbed`, `rob_failed` or `busted` notice: Sell-steal-move
starts at the pair's other port, and with the backport a script's
steal there this call is refused (twmp/docs/helper-features.md, F13).
Rivals' sell-steal works two adjacent ports in turn when a game has it
(twmp/docs/bots.md).

### Other limits (not built; proposals)

| Limit | Where | Patchable? |
|---|---|---|
| Universe size, 1,000 sectors | Immediate `1000`s in BIGBANG, TW2002 (EXE and overlay), EXTERN and TEDIT (about 20 code sites by a rough byte search), and TWDATA.DAT's fixed regions (sectors start at a fixed offset; ports and planets follow) | Hard. Shrinking means finding every loop bound and `Random(1000)` site in code, in four programs and an overlay, while keeping the file layout. Weeks of disassembly with a real risk of subtle bugs |
| Number of ship classes, 16 | Array bounds in code and data in every program; SHIPSTAT.DAT size | Not feasible without rewriting code |
| Turns per day, 9,999 | TEDIT's input limit; the field is 16-bit | Data file (route a) up to 32,767; no patch needed |
| Planets per sector, corp size | TWDATA.DAT settings | Already settings |
| Text in the overlay (messages) | TW2002.OVR, Pascal strings | Same-length patches only, or in-slot shorter ones; overlay sections are offset-addressed, so lengths can't grow |
| Port regeneration, 5% of capacity a day | TW2002.OVR, port overlay (0x4B750), below | Yes: the settings `port_regen` and `port_regen_days` patch it (below). TEDIT and the general record have none |
| Login tax, 10% | TW2002.EXE, StartGame's constants, below | Yes: the setting `login_tax` patches it (below) |

#### Login tax

On entering the game, StartGame (TW2002.EXE, image 0000:14F7) taxes a
trader of alignment 0 or more with over 50,000 credits aboard 10% of
them, and gives +1 alignment per 1,500 paid ("Tax time! You are being
taxed N credits (10%)"). Evil traders pay nothing. 2.0 beta 0.90
(README.WBA): "The rate was changed to 5 percent a while back"; v3
taxes once a day instead of at every entry (not done here: that needs
a saved day per trader).

The setting `login_tax` (percent, 0-99; stock 10) patches it
(`fixes.SetLoginTax`). The program is built with 8087 emulation: the
rate is an 80-bit Extended among StartGame's constants, read once by an
emulated `FLD TBYTE CS:[1404]`, and the message's tail is a Pascal
string beside it. Neither holds a fixup.

| Offset (TW2002.EXE) | Stock | Patched |
|---|---|---|
| 0x3394 (CS:1404), 10 bytes | 0.1 (`cdcccccccccccccc fb3f`) | percent/100, rounded to nearest |
| 0x33C3, 17 bytes | `"~1 credits (10%)"` | the percent; one digit leaves the slot's last byte |

The stock value puts back the stock bytes. `TestLoginTaxInGame` logs a
good trader in with 100,000 aboard at 10%, 5%, 25% and 0% and checks
the line and the credits left. TW Kelvin's house presets and the
adapted TWGS edits take 5%; "Original 1.03d" keeps 10%. The `taxed`
notice reads the amount, not the percent, so the event stream needs
nothing new.

The add-on `wartax` (Ferrengi War Tax, `internal/game/mod_wartax.go`,
off unless chosen) ends the tax for good: the tax is "to help support
the Federation's struggle against the Ferrengi", so each night, once
Ferrengal (planet record 2, BIGBANG's, owner -1) has another owner or is
gone, it sets the tax to 0 and adds "Ferrengal has fallen to <name>.
The Federation ends its war tax!" to the daily log (TWOPENG.DAT). It is
twvault's own, run in Go in the nightly maintenance, not a DOS
program.

#### Port regeneration

Ports don't regrow overnight: EXTERN leaves the port records alone.
TW2002 regrows a port when it loads it, in the routine at TW2002.OVR
0x4B752, which ends by writing the record back. The port is in `ds:3502`.
Its offsets match the record in TWDATA.DAT (port N at 145026 + N*126):
+86 is the day last regrown (days since 1988-01-01), +114 the minute
of that day, +88/+90/+92 the ore, organics and equipment held, and
+94/+96/+98 each product's productivity. INITPORT sets productivity, and
TEDIT's port editor can change it in registered copies. Per port, with
`d` the days since the last regrowth:

    d      = (today - [+86]) + (minuteOfDay - [+114]) / 1440   ; 0x4B93D-0x4B97B
    if d < 0: no regrowth; if d > 10: d = 10                   ; 0x4B9A1, 0x4B9BA
    held  += productivity * d * 0.5                            ; 0x4B9ED-0x4BA42
    held   = min(held, 10 * productivity)                      ; 0x4BA51-0x4BAF1

A day's growth is half the productivity: 5% of the port's 100%, which
is 10 times its productivity. TEDIT.DOC says the most a port holds is
20 times its productivity, but the code, and the port report's percent,
use 10. A port idle 10 days or more gets 50%. Measured on the emulator:
a drained port with productivity 294 docked 0, 1, 2, 4, 8 and 12 days
after its stamp showed 121, 268, 415, 709, 1297 and 1470 (+147 a day,
plus 0.82 of a day for the time, capped at 10 days).

Changing every port's productivity in TWDATA.DAT (TEDIT's way) also
changes how much the port holds, and so its prices. So the rate and the
cap are settings instead, beside TEDIT's (`internal/tw103d/settings`,
`Program` fields): `port_regen`, percent of capacity a day (0-100,
default 5), and `port_regen_days`, the days a port catches up (1-100,
default 10). They patch the game's copy of TW2002.OVR
(`fixes.SetPortRegen`); the stock values put back the stock bytes, so
such a game's program stays the stock file. Setting them again on a
patched program rewrites only the constants.

The 0.5 at 0x4BA07 can't carry an arbitrary rate: it sits in 7 bytes
between two far calls (`mov cx,0x80; xor si,si; xor di,di`), and a full
Real48 needs `mov cx; mov si; mov di`, 9 bytes. Only powers of two fit
(2.5%, 5%, 10%, 20%, 40%, 80%). The patch scales d instead, in the 84
bytes from 0x4B984 to the loop's start at 0x4B9D8:

    d := min(d, Days) * (Percent / 5)    ; the loop's 0.5 makes Percent/10

The stock block reloads d into DX:BX:AX twice though it is already
there, which frees room. The new block tests d's sign bit inline (a
negative Real has it set; stock compared with 0.0 through the System
unit), which frees the first Real compare call (0DD8:3CB2) for the cap;
the second call becomes the Real multiply (0DD8:3CA2), by changing only
its offset word. The overlay's fixups are the calls' segment words,
which keep their places and values. Both calls stay where they were.

    mov [3DD2],ax; mov [3DD4],bx; mov [3DD6],dx     a3d23d 891ed43d 8916d63d
    test dx,dx; jns +3; jmp 4BAFE                   85d2 7903 e96801
    mov cx,C0; mov si,C1; mov di,C2; nop x8         b9.... be.... bf.... 90...
    call far 0DD8:3CB2  (compare d, cap)            9ab23cd80d
    jbe +9; mov ax,C0; mov bx,C1; mov dx,C2         7609 b8.... bb.... ba....
    mov cx,K0; mov si,K1; mov di,K2; nop x2         b9.... be.... bf.... 9090
    call far 0DD8:3CA2  (d * k)                     9aa23cd80d
    mov [bp-16h],ax; [bp-14h],bx; [bp-12h],dx; nop x8   8946ea 895eec 8956ee 90...

C is Days and K is Percent/5, each a full Real48 (CX the exponent and
lowest mantissa byte, DI the top with the sign), rounded to nearest as
Turbo Pascal rounds a constant. Days is a whole number, so it is exact;
K is exact for every multiple of 5 percent (100% is 20.0, 0% a Real
zero, which the multiply returns at once: ports never regrow). Other
percents are rounded to Real48's 40 bits, as `0.7` in Pascal source
would be, far below a unit of cargo. Measured on the emulator
(`TestPortRegenInGame`), a drained port with productivity 113, 131 and
144 docked n days after its stamp held exactly productivity * min(n,
Days) * Percent/10, at most 10 times productivity: 5% for 2 and 12
days, 10% for 3, 20% for 2, 100% for 1 (full), 0% for 5 (empty), and
10% with a 3-day cap after 6 days.

## Design: patched programs as an engine feature

* A patch set is data plus the bytes or stock hashes it applies to,
  applied to a copy of the programs once, before a universe is first
  saved (`ships.PatchNames` and `fixes.Apply`). The stock install is
  never changed; unpatched stays the default.
* The universe keeps the patch set's inputs (twmp stores the renames in
  `universes.ships`) and, because twmp zips the whole game directory as
  the universe's initial blob, its own patched programs. Every session,
  replay and fork runs the programs in that directory.
* Determinism and replay: a recording's `dir_sha256` covers every file
  in the game directory, programs included, so a replay or fork can only
  start from the exact patched copy it was recorded against. The patch
  changes no input the program observes, so no new journal entries are
  needed (`docs/replay.md`).
* Event stream: twtext reads ship types as free text (`Ship Info`,
  sector `in Ship (Type)` lines), so renamed classes flow into
  `ship_type` unchanged. That is why names can't contain brackets or
  commas. Nothing in internal/events or twmp keys on a class name; the
  "Escape Pod" notices come from overlay sentences the patch doesn't
  touch.
* Automations and bots must not match class names. A future need for
  the class (e.g. "is this a Scout Marauder?") should come from the
  player's own SHIPFILE.DAT record (class number), not the name.

## Display-only renames (route c): not recommended

Rewriting names in the terminal output instead of the program would
leave the program authentic but split what the player sees from what the
program printed: the event stream (parsed from the program's output)
would carry stock names unless the rewrite ran before the parser, the
recording would replay stock text, and every place that shows text
(clips, replays, the helper) would need the same filter. It is also
fragile (names wrap across lines and colour codes). Patching the name
table is smaller, exact and replays for free.
