package events

// The typed events of the stream, version 1. docs/events.md is the
// specification; these structs must match it field for field. Change
// the document first, and bump Version on any breaking change.

// Version is the schema version every line carries as "v".
const Version = 1

// Event is one line of the stream.
type Event interface {
	header() *Header
}

// Header is the envelope every event has.
type Header struct {
	V    int    `json:"v"`
	T    int64  `json:"t"` // milliseconds since the stream started
	Type string `json:"type"`
}

func (h *Header) header() *Header { return h }

// Event types.
const (
	TypeStart  = "start"
	TypeExit   = "exit"
	TypeTurn   = "turn"
	TypeOpen   = "open"
	TypeClose  = "close"
	TypeRead   = "read"
	TypeWrite  = "write"
	TypeLock   = "lock"
	TypeUnlock = "unlock"
	TypeStatus = "status"
	TypeSector = "sector"
	TypePort   = "port"
	TypeTrade  = "trade"
	TypeMsg    = "msg"
	TypeNotice = "notice"
	TypeError  = "error"
	// Written after a turn's L2 events: the turn is complete.
	TypeTurnEnd   = "turn_end"
	TypeConfirm   = "confirm"
	TypePlanet    = "planet"
	TypeDeploy    = "deploy"
	TypeBuy       = "buy"
	TypeScan      = "scan"
	TypeCombat    = "combat"
	TypeCourse    = "course"
	TypeEncounter = "encounter"
	TypeBank      = "bank"
	TypeNews      = "news"
	TypeRankings  = "rankings"
	TypeSend      = "send"  // input channel command, see docs/events.md
	TypeAbort     = "abort" // input channel command: drop queued sends
	TypeDo        = "do"    // input channel command: a named action
	TypeDone      = "done"  // the end of a named action
)

// Start is the first event: which game and who is playing.
type Start struct {
	Header
	Game    string `json:"game"`    // "tw2002"
	Version string `json:"version"` // twvault's version ID, e.g. "1.03d"
	Player  string `json:"player"`  // the BBS user name the game was given
	Node    int    `json:"node"`
	Raw     bool   `json:"raw"` // L0 file events are included
}

// Exit is the last event.
type Exit struct {
	Header
}

// File is an L0 file event (open, close, read, write, lock, unlock).
// Only written when the stream is raw: it shows data the player was
// never shown.
type File struct {
	Header
	File      string `json:"file"`
	Handle    *int   `json:"handle,omitempty"`    // open, close
	Off       *int64 `json:"off,omitempty"`       // read, write, lock, unlock
	Len       *int64 `json:"len,omitempty"`       // read, write, lock, unlock
	Data      string `json:"data,omitempty"`      // read, write: hex
	Truncated bool   `json:"truncated,omitempty"` // data holds only MaxData bytes
}

// Turn is an L1 event: one exchange between player and game.
type Turn struct {
	Header
	Seq       int64    `json:"seq"`
	Keys      string   `json:"keys"`   // sent since the previous turn
	Out       string   `json:"out"`    // printed since, ANSI kept
	Text      string   `json:"text"`   // Out with ANSI stripped
	Screen    []string `json:"screen"` // the rendered screen at the wait
	Cursor    [2]int   `json:"cursor"` // [row, col], 0-based
	Prompt    Prompt   `json:"prompt"`
	InReplyTo string   `json:"in_reply_to,omitempty"` // a send's id
}

// TurnEnd follows a turn's L2 events: nothing more comes for the turn.
type TurnEnd struct {
	Header
	Seq int64 `json:"seq"`
}

// Prompt is what the game is waiting for.
type Prompt struct {
	Kind string `json:"kind"`
	Line string `json:"line"` // the cursor's row, up to the cursor
}

