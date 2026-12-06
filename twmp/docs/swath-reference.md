# Reference: the Windows-era helper look (SWATH, ATTAC)

Research for the helper's **Window** theme (`helper.md`), so it can look
like the Windows TW2002 helpers of 1999-2003 instead of a guess. Our
theme is a "Windows-era helper" style: it must not carry SWATH's or
ATTAC's names, logos or icons (see *Branding to avoid*).

Legend: **[seen]** = read off a real screenshot; **[doc]** = from the
vendor's own page text; **[inferred]** = our reading, not shown.

## Sources

All via the Wayback Machine (`web.archive.org/web/<ts>id_/<url>`).
Copies were studied locally; none are checked in.

| Source | What it gave |
|---|---|
| `swath.net/?page=windows/screenshots` (2002-10-04) | Captions of screenshots 1-10 |
| `swath.net/windows/SCREEN1..5.GIF` (2003) | Full 800x600 main window, v1.0.3: sidebar, toolbar, terminal, status bar, and the Pair Trade, Evil Move, Evil Transport and ZTM dialogs over it |
| `swath.net/windows/screen6..13` (2003-04) | Buy/Dump, Visual Map, Bubble Finder, Port Finder (query and result tabs), Define Macros, Planet Resource Mover, Attack Ship dialogs; `screen11.jpg` = full v1.5.1 window with the Com window |
| `swath.net/?page=windows` (2002-10-04) | The manual: every menu item with a one-line description, how to use, change log 1.1.2-1.5.1 |
| `swath.net/?page=features` (2002-10-04) | Feature list (~80 bullets) |
| `tw-attac.com/capture-images/*.gif` (2000-10) | ATTAC Pro main window, Paired Ports list, Paired Port Trading dialog (800x600) |
| apolyton.net forum thread 140674 "clients helpers proxies" | 2000s comparison: SWATH "most popular and most mature", $26; ATTAC also $26, both with ZTM, trade and steal scripts |
| swath.net UBB archive topics (titles only, via CDX) | Players asked for: Paired Port Trading suggestions, Port Finder, "Current Sector info", "Windowize bubblefinder", comm filtering |

The `~/dev/classictw` forum archive named in the brief was not on this
machine; no forum summaries were used.

## SWATH main window (v1.0.3, 800x600) [seen]

A standard Win9x SDI window. Pixel positions from SCREEN1.GIF:

```
y   0 ┌ title bar (navy #000080, white bold): "<game> - <product> v1.0.3"   _ □ X ┐ 18px
   18 │ menu: File Edit View Options Scripts Commands Information Communication Help │ 19px
   37 │ toolbar: ~24 flat 16x16 icon buttons in 8 groups, etched separators    │ 31px
   68 ├────────────┬────────────────────────────────────────────────────┬─┤
      │ sidebar    │ terminal: black, 80 cols x 8px = 640px wide,        │▲│
      │ 138px wide │ 12px rows, ~42 rows visible (511px tall incl.       │ │
      │ grey       │ sunken 2px border); scrollback, scrolls as a log    │▼│ 16px scrollbar
  580 ├────────────┴────────────────────────────────────────────────────┴─┤
      │ Ready              │Sector: 3765│No bust │Last rob/steal sector: 480│ │NUM│ │ 20px
  600 └──────────────────────────────────────────────────────────────────┘
```

* **Chrome colours** (GIF shows 16-bit-rounded values; true Win95
  values in brackets): face `#BDBDBD` [`#C0C0C0`], shadow `#7B7B7B`
  [`#808080`], highlight `#FFFFFF`, dark `#000000`, title `#00007B`
  [`#000080`]. Classic 3D: raised = white top/left, grey+black
  bottom/right; sunken the reverse.
* **UI font**: MS Sans Serif 8pt (≈ 11px Tahoma/"MS Sans Serif" stack)
  for menus, dialogs, status bar.
* **Terminal font**: an 8x12 raster DOS font (Windows "Terminal"
  8x12 look, CP437 glyphs, heavy strokes). Full 16-colour ANSI. In v1.5.1
  (screen11) the font is smaller and the window narrower (sidebar ~110px).
