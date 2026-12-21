// Package universes creates TradeWars universes (games), runs their Big
// Bang in the background, and keeps track of who plays in them.
package universes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/helpers"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/saves"
	"github.com/mrdon/twvault/twmp/internal/users"
	"github.com/mrdon/twvault/twmp/internal/victory"
)

// Statuses of a universe's Big Bang.
const (
	StatusNew     = "new"
	StatusBanging = "banging"
	StatusReady   = "ready"
	StatusFailed  = "failed"
)

// Visibilities.
const (
	Public = "public" // listed on Browse; anyone signed in may join
	Invite = "invite" // only people with the invite link
)

// Version is the only game version universes use.
const Version = "1.03d"

var (
	ErrNotFound = errors.New("no such game")
	ErrBadName  = errors.New("give the game a name of up to 40 characters")
	// ErrTooMany and ErrFull are shown to the player as they are.
	ErrTooMany = errors.New("you already have as many games as you can start; games nobody plays for a while are removed, which frees a slot")
	ErrFull    = errors.New("the server is full right now; try again in a few days, when idle games have been cleared out")
)

// Universe is one game.
type Universe struct {
	ID          string
	Name        string
	Description string
	ArtSeed     int
	Version     string
	OwnerKind   string
	OwnerID     string
	OwnerName   string
	Visibility  string
	Settings    settings.Values
	Ships       Ships
	Mods        []string
	// Fixes are the internal/tw103d/fixes IDs patched into the
	// universe's copy of the game: bug fixes, modes and backports.
	Fixes []string
	// AllowHelpers: the creator lets players play through a period
	// helper (helpers.List).
	AllowHelpers bool
	// AllowAssist: the creator lets Kelvin Helper, the built-in helper,
	// run beside players' direct calls.
	AllowAssist bool
	// RivalCloaks: the game's computer rivals may sleep cloaked.
	RivalCloaks  bool
	Status       string
	StatusDetail string
	InitialBlob  string
	CreatedAt    time.Time
	BangedAt     *time.Time
	LastActiveAt time.Time
	Members      int
	// TurnsThisWeek counts turns finished in the last 7 days: how much the
	// game is played, shown in Browse games like a video's views.
	TurnsThisWeek int
	// OnNow is the handle of whoever is taking a turn right now, if anyone.
	OnNow string
	// Saving: OnNow's session has ended, and the game is held only while
	// their call is saved (and the rivals play): they aren't on.
	Saving bool
	// Paused: the viewer's own call was suspended for a server restart
	// and waits for them (turns/suspend.go). Nobody is on it: Play picks
	// it up, and hanging up saves it as left.
	Paused bool
	// LastPlayer finished the latest turn, at LastPlayedAt ("" and nil
	// before anyone has played).
	LastPlayer   string
	LastPlayedAt *time.Time
	// Role is the asking user's role ("owner", "player"), "" if not a member.
	Role string
	// Helper is the asking member's stored choice of helper: a helpers
	// key, helpers.None, or "" if they haven't chosen (ChosenHelper).
	// It applies only while the game allows helpers.
	Helper string
	// TurnsLeft is the asking member's turns left (the game's daily
	// turns) as their last call ended; nil before a call has shown them.
	TurnsLeft *int
	// Preset is the presets key the creator started from ("" for none).
	Preset string
	// Victory is how the game is won (nil for games made before wins),
	// and EndedAt when it was won or settled. DaysPlayed counts the game
	// dates a member's call was saved on, the last LastDay: the game's
	// length counts those (victory.DaysUp).
	Victory    *victory.Rules
	EndedAt    *time.Time
	DaysPlayed int
	LastDay    *time.Time
	over       bool // by the database's clock, as turns judge it (overSQL)
	// Awaiting: the game has a result and waits for its owner to keep
	// playing or end it (victory.Choose); Over is true meanwhile.
	Awaiting bool
	// DayEnds is when the game's day ends (DayAtMidnight, DayAllDone),
	// with DayHours the deadline for DayAllDone. GameDay and DayStartedAt
	// are the day as last written down (see Today); DoneDay is the day
	// the asking member last finished (see DoneToday).
	DayEnds      string
	DayHours     int
	GameDay      *time.Time
	DayStartedAt *time.Time
	DoneDay      *time.Time
	// Turns is how the game hands out turns, fixed when it was made.
	Turns TurnMode
	// DayOffset is how many days the game's calendar was from the
	// host's at its last save (game.HostOffset, GameToday): negative
	// for a game set in CalendarYear.
	DayOffset int
	// AllowForward: the creator lets members fast forward a day
	// (docs/server.md, "Fast forward").
	AllowForward bool
}