// Prompt kinds.
const (
	PromptCommand    = "command"
	PromptComputer   = "computer"
	PromptCIM        = "cim"
	PromptPortHaggle = "port_haggle"
	PromptPlanet     = "planet"
	PromptCitadel    = "citadel"
	PromptStardock   = "stardock"
	PromptCorp       = "corp"
	PromptYesNo      = "yes_no"
	PromptNumber     = "number"
	PromptText       = "text"
	PromptPause      = "pause"
	PromptMenu       = "menu"
	PromptUnknown    = "unknown"
)

// PromptKinds lists every prompt kind.
var PromptKinds = []string{PromptCommand, PromptComputer, PromptCIM, PromptPortHaggle,
	PromptPlanet, PromptCitadel, PromptStardock, PromptCorp, PromptYesNo, PromptNumber,
	PromptText, PromptPause, PromptMenu, PromptUnknown}

// Sources of an L2 event.
const (
	SourceText = "text" // parsed from what the game printed
	SourceFile = "file" // decoded from the game's own data file I/O
	SourceCIM  = "cim"  // parsed from the computer interrogation mode
)

// L2 is the part every semantic (L2) event has.
type L2 struct {
	Header
	Seq    int64  `json:"seq"` // the turn it came from
	Source string `json:"source"`
}

func (l *L2) l2() *L2 { return l }

// Semantic is an L2 event.
type Semantic interface {
	Event
	l2() *L2
}

// Status is the player's own state. Pointer fields are absent when the
// source does not know them (a version may not have the concept).
type Status struct {
	L2
	Trader       string      `json:"trader,omitempty"`
	Rank         string      `json:"rank,omitempty"`
	Ship         string      `json:"ship,omitempty"`
	ShipType     string      `json:"ship_type,omitempty"`
	Sector       *int        `json:"sector,omitempty"`
	Turns        *int        `json:"turns,omitempty"`
	Credits      *int64      `json:"credits,omitempty"`
	Holds        *int        `json:"holds,omitempty"`
	HoldsEmpty   *int        `json:"holds_empty,omitempty"`
	Cargo        *Cargo      `json:"cargo,omitempty"`
	Colonists    *int        `json:"colonists,omitempty"`
	Fighters     *int        `json:"fighters,omitempty"`
	Shields      *int        `json:"shields,omitempty"`
	Alignment    *int        `json:"alignment,omitempty"`
	Experience   *int        `json:"experience,omitempty"`
	Corp         *int        `json:"corp,omitempty"`
	TimesBlownUp *int        `json:"times_blown_up,omitempty"`
	Gear         *Gear       `json:"gear,omitempty"`
	ShipLimits   *ShipLimits `json:"ship_limits,omitempty"`
}

// ShipLimits is what the player's class of ship can carry.
type ShipLimits struct {
	Holds             int  `json:"holds"`
	Fighters          int  `json:"fighters"`
	Shields           int  `json:"shields"`
	Mines             int  `json:"mines"`
	Beacons           int  `json:"beacons"`
	GenesisTorpedoes  int  `json:"genesis_torpedoes"`
	FightersPerAttack int  `json:"fighters_per_attack"`
	HoloScanner       bool `json:"holo_scanner"`
	PlanetScanner     bool `json:"planet_scanner"`
	TransWarp         bool `json:"transwarp"`
}

// Gear is the ship's equipment beyond holds, fighters and shields.
type Gear struct {
	Mines            int    `json:"mines"`
	Beacons          int    `json:"beacons"`
	GenesisTorpedoes int    `json:"genesis_torpedoes"`
	EtherProbes      int    `json:"ether_probes"`
	AtomicDetonators int    `json:"atomic_detonators"`
	Corbomite        int    `json:"corbomite"`
	Cloaks           int    `json:"cloaks"`
	MineDisruptors   int    `json:"mine_disruptors"`
	Scanner          string `json:"scanner,omitempty"` // long range: density, holo
	PsychicProbe     bool   `json:"psychic_probe"`
	PlanetScanner    bool   `json:"planet_scanner"`
}

