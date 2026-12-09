# Game archives

Original DOS distribution archives, embedded into the `tw` binary by
`archives.go`. They are byte-for-byte copies of the files as originally
distributed; `internal/game` verifies each one's SHA-256 before unpacking.
Unless noted, the TradeWars 2002 archives come from
<https://breakintochat.com/files/doors/Martech/TW2002/distributions/> and
the Yankee Trader ones from
<https://breakintochat.com/files/doors/Davenport/YT/distributions/>.

| File | Version | Notes |
|---|---|---|
| `tw2002/2002V098.ZIP` | TradeWars 2002 v0.98 | Martech Software, Dec 1990 |
| `tw2002/2002V101.EXE` | TradeWars 2002 v1.01 | Martech Software, Jun 1991; LHA self-extractor |
| `tw2002/2002V103.EXE` | TradeWars 2002 v1.03 | Martech Software, Jul 1991; the original LHA self-extractor (07-16-91 files). The common `2002V103.ZIP` is an 08-04-92 recompression of the same files (identical game files once unpacked) and is no longer kept |
| `tw2002/2002103D.ZIP` | TradeWars 2002 v1.03d | Bug-fix patch over 1.03, Aug 1992 |
| `tw2002/TW2002V2.ZIP` | TradeWars 2002 v2.0 wide beta 1 | See [Wide beta 1](#wide-beta-1-a-warez-repack) |
| `tw2002/2002V2B2.ZIP` | TradeWars 2002 v2.0 wide beta 2 | Dec 1993 |
| `tw2002/2002V2B3.EXE` | TradeWars 2002 v2.0 wide beta 3 | Dec 1993; clean PKSFX original from The Mad Hatter's archive, <https://www.thestardock.com/files/The%20Mad%20Hatter's%20TW2002%20File%20Archive/Official%20Releases/TW2002%20Doors/> (sha256 `4cc6d92f…6831703a`) |
| `tw2002/2002V2B4.ZIP` | TradeWars 2002 v2.0 wide beta 4 | Jan 1994 |
| `tw2002/2002V2B5.ZIP` | TradeWars 2002 v2.0 wide beta 5 | Feb 1994 |
| `tw2002/2002V2B6.ZIP` | TradeWars 2002 v2.0 wide beta 6 | May 1995 |
| `tw2002/2002V2B7.ZIP` | TradeWars 2002 v2.0 wide beta 7 | Jul 1995 |
| `tw2002/2002V2B8.ZIP` | TradeWars 2002 v2.0 wide beta 8 | Sep 1995 |
| `tw2002/2002V2BA.ZIP` | TradeWars 2002 v2.0 wide beta A | Aug 1996 |
| `tw2002/2002BAP1.ZIP` | TradeWars 2002 v2.0 wide beta A patch 1 | Sep 1996; new TW2002.EXE/OVR over wide beta A |
| `tw2002/2002V301.ZIP` | TradeWars 2002 v3.01 | Martech Software, Apr 1997; from a discmaster CD image, where it is named `2002V301_19681.ZIP` |
| `tw2002/2002V302.ZIP` | TradeWars 2002 v3.02 | May 1997; from <https://www.thestardock.com/files/Old%20BBS%20Files/TW%20Host%20Utils/> |
| `tw2002/2002V304.ZIP` | TradeWars 2002 v3.04 | Jul 1997; same source |
| `tw2002/2002V305.ZIP` | TradeWars 2002 v3.05 | Nov 1997; same source |
| `tw2002/2002V308.ZIP` | TradeWars 2002 v3.08 | Apr 1998; real-mode build (needs a 386 and 387) |
| `tw2002/2002V309.ZIP` | TradeWars 2002 v3.09 | Nov 1998; real-mode build |
| `twgs220b/` | TradeWars 2002 v3.34b | The game as the TradeWars Game Server 2.20b (EIS, March 2012) installs it into its `Game` directory, plus `Vcl40.bpl` from the TWGS directory (`Images/`, TWGS's GUI art, left out). Loose files because the installer, `TWGS220B.EXE` (sha256 `4a26a37892202dc93f55bc348f02d53bd0fa82a2f59f618db3d2cd6eb329baa5`, a 7-Zip self-extractor around an InstallShield Express setup), can't be unpacked in Go; installed under Wine |
| `tw2001/TW2001.ZIP` | TradeWars 2001 v1.2 | Gary Martin, 1988; WWIV chain. From the GameWare Collection CD (CMS Software, 1993) |
| `tw2-sherrick/TW2V601A.ZIP` | TradeWars 2 v6.10 | Chris Sherrick & John Morris, 1988; compiled QuickBASIC. From the Phoenix shareware CD |
| `tw2-sherrick/TW2_100.ZIP` | TradeWars 2 v10.0 | Sherrick & Morris, 1989; first C release. From the Phoenix shareware CD |
| `tw2-sherrick/TW2_1020.ZIP` | TradeWars 2 v10.20 | Sherrick & Morris, c. 1990 (I.EXE 08-26-90; the other files re-dated 04-11-93). From thestardock.com |
| `tw2-sherrick/TW2_1114.ZIP` | TradeWars 2 v11.14 | Sherrick & Morris, Jun 1992. From thestardock.com |
| `tw2-sherrick/TW2-1120.ZIP` | TradeWars 2 v11.20 | Sherrick & Morris, 1993. From workbench.cadenhead.org |
| `tw2/SOURCE/` | TradeWars II/QuixPlus (Pascal) | WWIV chain source, program and data, 1986-88; the compiled TW2.COM runs emulated as `tw2-pascal` (see `tw2/README.md`) |
| `yankee-trader/YT10.ZIP` | Yankee Trader v1.0 | Alan Davenport, 1990 (formerly TradeWars 1000); QuickBASIC 3 |
| `yankee-trader/yt20.zip` | Yankee Trader v2.0 | Alan Davenport, Jul 1990 |
| `yankee-trader/yt31.zip` | Yankee Trader v3.1 | Alan Davenport, 1991 |
| `yankee-trader/yt32.zip` | Yankee Trader v3.2 | Alan Davenport, 1992 |
| `yankee-trader/YT36.ZIP` | Yankee Trader v3.6 | Alan Davenport, 1994 |
| `yankee-trader/yt28beta.zip` | Yankee Trader v2.8 beta | Alan Davenport, Sep 1990 (YT.EXE "Compiled 09/16/90"); 2018 repack with the files in `YT28/`, moved to the game root on install |
| `yankee-trader/yt30.zip` | Yankee Trader v3.0 | Alan Davenport, Aug 1991 (YT.EXE "Compiled 08/09/91"); 2018 repack with the files in `YT30/`, moved to the game root on install |
| `galactic-warzone/GALWAR61.ZIP` | Galactic Warzone v6.1 | Scott M. Baker, Jan 1990 |
| `galactic-warzone/galwar75.zip` | Galactic Warzone v7.5 | Scott M. Baker, Jul 1990 |
| `galactic-warzone/GALWAR76.ZIP` | Galactic Warzone v7.6 | Scott M. Baker, Aug 1990 |
| `galactic-empire/GALEMP62.ZIP` | Galactic Empire v6.2 | Allen Walker & Gerald Albion, Oct 1997 |
| `star-trader-1000/ST09B.ZIP` | Star Trader 1000 v0.9b | EasySoft shareware beta, 1994 |
| `ultimate-universe/UU204.ZIP` | Ultimate Universe v2.04 | Garth Bigelow / TopherSoft Engineering, Jan 1995 |
| `helpers/TWHELP40.ZIP` | Trade Wars Helper 4.0 (player's helper, `--helper twhelp40`) | Just FUN Software, Feb 1993; unregistered shareware, TW 1.03 only. From the BBS Toolkit CD on discmaster.textfiles.com (`doors_2/twhelp40.zip`) |
| `helpers/TWHELP56.ZIP` | Trade Wars Helper 5.6 (`--helper twhelp56`) | Just FUN Software, May 1993; unregistered shareware, TW 1.03 only. From the BBS Toolkit CD on discmaster.textfiles.com (`doors_2/twhelp56.zip`) |
| `helpers/TWHELP60.ZIP` | Trade Wars Helper 6.0 (`--helper twhelp60`) | Just FUN Software, Jun 1993; unregistered shareware, TW 1.03 only. From the BBS Toolkit CD on discmaster.textfiles.com (`doors_2/twhelp60.zip`) |
| `helpers/TWHELP72.ZIP` | Trade Wars Helper 7.2 (`--helper twhelp72`) | Just FUN Software, Nov 1993; unregistered shareware, TW 1.03 and (up to 3000 sectors) the 2.0 betas. From ShareWare OnLine Volume 3 (CMS Software, 1994) on discmaster.textfiles.com (`bbs_door/twhelp72.zip`) |
| `helpers/TWHELP83.ZIP` | Trade Wars Helper 8.3 (`--helper twhelp83`) | Just FUN Software, Jun 1994; unregistered shareware, TW 1.03 and 2.0. From CD ASCQ 16 (Sep 1994) on discmaster.textfiles.com (`vrac/twhelp83.zip`) |
| `helpers/TWHELP88.ZIP` | Trade Wars Helper 8.8 (`--helper twhelp88`) | Just FUN Software, May 1995; unregistered shareware, TW 1.03 and 2.0. From the 1999 Cave BBS file section on discmaster.textfiles.com (`tw2002/twhelp88.zip`) |
| `helpers/TWHELP90.ZIP` | Trade Wars Helper 9.0 (`--helper twhelp90`) | Just FUN Software, Nov 1995; unregistered shareware, TW 1.03 and 2.0. The shareware release is the inner `TWHSW90.ZIP`, unpacked at install. From CDRI Game Box Volume 1 (1996) on discmaster.textfiles.com (`012/twhelp90.zip`) |
| `tw2002/mods/*.zip` | Sysop add-ons for TW 1.03/1.03d (`--mods`) | From The Cave BBS's TW2002 file area, <http://cd.textfiles.com/cavebbsfiles/tw2002/> (same file names): `roamsd`, `fedfite1`, `portdef1`, `roguef10`, `rmsg1`, `crystl10`, `meteor`, `twrstk10`, `romulan2`, `hooman!2`, `tweve045`, `twmis085`. Unregistered shareware and freeware, 1992-93 |
| `tw2002/mods/twbank1/` | Galactic Bank Interest (`--mods twbank`) | BANK.EXE and BANK.DOC from `twbank1.arj` (sha256 `d074783ebf92b369fb24264f6ae6c172bab3f2066f68fc4653d0b8322f19db27`), same source; loose files because Go can't unpack ARJ |
| `tw2002/mods/warpfail/` | Warp Fail (`--mods warpfail`) | WARPFAIL.EXE and WARPFAIL.DOC from `warpfail.arj` (sha256 `626c6c379a8b4435b726e079ad0dcf76e61018d9a54c6e1eab212f3144212d0d`), as above |

## Wide beta 1: a warez repack

No clean copy of TradeWars 2002 v2.0 wide beta 1 is known. `tw2002/TW2002V2.ZIP`
(sha256 `a9be9b1f544fffdbaf82c5d9115c31ee33e6a4230cb0728c4a0694164bd9917b`,
from <https://discmaster.textfiles.com/file/43437/bbswarez-120610/2%20-%20BBS%20Doors/TW2002V2.ZIP>)
is a warez group's repack of it, kept byte-for-byte as history. It holds
Martech's original files (TWPGM.EXE, TWSUPP.EXE, README.WB1, ... dated
12-18/19-93) plus files the group added:

- `TWCRACK.COM`, `FIXBB.COM`, `TOP.COM`, `THE.EXE`, `LIVING.COM` (01-03/94,
  `TOP.COM` 12-07-93)
- `FILE_ID.DIZ`, `FILE_ID.OLD` (the group's descriptions)
- `TWINSTAL.BAT` (01-09-94) was edited by the group: it runs `FIXBB` and
  advertises the crack. tw does not run install batch files; it unpacks
  TWSUPP/TWPGM itself.

tw installs everything in the repack into the `2b1` game directory, as it
shipped, but never runs or applies the added programs: the game runs as
Martech shipped it. They are listed as tools (`tw tool --list --mode 2b1`)
for a sysop who wants to run one deliberately.

## Preserved, not embedded

`artifacts/` holds files kept as history but not embedded or installed:

| File | SHA-256 | Notes |
|---|---|---|
| `artifacts/2002D305.ZIP` | `5eac8f80147d3222b5aa429affbfcb241eb2904580bc737880ec1ccff01c0932` | TradeWars 2002 v3.05, DPMI build. Unsupported: its programs are 16-bit protected-mode (NE) executables run by Borland's RTM/DPMI16BI, which need a DPMI host |
| `artifacts/2002D308.ZIP` | `2e4c83435eb5d292483d015f52424a770ecb671ec5cf669f59bcdba288141004` | TradeWars 2002 v3.08, DPMI build. Unsupported, as above |
| `artifacts/2002V309-DPMI.ZIP` | `17fdbdbf553df3dbb383be74751249b0717b47a0b03f6fd111057bf7d2934bf4` | TradeWars 2002 v3.09, DPMI build (breakintochat). Unsupported, as above |
| `artifacts/2002V2B3.ARJ` | `7ef39870805b8e3bd3007709daf15cce8b0c3eb0b56c35c1364523c59aeb8b03` | TradeWars 2002 v2.0 wide beta 3 as distributed on breakintochat.com: a cracked sysop install (not Martech's archive). `2b3` plays from the clean `tw2002/2002V2B3.EXE` instead |
| `artifacts/yt34b10.zip` | `47df9daea97d2f0685f8e1bf5c706106b8c952132be33e3305efa1cb08c89712` | Yankee Trader v3.4 beta 10, 1993 (breakintochat). Not playable: YT.EXE exits with "ONLY REGISTERED SYSOPS CAN RUN BETA TEST COPIES!" without a registered sysop's YT.REG |
| `artifacts/YT36B2.ZIP` | `7e932a9e24c961dbdbd7abc8efa98c95d152a015198ca3282d080a96f7949f34` | Yankee Trader v3.6 beta 2, 1993 (breakintochat; its zip comment is a Synchronet BBS ad, and the Mad Hatter copy has identical files). Not playable, as above |
| `artifacts/YT36B14.ZIP` | `8372d11db74bfc684fffad4aac5566a15267570db7baa23d0bd8fc51522c4c3b` | Yankee Trader v3.6 beta 14, 1994 (breakintochat), an upgrade over beta 2 with no BRUN30.EXE. Not playable, as above |

## Player guides (`guides/`)

Guides written by players of TradeWars 2002 v1.03 and v1.03d, freely
distributed on BBSes and FidoNet, kept so the site can show them
(`/guides/`) instead of linking away. Package `archives/guides` lists
them with authors, dates and the SHA-256 of every file, and its tests
check each one. Only their text and documents are kept, as loose files
byte-for-byte as unpacked (some archives are ARJ, and some ship
programs); each archive's own SHA-256 is below. The Cave files are from
<http://cd.textfiles.com/cavebbsfiles/tw2002/> (same names).

| Files | From | Notes |
|---|---|---|
| `guides/iagowm11/` | `iagowm11.zip` (sha256 `685cf203d26f900193a04b4ab0d839e1e513debacdcda6a9f91fb5941f71806c`), Cave | Iago's War Manual v1.1, Jim Bianchi, Apr 1994, "for TradeWars 2002 v1.03 and v1.03d" |
| `guides/103dbugs/` | <http://textfiles.com/messages/103dbugs.txt>, `103dbug2.txt` to `103dbug4.txt` | 1.03D NP INFO #1-4, Stephen Whitis's FIDO echo posts of Mar 1994, #1 quoting Joel Downer's Top 14 Bugs |
| `guides/twbible1/` | `twbible1.zip` (sha256 `45f45390f3aff2da4d7b6d7d48bd268a0de59629117d4d7e1fcf749d316e8824`), Cave | The TradeWars 2002 Bible, Justin Curry, Oct 1993, "updated (103d only!) March 1994". A Windows Write file |
| `guides/twinfo/` | `twinfo.arj` (sha256 `cfa3fa7035ee1c9ef62b40ae77c4577f858db96dfb702ae8b8199bd1cb9ea083`), Cave | TWINTRO and TWTIPS, Frederick R. Polli, Jan 1992 |
| `guides/twtips12/` | `twtips12.zip` (sha256 `d370ed15fbf0862c09faa2311ff43d7e628c49a7cf5af658fe31229833e1c73b`), Cave | FIDO TradeWars echo answers, 1992. Supersedes `twinfo10.arj` (May 1992, sha256 `9083477ad91a03fb1144467b9072a7a3f9e489d0a368d56d46d39631ef6dd6de`), not kept: its files are all here, four of them revised, and its SHIPNAME member is damaged |
| `guides/compupgr/` | `compupgr.zip` (sha256 `269d80d42268c3ae62cfa6daa804b0f69da2028746973a2a8f5621ae6a6f601b`), Cave | COMPUPGR.DOC only (not the program or its Pascal source), Woody Weaver, Aug 1993 |
| `guides/twkiller/` | `twkiller.zip` (sha256 `d3877ac6e4e5fa6cf92fc2b1c5c42b353f4fdcfb52e54542b0f166259b651f63`), Cave | TWKILLER.TXT only (not the program or its sample universe), Ryan Gustafson, Aug 1993 |

Martech's own documents (TWINSTR.DOC, README.103 and the 1.03d patch's
103DNOTE.TXT) are read from `tw2002/2002V103.EXE` and
`tw2002/2002103D.ZIP`, not copied.