// overSQL says whether universe u is over (victory.OverSQL): ended, its
// result waiting for the owner's choice, or it has played its length
// and the last day is over, unless the owner chose to play on. Every check uses the database's
// clock, so the page, joining and opening a turn never disagree about a
// game ending this minute.
var overSQL = victory.OverSQL("u", "now()")

// GameDayNumber is the game's day as the page can tell it (GameToday):
// the days played so far, and today once it is a new date.
func (u *Universe) GameDayNumber(now time.Time) int {
	return victory.DayNumber(u.DaysPlayed, u.LastDay, u.GameToday(now))
}

// Over reports whether the game has ended, as of when it was loaded.
func (u *Universe) Over() bool { return u.over }

// ChosenHelper is the helper the asking member has chosen ("" for
// none), with the default for one who hasn't (helpers.Chosen).
func (u *Universe) ChosenHelper() string { return helpers.Chosen(u.Helper, u.AllowAssist) }

// PlayHelper is the helper the asking member plays through: their
// choice, if the game allows helpers.
func (u *Universe) PlayHelper() string {
	if !u.AllowHelpers {
		return ""
	}
	return u.ChosenHelper()
}

// OwnedBy reports whether the user owns the universe.
func (u *Universe) OwnedBy(userID string) bool {
	return u.OwnerKind == "user" && u.OwnerID == userID
}

// Spec is what the creator chooses.
type Spec struct {
	Name        string
	Description string
	Visibility  string
	Settings    settings.Values
	Ships       Ships
	Mods        []string
	// Fixes are the bug fixes to patch into the game (fixes.IDs()
	// for all of them, as the form starts).
	Fixes []string
	// Backports are later versions' behaviours to patch in (of kind
	// fixes.Backport); none unless chosen.
	Backports []string
	// AllowHelpers lets players play through a period helper.
	AllowHelpers bool
	// AllowAssist lets Kelvin Helper, the built-in helper, run.
	AllowAssist bool
	// RivalCloaks lets the game's computer rivals sleep cloaked.
	RivalCloaks bool
	// NoForward turns fast forward off (Universe.AllowForward); a
	// negative so a Spec's zero value keeps the default, on.
	NoForward bool
	// Preset is the presets key the settings started from, if any: kept
	// so Browse games can say what the game is like.
	Preset string
	// Victory is how the game is won and how long it lasts; nil for a
	// game with neither.
	Victory *victory.Rules
	// Turns is how turns come; the zero value is classic.
	Turns TurnMode
	// PortTrades shows ports' trades in sector displays (PortTrades).
	PortTrades bool
	// Rivals are the game's computer rivals, fixed at creation.
	Rivals []Rival
	// DayEnds is when the game's day ends (DayAtMidnight, DayAllDone; ""
	// is midnight). A rolling game's day ends at midnight.
	DayEnds string
}

// Check validates the spec, trimming the name.
func (s *Spec) Check(catalog mods.Catalog) error {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" || utf8.RuneCountInString(s.Name) > 40 {
		return ErrBadName
	}
	if err := checkDescription(&s.Description); err != nil {
		return err
	}
	if s.Visibility != Public && s.Visibility != Invite {
		return errors.New("choose who can find the game")
	}
	switch s.DayEnds {
	case "", DayAtMidnight:
	case DayAllDone:
		if s.Turns.Rolling() {
			return ErrRollingDay
		}
	default:
		return ErrBadDay
	}
	if err := s.Settings.Validate(); err != nil {
		return err
	}
	if err := s.Ships.Check(); err != nil {
		return err
	}
	// Each list takes its own kind; the modes' own choices decide those.
	for _, l := range []struct {
		kind fixes.Kind
		what string
		ids  []string
	}{{fixes.BugFix, "bug fix", s.Fixes}, {fixes.Backport, "backport", s.Backports}} {
		for _, id := range l.ids {
			if fixes.KindOf(id) != l.kind {
				return fmt.Errorf("unknown %s %q", l.what, id)
			}
		}
	}
	if err := s.Turns.Check(); err != nil {
		return err
	}
	if err := CheckRivals(s.Rivals); err != nil {
		return err
	}
	if s.Victory != nil {
		if err := s.Victory.Check(); err != nil {
			return err
		}
	}
	for _, m := range s.Mods {
		if _, ok := catalog.Lookup(m); !ok {
			return fmt.Errorf("unknown add-on %q", m)
		}
	}
	return catalog.Check(s.Mods)
}