// Cargo is holds of each product.
type Cargo struct {
	FuelOre   int `json:"fuel_ore"`
	Organics  int `json:"organics"`
	Equipment int `json:"equipment"`
}

// Sector is a sector as the game displayed it.
type Sector struct {
	L2
	SectorView
	Warps    []int    `json:"warps"`
	Unparsed []string `json:"unparsed,omitempty"` // lines not understood
}

// SectorView is what a sector display shows, warps aside: a sector
// event's fields, and those of a holo scan or probe's sighting.
type SectorView struct {
	Sector     int          `json:"sector"`
	Cluster    string       `json:"cluster,omitempty"` // "The Federation"
	Unexplored bool         `json:"unexplored,omitempty"`
	Beacon     string       `json:"beacon,omitempty"`
	Port       *PortSummary `json:"port,omitempty"`
	// PortDestroyed: the display warned of a destroyed port's debris.
	PortDestroyed bool      `json:"port_destroyed,omitempty"`
	Planets       []Planet  `json:"planets,omitempty"`
	Traders       []Trader  `json:"traders,omitempty"`
	Ships         []Trader  `json:"ships,omitempty"` // unmanned
	Fighters      *Deployed `json:"fighters,omitempty"`
	Mines         *Deployed `json:"mines,omitempty"`
	NavHaz        *int      `json:"nav_haz,omitempty"` // percent
}

// PortSummary is a port as listed in a sector display.
type PortSummary struct {
	Name  string `json:"name"`
	Class int    `json:"class"`
	Trade string `json:"trade,omitempty"` // "BBS": buys/sells fuel, org, equ
}

// Planet is a planet in a sector display.
type Planet struct {
	Name  string `json:"name"`
	Class string `json:"class,omitempty"` // "M"
}

// Trader is a ship in a sector display.
type Trader struct {
	Name     string `json:"name"`
	Kind     string `json:"kind,omitempty"` // absent: a player; "ferrengi", "alien", "federal"
	Rank     string `json:"rank,omitempty"` // the title before the name
	Corp     *int   `json:"corp,omitempty"`
	Ship     string `json:"ship,omitempty"`
	ShipType string `json:"ship_type,omitempty"`
	Fighters *int   `json:"fighters,omitempty"`
}

// Deployed is fighters or mines left in a sector.
type Deployed struct {
	Count int    `json:"count"`
	Owner string `json:"owner,omitempty"` // "yours", a trader or corp
	Mode  string `json:"mode,omitempty"`  // fighters: "defensive"...
}

// Port is a port's trade report.
type Port struct {
	L2
	Sector   *int      `json:"sector,omitempty"`
	Name     string    `json:"name"`
	Class    *int      `json:"class,omitempty"`
	Products []Product `json:"products"`
}

// Product is one line of a port report.
type Product struct {
	Product string `json:"product"` // fuel_ore, organics, equipment
	Status  string `json:"status"`  // buying, selling
	Amount  int    `json:"amount"`
	Percent int    `json:"percent"`
	OnBoard *int   `json:"on_board,omitempty"`
}

// Trade is a step of trading one product at a port.
type Trade struct {
	L2
	Step       string `json:"step"`    // quantity, offer, done, failed
	Product    string `json:"product"` // fuel_ore, organics, equipment
	Side       string `json:"side"`    // the player's: buy, sell
	Sector     *int   `json:"sector,omitempty"`
	Port       string `json:"port,omitempty"`
	Available  *int   `json:"available,omitempty"` // quantity: the port trades up to
	OnBoard    *int   `json:"on_board,omitempty"`  // quantity
	Default    *int   `json:"default,omitempty"`   // quantity: what Enter answers
	Quantity   *int   `json:"quantity,omitempty"`  // offer, done, failed
	Price      *int64 `json:"price,omitempty"`     // offer: the port's; done: paid or received
	Counter    *int64 `json:"counter,omitempty"`   // the player's offer this step answers
	Final      bool   `json:"final,omitempty"`     // offer: the port's final offer
	Experience *int   `json:"experience,omitempty"`
	Text       string `json:"text,omitempty"` // what the port said
}

