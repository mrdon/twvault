# history

Source material for the site's version, helper and history pages:
release notes, command and key references, and dates, collected per
game version and per helper release. It is raw material, to be laid out
by the site later.

**Everything here comes from a real source, quoted.** Nothing is
summarized, guessed or written from memory. If a source doesn't say it,
it isn't here. Each fact carries where it came from, so it can be
checked.

## Layout

One YAML file per catalogue entry, named by its ID (`twvault --list`):

- `games/<id>.yaml`: a game version, e.g. `games/2ba.yaml`, `games/1.03d.yaml`
- `helpers/<id>.yaml`: a helper release, e.g. `helpers/twhelp88.yaml`

## Sources

A source is a file inside one of the bundled archives (`archives/`),
named `ARCHIVE!MEMBER` with the archive path relative to `archives/`,
plus the line range quoted (lines counted by newline, as `sed -n` does:
form feeds and lone CRs do not start a line):

```yaml
source: {file: "helpers/TWHELP88.ZIP!COMMANDS.TXT", lines: "120-124"}
```

Outside sources (a web page, a magazine scan) give a `url` instead of
`file`, and only when the page itself is a primary or archival record
(e.g. a scanned BBS list or the author's own page), with the date read.

## Format

```yaml
id: twhelp88                 # catalogue ID
name: Trade Wars Helper 8.8  # as the program or its docs give it
author: Just FUN Software    # as the docs give it
released: 1995-05-15         # only if a source dates it
released_source: {file: "...", lines: "..."}

# Text the program shipped with to describe itself (FILE_ID.DIZ, a
# README's opening), verbatim.
blurbs:
  - text: |
      ...
    source: {file: "...", lines: "..."}

# Release history as the source lists it, oldest first. One entry per
# release the source mentions; items verbatim (whitespace and line
# wrapping may be tidied, nothing else).
releases:
  - version: "8.8"
    date: "May 15 1995"      # as written in the source
    items:
      - "..."
    source: {file: "...", lines: "..."}

# Commands or keys, grouped as the source groups them (group omitted if
# the source doesn't group them). text is the source's own description,
# verbatim or trimmed to its first sentence (never reworded).
commands:
  - group: "..."
    keys: "/u"
    text: "..."
    registered_only: true    # only if the source says so
    games: ["2.0"]           # only if the source limits it to a game
    source: {file: "...", lines: "..."}

# Anything else worth keeping that has a source: requirements, tips,
# known problems, compatibility statements.
notes:
  - topic: compatibility
    text: "..."
    source: {file: "...", lines: "..."}
```

Every field except `id` is optional: leave out what no source gives.

## Rules

- Quote; don't paraphrase. Fixing hard line wraps and whitespace is
  fine. Elide with `...` if a passage is long; never stitch text from
  different places into one quote.
- Keep the source's spelling and capitalization, typos included.
- A date or fact from one release's docs about another release (e.g. a
  history list in a later README) is fine; its source says where.
- When sources disagree, keep both, each with its source.
- Text the program shows on screen (menus, help screens) counts as a
  source when it is in a file in the archive (e.g. MENUFILE.TXT);
  don't transcribe from running the program.

## Game write-ups (`about/`)

`about/<game>.yaml` is the one exception to quoting: a short written
history of a whole game (who made it, why, how it was received, what
came after), shown in the play page's History tab. It is a summary in
our own words, so it lists every source it draws on, and every sentence
must be supported by one of them. Prefer the game's Wikipedia article;
fall back to other published sources, or the game's own docs.

```yaml
game: TradeWars 2002     # the catalogue's game name, exactly
summary: |
  First paragraph.

  Second paragraph.
sources:
  - url: https://en.wikipedia.org/wiki/Trade_Wars
    title: "Trade Wars - Wikipedia"
    read: "2026-12-02"
  - file: "tw2002/2002V098.ZIP!README.098"
    lines: "10-20"
```

The file is named after the game, lowercased with runs of other
characters turned into `-` (`tradewars-2002.yaml`).