// checkLimits refuses a new game past the per-user or server-wide cap
// (0 means no limit).
func checkLimits(ctx context.Context, db users.DB, ownerID string, perUser, total int) error {
	var mine, all int
	err := db.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE owner_kind = 'user' AND owner_id::text = $1), count(*)
		FROM universes`, ownerID).Scan(&mine, &all)
	if err != nil {
		return err
	}
	if perUser > 0 && mine >= perUser {
		return ErrTooMany
	}
	if total > 0 && all >= total {
		return ErrFull
	}
	return nil
}

// insert creates the universe with its owner as the first member.
func insert(ctx context.Context, db users.DB, ownerID string, s Spec) (string, error) {
	var id string
	dayEnds := s.DayEnds
	if dayEnds == "" {
		dayEnds = DayAtMidnight
	}
	err := db.QueryRow(ctx, `WITH u AS (
			INSERT INTO universes (name, version, owner_kind, owner_id, created_by, visibility, settings, ships, mods, description, allow_helpers, preset, fixes,
				victory, allow_assist, turn_mode, bank_days, grant_hours, day_ends, day_started_at, allow_forward, rival_cloaks)
			VALUES ($1, $2, 'user', $3, $3, $4, $5, $6, $7, $8, $9, $10, $11,
				$12, $13,
				$14, $15, $16, $17, CASE WHEN $17 = 'all_done' THEN now() END, $18, $19) RETURNING id)
		INSERT INTO universe_members (universe_id, user_id, role)
			SELECT id, $3, 'owner' FROM u RETURNING universe_id`,
		s.Name, Version, ownerID, s.Visibility, s.Settings, s.Ships, s.Mods, s.Description, s.AllowHelpers, s.Preset,
		// The modes' patches go in with the fixes: Bang applies them all.
		s.patches(),
		s.Victory, s.AllowAssist, s.Turns.Mode, s.Turns.BankDays, s.Turns.GrantHours, dayEnds, !s.NoForward, s.RivalCloaks).Scan(&id)
	return id, err
}

var selectUniverse = `SELECT u.id, u.name, u.description, u.art_seed, u.version, u.owner_kind, u.owner_id,
		coalesce(o.handle, ''), u.visibility, u.settings, u.ships, u.mods, u.status, u.status_detail,
		coalesce(u.initial_blob, ''), u.created_at, u.banged_at, u.last_active_at,
		(SELECT count(*) FROM universe_members m WHERE m.universe_id = u.id),
		(SELECT count(*) FROM universe_turn_log t WHERE t.universe_id = u.id AND t.ended_at > now() - interval '7 days'),
		coalesce((SELECT role FROM universe_members m WHERE m.universe_id = u.id AND m.user_id::text = $1), ''),
		coalesce((SELECT h.handle FROM universe_turns t JOIN users h ON h.id = t.user_id
			WHERE t.universe_id = u.id AND t.expires_at > now()), ''),
		coalesce((SELECT t.phase = 'saving' FROM universe_turns t
			WHERE t.universe_id = u.id AND t.expires_at > now()), false),
		coalesce((SELECT t.suspended_at IS NOT NULL AND t.user_id::text = $1 FROM universe_turns t
			WHERE t.universe_id = u.id AND t.expires_at > now()), false),
		coalesce(lp.handle, ''), lp.last_played_at, u.allow_helpers, u.allow_assist,
		coalesce((SELECT helper FROM universe_members m WHERE m.universe_id = u.id AND m.user_id::text = $1), ''),
		(SELECT turns_left FROM universe_members m WHERE m.universe_id = u.id AND m.user_id::text = $1), u.preset, u.fixes,
		u.victory, u.ended_at, u.days_played, u.last_day, ` + overSQL + `, ` + victory.AwaitingSQL("u") + `,
		u.day_ends, u.day_hours, u.game_day, u.day_started_at,
		(SELECT done_day FROM universe_members m WHERE m.universe_id = u.id AND m.user_id::text = $1),
		u.turn_mode, u.bank_days, u.grant_hours, u.day_offset, u.allow_forward, u.rival_cloaks
	FROM universes u LEFT JOIN users o ON u.owner_kind = 'user' AND o.id = u.owner_id
	LEFT JOIN LATERAL (SELECT h.handle, m.last_played_at FROM universe_members m JOIN users h ON h.id = m.user_id
		WHERE m.universe_id = u.id AND m.last_played_at IS NOT NULL
		ORDER BY m.last_played_at DESC LIMIT 1) lp ON true `

func scan(r pgx.CollectableRow) (*Universe, error) {
	u := &Universe{}
	err := r.Scan(&u.ID, &u.Name, &u.Description, &u.ArtSeed, &u.Version, &u.OwnerKind, &u.OwnerID, &u.OwnerName, &u.Visibility,
		&u.Settings, &u.Ships, &u.Mods, &u.Status, &u.StatusDetail, &u.InitialBlob, &u.CreatedAt, &u.BangedAt,
		&u.LastActiveAt, &u.Members, &u.TurnsThisWeek, &u.Role, &u.OnNow, &u.Saving, &u.Paused, &u.LastPlayer, &u.LastPlayedAt,
		&u.AllowHelpers, &u.AllowAssist, &u.Helper, &u.TurnsLeft, &u.Preset, &u.Fixes, &u.Victory, &u.EndedAt, &u.DaysPlayed, &u.LastDay, &u.over, &u.Awaiting,
		&u.DayEnds, &u.DayHours, &u.GameDay, &u.DayStartedAt, &u.DoneDay,
		&u.Turns.Mode, &u.Turns.BankDays, &u.Turns.GrantHours, &u.DayOffset, &u.AllowForward, &u.RivalCloaks)
	return u, err
}

// Get returns a universe as seen by viewerID (for Role).
func Get(ctx context.Context, db users.DB, id, viewerID string) (*Universe, error) {
	rows, err := db.Query(ctx, selectUniverse+`WHERE u.id = $2`, viewerID, id)
	if err != nil {
		return nil, err
	}
	u, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

// Mine lists the universes a user belongs to, newest first.
func Mine(ctx context.Context, db users.DB, userID string) ([]*Universe, error) {
	rows, err := db.Query(ctx, selectUniverse+`
		WHERE EXISTS (SELECT 1 FROM universe_members m WHERE m.universe_id = u.id AND m.user_id::text = $1)
		ORDER BY u.last_active_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// PublicList lists public universes that are ready to play, newest first.