* The terminal is not a fixed 80x25 box: it fills the space right of the
  sidebar down to the status bar and shows as many rows as fit. Text
  that scrolled off stays in the scrollback ("big useful scrollback
  buffer", Copy/Paste/Find in Edit menu) [doc].

### The sidebar (Info Bar) [seen]

Three stacked group boxes, each with a header "button" and label/value
rows. Values are right-aligned in black sunken boxes, **lime `#00FF00`**
digits in the terminal font; a negative alignment shows **red
`#FF0000`** ("-1609K", large numbers abbreviated with K). Labels are
black, bold, ≈ 12px sans. Rows are 20px apart.

| Group (header) | Rows |
|---|---|
| **Trader Info** | Sector, Turns, Exper., Alignm., Cred. |
| **Holds** | Total, Fuel Ore, Organics, Equipment, Colonists, Empty |
| **Ship Info** | Fighters, Shields, Turns/Warp, then two columns: Ethr/Bea, Disr/Pho, Arm/Lim, Gen/Ato, Corb/Clo, TW1/TW2; last row "Scanners" with three lit lime boxes **D H P** (density, holo, planet) |

Headers: a raised `#808080` bar the width of the group (≈ 126x18) with
white bold centred text. The manual: "To the left you have a sidebar
with the current trader and ship status... updated automatically...
Use the I command in TW to refresh" [doc]. View menu toggles Tool Bar,
Info Bar, Status Bar, Visual Map, Bust List [doc].

### Status bar [seen]

Sunken panes, left to right. v1.0.3: `Ready` (wide, message area) ·
`Sector: 601` · `No bust` · `Last rob/steal sect: 3769` · blank · `NUM` ·
blank. v1.5.1: `Ready` · `Scr: -` · `Cmd: -` · `No bust` · `Last R/S: -` ·
`SD: -` · `Cls 0: 1` [seen]. `Scr:` is the running script's name
[inferred], `SD:` the StarDock sector [inferred].

### Com window (v1.5) [seen, screen11]

Docked under the terminal, ≈ 165px tall, full width of the terminal.
Tabs: *Federation comm-link*, *Sub-space radio*, *Private channel*,
*TW general*, and a console tab. Body: black, sender name in cyan or
yellow, message in white. Under it a one-line edit box, a **Send**
button and an **Encrypt** checkbox. Chat lines appear both in the
terminal and in their tab.

### Menus [doc]

* **File**: New, Open, Save, Save As, Connect, Disconnect, Import
  (.twx/.twh/.swt), Export, recent files, Exit.
* **Edit**: Copy, Paste, Find, Preferences.
* **View**: Tool Bar, Info Bar, Status Bar, Visual Map, Bust List.
* **Options**: Toll fighter policy ▸ (Pay / Kill / No action); Haggle ▸
  (Best price / Worst price / No haggle / Off); BlindWarp protection;
  Self Destruct protection; No update when scrollback.
* **Scripts**: Pair Trade…, Buy Dump…, SST/SDT/RT…, SSM/SDM/RM…,
  Colonize…, Move Resources…, Map Universe… (ZTM), CIM Download, user
  scripts list.
* **Commands**: Rob.
* **Information**: Route…, Sector Info…, Adjacent Sectors, Nearest
  Fighters…, Port Finder…, Bubble Finder…, Get Bubble Gate…, Game Info,
  Game Notes…, Sector Note…, Trader/Ship/Planet Info….
* **Communication**: Send encrypted msg…. **Help**: Help Topics (HTML
  help), homepage links, About.

"…" items open a modal dialog; the rest act at once.

## Dialogs [seen]

All are Win9x modal dialogs: navy title bar with ✕, grey face,
etched group boxes, white sunken edit fields, 75x23 push buttons
bottom-right (**Start script** default, **Cancel**). They float over the
terminal, roughly centred on it.

* **Pair Trade** (≈ 470x190). Left group "Current sector (601)": three
  checkbox rows, one per product, each labelled with what the port does
  and its stock: `[B] Fuel Ore (2110, 100%)`, `[S] Organics (2240, 100%)`,
  `[S] Equipment (2050, 100%)`. Middle column "Units": an edit per row
  with arrows `<---` / `--->` showing the direction cargo flows. Right
  group "Other sector: [2160 ▾]" (a combo of candidate partners) lists
  the same three products for the other port. Buttons: Start script,
  Cancel. The player starts it with empty holds at one port [doc].
* **Evil Move (SSM, SDM, RM)**: Sector #1 / Sector #2 rows, each with
  radio SSM / SDM to planet [n] / RM and a product radio row; "Cycles:
  [10]" checkbox+edit bottom-left.
* **Evil Transport (SST, SDT, RT)**: a scrolling list of ship panels
  (Ship #3 [33], Sector, mode radios, product radios), "Add ship",
  hint text "Right-click on ship to move Up / Down or Delete", Cycles.
* **Zero Turn Mapping**: four checkbox "passes" (`[Pass 3] [2500]
  random sector pairs`), a "Status: Ready" group with an **empty
  progress bar**, buttons Start / Reset / Close. This is the one script
  dialog that stays open and reports progress.
* **Buy from port and Dump on planet**: combo of sector with the port's
  name and class to the right ("New Triceratops / Class 5 (SBS)"),
  distances, "Resources to buy" group, transport radio groups
  (TransWarp / Planet Transport / Move).
* **Port Finder** (≈ 617x431, tabs *Port Query #1..#3*, *Search
  Result*). Query: "Search for: (•) Single ports ( ) Port pairs",
  "Fighter search", then for first and second port a grid per product:
  Buy/Sell combo (Any/Buy/Sell), Min/Max amount, Min/Max percentage.
  Buttons Search, Copy to Clipboard, Reset, Done.
* **Port Finder result** list (sortable header, monospace rows):
  `Port pair | Fuel Ore | Organics | Equipment | Distance | Ftrs`, e.g.
  `1344- 1977 (SSB-SBS) | 1110- 2360 | 867- 1236 | 2508- 2380 | 4 ( -) | -`.
  Each product column gives both ports' amounts; Distance gives hops
  and the return trip in brackets [inferred].
* **Visual Map** (≈ 600x650 tool window, View menu): black star field;
  each sector a ≈ 42x42 light-grey tile: a bold sector-number header,
  a middle row with the port drawn as three small barrels lettered B/S
  (its class), a bottom row of three cells (fighters/planets/etc.
  [inferred]). Unvisited sectors: dark-grey tile with a white "?".
  Current sector: blue `#0000FF` tile with a dashed "marching ants"
  border; StarDock shows "SD"; a cyan tile marks another selection.
  Warps are thin white lines, one-ways dashed, the plotted course a
  thick blue line. Footer: radios Current / SD / 1 / [sector], toggle
  Rect | Free layout, Zoom slider.
* **Bubble Finder**: Min/Max size, options, a sortable list (Bubble,
  Size, SD, 1) beside a star-field graph of magenta sector labels.
* **Define Macros**: tabs Plain / SHIFT / CTRL + F-key; per key F5-F12 an
  action combo ("Send string") and the string.
* **Attack Ship**: list of traders/ships with Fighters and Max shlds,
  then odds, "Fighters needed: 578 - 844", "Fighters to use: [10000]",
  Attack / Cancel.

## How play went [doc + seen]

* **Pair trade**: Scripts ▸ Pair Trade… at a port with empty holds;
  the dialog pre-fills the current port's products and offers partner
  sectors in a combo; tick products, set units, Start script. The
  script then types into the terminal and the player watches it scroll.
  Haggle mode comes from the Options menu, not the dialog. "Only Escape
  interrupts scripts" (1.2.4). Busts update the "No bust" pane and the
  Bust List.
* **Exploring**: Scripts ▸ Map Universe (ZTM) drives the computer's
  course plotter in zero turns; CIM Download pulls port reports. The
  Visual Map then shows explored vs "?" sectors; Information ▸ Route,
  Adjacent Sectors and Nearest Fighters answer questions in the terminal
  or a dialog.
* **Seeing ports**: Information ▸ Port Finder → filter → Search Result
  table → Copy to Clipboard. The sidebar and status bar update
  passively from what the terminal shows.

## ATTAC Pro (c. 2000) [seen, briefly]

* Two top-level windows: a **Message Center** strip on top (≈ 800x110:
  black chat log, a big "Move To 1066" button, "Stay On Top" checkbox)
  and the main window below.
* Main window: menu *Connect Edit ATTAC Show Planet Trading Evil
  Mapping Utilities Help*; under it a **row of big text buttons** in a
  bold ≈ 16px font: Colonize · Paired Port · SST · Bust List · Start
  CIM · Escape · Help (an Escape button!).
* Left sidebar ≈ 120px, sections *Current Status* and *Holds Status*
  with teal/navy headings and dark-red separator lines; values lime on
  black; a vertical "HIDE" button. Status bar shows "Connected to …"
  and "[Sector 874 Visited On Saturday, April 01, 2000 at 8:53:23 PM]".
* **Paired Port Trading** dialog: two columns "Sector Number (Current
  Sector)" / "(Second Port)" each with a Buying radio group, a **Swap
  Ports** button, "Number of Times to Pair Port [100]", "Force NO
  Haggling", hint "Hit ESC at any time to end Paired Porting", OK/Cancel.
* **Paired Ports** list: tabs per product pair (Equipment <--> Organic,
  Equipment <--> Fuel, Organic <--> Fuel), "Number of Paired Ports: 464",
  columns pair, amounts and percentages; Print / Close.

## Mapping onto our View model

Our `View`: sections of items (key, label, detail, ≤ 1 question with a
default), a status line, a running errand (progress, stop).

| Windows-era element | Our View |
|---|---|
| Sidebar groups (Trader Info / Holds / Ship Info) | Not items: a read-only status panel fed by L2 `status` events. Keep the three headers and lime-on-black value boxes; it is the most recognisable part. |
| Status bar panes (Ready, Sector, bust, last rob, Scr:) | Our status line, split into sunken panes: message · sector · errand name. |
| Scripts / Information menus | Each View **section** becomes a menu (or a toolbar group); each **item** a menu entry "Label…" with its key as the underlined accelerator. |
| Toolbar speed buttons | Optional: the first item of each section as a button. Use our own glyphs. |
| Item detail | Dialog body text, or a second list column (like "(2110, 100%)"). |
| The one question with a default | A small modal dialog: label + one edit/combo pre-filled with the default, **Start** (default button) and **Cancel**. SWATH's multi-field dialogs collapse to this one field; e.g. Pair Trade asks only "Other sector: [2160 ▾]" or "Rounds: [10]". |
| Port Finder result / Paired Ports lists | A section rendered as a sortable list dialog: one row per item (`83- 996 (BSS-SBB)  3 hops`), double-click or Enter runs it. Sorted by hops, never by profit. |
| Running errand | ZTM-style: non-modal box with "Status: round 3 of 10, +8,400 cr", a Win95 segmented progress bar (navy `#000080` blocks), and a **Stop** button; plus `Scr: Pair trade` in the status bar. Esc stops (both programs did this). |
| Visual Map | Out of scope for the View model; a later read-only panel. Note its tile grammar if we build one. |
| Com window tabs | Not the helper; the game's messages stay in the terminal. |

For the terminal: keep our 80x25 grid at 8x12 or 8x16 px cells inside a
sunken 2px border with a 16px scrollbar to its right; the sidebar sits
left (≈ 138px), menu and a 31px toolbar above, a 20px status bar below.
At 8x12 cells the grid is 640x300, so the shell is ≈ 800x400 plus chrome
[inferred]; SWATH itself showed more rows because it was a scrolling log.

## Branding to avoid

* Names: "SWATH", "Special Weapons and Automagic Tradewars Helper",
  "ATTAC", "ATTAC Pro", "Message Center", the "(Registered)" /
  "[Registered to #2]" title suffixes, version strings, swath.net /
  tw-attac.com links, the "SWATH console" tab.
* Art: their title-bar app icons, toolbar bitmaps (CIM button,
  trader-face icons, the "best helper ZTM" award GIF), the web banners.
* Exact dialog titles that are trademarks of the script names are fine
  as game terms (Pair Trade, SST, ZTM are community vocabulary), but
  title our windows in our own words ("Pair trading", "Ports you've
  seen").
* The BBS screens in the screenshots (FEN castle, Fament) belong to
  those BBSes, not to the helpers.