// Trade steps.
const (
	TradeQuantity = "quantity"
	TradeOffer    = "offer"
	TradeDone     = "done"
	TradeFailed   = "failed"
)

// Msg is a message from another player or the game.
type Msg struct {
	L2
	Channel string `json:"channel"` // fedcomm, subspace, hail, private, system
	From    string `json:"from,omitempty"`
	Body    string `json:"body"`
}

// Notice is something that happened to the player.
type Notice struct {
	L2
	Kind    string `json:"kind"` // open-ended, see docs/events.md
	Text    string `json:"text"` // the line(s) it was read from
	Sector  *int   `json:"sector,omitempty"`
	Who     string `json:"who,omitempty"`
	Count   *int   `json:"count,omitempty"`
	Planet  string `json:"planet,omitempty"`
	Product string `json:"product,omitempty"`
}

// Confirm is a question the game asks before an action against someone
// else, or one that cannot be undone.
type Confirm struct {
	L2
	Action string `json:"action"` // attack_ship, deploy_fighters...
	Answer string `json:"answer"` // yes_no, number
	Cancel string `json:"cancel"` // keys that back out
	Sector *int   `json:"sector,omitempty"`
	Who    string `json:"who,omitempty"`
	Ship   string `json:"ship,omitempty"`
	Planet string `json:"planet,omitempty"`
	Max    *int   `json:"max,omitempty"`
	Text   string `json:"text"` // the prompt line
}

// PlanetInfo is a planet's display.
type PlanetInfo struct {
	L2
	Number    int          `json:"number"`
	Sector    int          `json:"sector"`
	Name      string       `json:"name"`
	Class     string       `json:"class,omitempty"`
	ClassName string       `json:"class_name,omitempty"`
	CreatedBy string       `json:"created_by,omitempty"`
	Owner     string       `json:"owner,omitempty"`
	Products  []PlanetItem `json:"products"`
	Fighters  *PlanetItem  `json:"fighters,omitempty"`
	// The citadel (registered games), when the display shows one:
	// its level, the credits in its treasury, and what is under
	// construction with the days left (schema_planet.go).
	Citadel   *int   `json:"citadel,omitempty"`
	Treasury  *int64 `json:"treasury,omitempty"`
	Building  string `json:"building,omitempty"`
	BuildDays *int   `json:"build_days,omitempty"`
}

// PlanetItem is a line of a planet display.
type PlanetItem struct {
	Product   string `json:"product,omitempty"`   // absent for fighters
	Colonists *int   `json:"colonists,omitempty"` // absent for fighters
	Daily     int    `json:"daily"`
	Amount    int    `json:"amount"`
	OnBoard   int    `json:"on_board"`
}

// Deploy is fighters or mines the player left in a sector.
type Deploy struct {
	L2
	Item    string `json:"item"` // fighters, mines
	Sector  *int   `json:"sector,omitempty"`
	Count   int    `json:"count"`
	Mode    string `json:"mode,omitempty"`
	OnBoard *int   `json:"on_board,omitempty"`
}

// Buy is ship equipment the player bought.
type Buy struct {
	L2
	Item    string `json:"item"`
	Count   int    `json:"count"`
	Price   *int64 `json:"price,omitempty"`
	Credits *int64 `json:"credits,omitempty"`
}

// Scan is sectors seen from afar.
type Scan struct {
	L2
	Kind    string       `json:"kind"` // density, holo, probe
	Sectors []ScanSector `json:"sectors"`
}