func PublicList(ctx context.Context, db users.DB, viewerID string, limit int) ([]*Universe, error) {
	rows, err := db.Query(ctx, selectUniverse+`
		WHERE u.visibility = 'public' AND u.status = 'ready'
		ORDER BY u.created_at DESC LIMIT $2`, viewerID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// Search lists every universe for the sysop console, most recently
// active first, filtered by game name or owner handle.
func Search(ctx context.Context, db users.DB, q string, limit, offset int) ([]*Universe, error) {
	rows, err := db.Query(ctx, selectUniverse+`
		WHERE $2 = '' OR u.name ILIKE '%' || $2 || '%' OR o.handle ILIKE '%' || $2 || '%'
		ORDER BY u.last_active_at DESC LIMIT $3 OFFSET $4`, "", strings.TrimSpace(q), limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scan)
}

// Join adds the user as a player. Joining twice is harmless.
// A game that has ended takes no one new: ErrOver.
func Join(ctx context.Context, db users.DB, universeID, userID string) error {
	// A rival with the player's trader name would be their trader too:
	// the game knows traders only by name.
	var over, named bool
	err := db.QueryRow(ctx, `WITH j AS (INSERT INTO universe_members (universe_id, user_id, role)
			SELECT u.id, $2, 'player' FROM universes u WHERE u.id = $1 AND NOT `+overSQL+`
				AND NOT EXISTS (SELECT 1 FROM universe_rivals r
					WHERE r.universe_id = u.id AND lower(r.name) = lower(trader_name_of($2)))
			ON CONFLICT DO NOTHING RETURNING universe_id),
		a AS (UPDATE universes SET last_active_at = now() WHERE id IN (SELECT universe_id FROM j))
		SELECT `+overSQL+`,
			NOT EXISTS (SELECT 1 FROM universe_members m WHERE m.universe_id = u.id AND m.user_id = $2)
			AND EXISTS (SELECT 1 FROM universe_rivals r
				WHERE r.universe_id = u.id AND lower(r.name) = lower(trader_name_of($2)))
		FROM universes u WHERE u.id = $1`, universeID, userID).Scan(&over, &named)
	switch {
	case err == nil && over:
		err = ErrOver
	case err == nil && named:
		err = ErrRivalNamed
	}
	return err
}

// ErrOver is joining a game that has ended.
var ErrOver = errors.New("this game is over")

// MaxDescription is the longest description, in characters: enough for
// a pitch, short enough to fit a card in Browse games.
const MaxDescription = 300

// ErrBadDescription is a description over MaxDescription.
var ErrBadDescription = fmt.Errorf("keep the description under %d characters", MaxDescription)

func checkDescription(d *string) error {
	*d = strings.TrimSpace(strings.ReplaceAll(*d, "\r\n", "\n"))
	if utf8.RuneCountInString(*d) > MaxDescription {
		return ErrBadDescription
	}
	return nil
}

// SetListing changes how the game shows in Browse games: its name and
// description.
func SetListing(ctx context.Context, db users.DB, id, name, description string) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return ErrBadName
	}
	if err := checkDescription(&description); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE universes SET name = $2, description = $3 WHERE id = $1`, id, name, description)
	return err
}

// NextArt moves the game on to its next generated picture.
func NextArt(ctx context.Context, db users.DB, id string) error {
	_, err := db.Exec(ctx, `UPDATE universes SET art_seed = art_seed + 1 WHERE id = $1`, id)
	return err
}

// ArtPath is the URL of the game's picture.
func (u *Universe) ArtPath() string {
	if u.ArtSeed == 0 {
		return "/art/" + u.ID + ".svg"
	}
	return fmt.Sprintf("/art/%s-%d.svg", u.ID, u.ArtSeed)
}

// SetVisibility changes who can find the universe.
func SetVisibility(ctx context.Context, db users.DB, id, vis string) error {
	if vis != Public && vis != Invite {
		return errors.New("bad visibility")
	}
	_, err := db.Exec(ctx, `UPDATE universes SET visibility = $2 WHERE id = $1`, id, vis)
	return err
}

// NewInvite makes a fresh invite token for the universe, turning off the
// previous link.
func NewInvite(ctx context.Context, db users.DB, id string) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(b)
	tag, err := db.Exec(ctx, `UPDATE universes SET invite_hash = $2, invite_token = $3 WHERE id = $1`, id, hashToken(tok), tok)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", ErrNotFound
	}
	return tok, nil
}

// ByInvite finds the universe an invite token is for.
func ByInvite(ctx context.Context, db users.DB, token, viewerID string) (*Universe, error) {
	if token == "" || len(token) > 100 {
		return nil, ErrNotFound
	}
	rows, err := db.Query(ctx, selectUniverse+`WHERE u.invite_hash = $2`, viewerID, hashToken(token))
	if err != nil {
		return nil, err
	}
	u, err := pgx.CollectExactlyOneRow(rows, scan)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func hashToken(tok string) []byte {
	h := sha256.Sum256([]byte(tok))
	return h[:]
}

func setStatus(ctx context.Context, db users.DB, id, status, detail string) error {
	_, err := db.Exec(ctx, `UPDATE universes SET status = $2, status_detail = $3 WHERE id = $1`, id, status, detail)
	return err
}

// offset, if known, is the new game's game.HostOffset, so the page and
// the first call's helper tell its date (GameToday) before any save.
// The Big Bang is the game's first save (package saves), which loading
// starts the game over from.
func setReady(ctx context.Context, db beginner, id, blobKey string, offset *int) error {
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE universes SET status = 'ready', status_detail = '',
			initial_blob = $2, banged_at = now(), last_active_at = now(), day_offset = coalesce($3, day_offset)
			WHERE id = $1`, id, blobKey, offset); err != nil {
			return err
		}
		return saves.Record(ctx, tx, saves.Saved{UniverseID: id, Key: blobKey, Kind: saves.Bang})
	})
}

// beginner starts transactions: a pool.
type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// pending lists universes whose Big Bang hasn't finished: new ones, and
// ones a restart cut off part way.
func pending(ctx context.Context, db users.DB) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT id::text FROM universes WHERE status IN ('new', 'banging') ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
