twvault - classic DOS BBS door games (TradeWars and friends) in your terminal

Install:
  1. Copy "twvault" from this disk image to /usr/local/bin, e.g. in Terminal:
       sudo mkdir -p /usr/local/bin
       sudo cp /Volumes/twvault/twvault /usr/local/bin/
  2. twvault isn't notarized, so clear the download quarantine once:
       sudo xattr -d com.apple.quarantine /usr/local/bin/twvault

Run:
  twvault                  pick a game from the menu (Ctrl-] hangs up)
  twvault --list           every game and version
  twvault --mode 1.03d     skip the menu

The binary is universal and runs on both Intel and Apple Silicon Macs.
https://github.com/mrdon/twvault