// ScanSector is one sector of a scan.
type ScanSector struct {
	SectorView
	Density   *int  `json:"density,omitempty"`
	WarpCount *int  `json:"warp_count,omitempty"`
	Anomaly   *bool `json:"anomaly,omitempty"`
}

// Combat is the result of the player's attack.
type Combat struct {
	L2
	Who       string `json:"who,omitempty"`
	Port      string `json:"port,omitempty"` // a port attacked
	Sector    *int   `json:"sector,omitempty"`
	Sent      *int   `json:"sent,omitempty"`
	Lost      int    `json:"lost"`
	Left      *int   `json:"left,omitempty"`
	Killed    *int   `json:"killed,omitempty"`
	EnemyLeft *int   `json:"enemy_left,omitempty"`
	Text      string `json:"text"`
}

// Course is a route the game plotted.
type Course struct {
	L2
	From int   `json:"from"`
	To   int   `json:"to"`
	Path []int `json:"path"` // from and to included
}

// Encounter is enemy fighters stopping the player's ship, or a ship
// (a Ferrengi) hailing it.
type Encounter struct {
	L2
	Sector   *int   `json:"sector,omitempty"`
	Who      string `json:"who,omitempty"`
	Kind     string `json:"kind,omitempty"`      // absent: fighters; "ship": a ship hails the player
	Ship     string `json:"ship,omitempty"`      // kind ship: its name
	ShipType string `json:"ship_type,omitempty"` // kind ship: its type
	Fighters *int   `json:"fighters,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Own      *int   `json:"own,omitempty"`
	Toll     *int   `json:"toll,omitempty"`
}

// Bank is a Galactic Bank transaction or balance.
type Bank struct {
	L2
	Action  string `json:"action"` // deposit, withdraw, balance
	Amount  *int64 `json:"amount,omitempty"`
	Balance *int64 `json:"balance,omitempty"`
}

// News is an entry of the game's public news, which the game shows
// every player (1.03d: the Daily Journal at login).
type News struct {
	L2
	Kind string `json:"kind,omitempty"` // see docs/events.md; absent when not recognised
	Date string `json:"date,omitempty"` // the day it is news for, as the game wrote it
	Who  string `json:"who,omitempty"`  // the trader it is about, when known
	// Planet is the planet's name, for planet_destroyed.
	Planet string `json:"planet,omitempty"`
	Text   string `json:"text"`
}

// Rankings is the game's trader rankings, which any player can list.
type Rankings struct {
	L2
	Traders []Ranked `json:"traders"`
}

// Ranked is one trader of the rankings, in the game's order.
type Ranked struct {
	Rank       int    `json:"rank"` // 1 is first
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"` // when listed by titles
	Experience *int   `json:"experience,omitempty"`
	Alignment  *int   `json:"alignment,omitempty"`
	Corp       *int   `json:"corp,omitempty"` // absent: not in a corporation
	Ship       string `json:"ship,omitempty"` // the ship's type
}

// Send is an input channel command: keys to type for the player. It is
// read from the channel, not written to the stream.
type Send struct {
	Type string `json:"type"` // "send"
	ID   string `json:"id,omitempty"`
	Keys string `json:"keys"` // UTF-8; each character must be in CP437
	// WaitFor, if set, holds the send until the game waits at a prompt
	// of one of these kinds (the JSON may give one kind as a string).
	WaitFor []string `json:"wait_for,omitempty"`
	// TimeoutMS, if set, fails the send with an error event when it is
	// still queued this many milliseconds after it was accepted.
	TimeoutMS int `json:"timeout_ms,omitempty"`
}

// CmdError reports an input channel command that was rejected or never
// carried out.
type CmdError struct {
	Header
	ID    string `json:"id,omitempty"`   // the command's id, when it had one
	Error string `json:"error"`          // why
	Line  string `json:"line,omitempty"` // a malformed line as read, cut to 200 bytes
}

// Ptr returns a pointer to v, for the optional fields.
func Ptr[T any](v T) *T { return &v }
