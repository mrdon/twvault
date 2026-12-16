package saves

// What a save keeps of the database beside its snapshot blob: the
// game's timeline as it stood, which a load puts back. The game's files
// (traders, sectors, the rivals' memories in .twmp/bots) are all in the
// blob; these are what twmp keeps about them in Postgres. Anything new
// that moves with the game's timeline must be added to both statements
// (docs/server.md, "Saves").
//
// Not kept, on purpose: the game's settings and listing (the owner's
// choices, not the timeline), members joining or leaving, the call log
// and replays (history: what happened stays watchable), a rival's last
// failure (it sits out by real time, an operational matter), and the
// players' own work that isn't the game's (scripts, the helper's look).
//
// Times: a load also moves the clocks that run on real time by the time
// since the save (load.go, timeSQL), so the game resumes as it was.

// captureSQL builds the state for universe $1.
const captureSQL = `SELECT jsonb_build_object(
	'universe', (SELECT jsonb_build_object('day_offset', day_offset, 'day_ends', day_ends, 'game_day', game_day,
			'day_started_at', day_started_at, 'days_played', days_played, 'last_day', last_day,
			'last_day_ends', last_day_ends, 'rival_cursor', rival_cursor, 'ended_at', ended_at)
		FROM universes WHERE id = $1),
	'members', coalesce((SELECT jsonb_agg(jsonb_build_object('user_id', user_id, 'turns_left', turns_left,
			'out_day', out_day, 'done_day', done_day, 'turns_granted_at', turns_granted_at))
		FROM universe_members WHERE universe_id = $1), '[]'),
	'rivals', coalesce((SELECT jsonb_agg(jsonb_build_object('slot', slot, 'last_run_at', last_run_at))
		FROM universe_rivals WHERE universe_id = $1), '[]'),
	'victory', coalesce((SELECT jsonb_agg(to_jsonb(v) - 'universe_id')
		FROM victory_progress v WHERE v.universe_id = $1), '[]'),
	'rival_victory', coalesce((SELECT jsonb_agg(to_jsonb(v) - 'universe_id')
		FROM rival_victory_progress v WHERE v.universe_id = $1), '[]'),
	'result', (SELECT to_jsonb(r) - 'universe_id' FROM game_results r WHERE r.universe_id = $1),
	'brief', (SELECT to_jsonb(b) - 'universe_id' FROM victory_briefs b WHERE b.universe_id = $1),
	'helpers', ` + helpersSQL + `)`

// helpersSQL is every member's helper files for universe $1: the
// built-in helper's notebook and period helpers' PCs, by blob key.
const helpersSQL = `coalesce((SELECT jsonb_agg(jsonb_build_object('user_id', user_id, 'helper', helper,
		'blob_key', blob_key, 'saved_at', saved_at))
	FROM universe_helper_data WHERE universe_id = $1), '[]')`

// restoreSQL puts state $2 back for universe $1, one statement each.
// Members who joined since the save start as new; the hot seat day is
// put back only if the game still ends its day the same way.
var restoreSQL = []string{
	`UPDATE universes u SET day_offset = s.day_offset,
		game_day = CASE WHEN u.day_ends = s.day_ends THEN s.game_day ELSE u.game_day END,
		day_started_at = CASE WHEN u.day_ends = s.day_ends THEN s.day_started_at ELSE u.day_started_at END,
		days_played = s.days_played, last_day = s.last_day, last_day_ends = s.last_day_ends,
		rival_cursor = s.rival_cursor, ended_at = s.ended_at
	FROM jsonb_to_record($2::jsonb -> 'universe') AS s(day_offset int, day_ends text, game_day date,
		day_started_at timestamptz, days_played int, last_day date, last_day_ends timestamptz,
		rival_cursor int, ended_at timestamptz)
	WHERE u.id = $1`,
	`UPDATE universe_members m SET turns_left = s.turns_left, out_day = s.out_day, done_day = s.done_day,
		turns_granted_at = s.turns_granted_at
	FROM (SELECT mm.user_id, x.turns_left, x.out_day, x.done_day, x.turns_granted_at
		FROM universe_members mm
		LEFT JOIN jsonb_to_recordset($2::jsonb -> 'members') AS x(user_id uuid, turns_left int, out_day date,
			done_day date, turns_granted_at timestamptz) ON x.user_id = mm.user_id
		WHERE mm.universe_id = $1) s
	WHERE m.universe_id = $1 AND m.user_id = s.user_id`,
	`UPDATE universe_rivals r SET last_run_at = s.last_run_at
	FROM (SELECT rr.slot, x.last_run_at FROM universe_rivals rr
		LEFT JOIN jsonb_to_recordset($2::jsonb -> 'rivals') AS x(slot int, last_run_at timestamptz) ON x.slot = rr.slot
		WHERE rr.universe_id = $1) s
	WHERE r.universe_id = $1 AND r.slot = s.slot`,
	`DELETE FROM victory_progress WHERE universe_id = $1 AND $2::jsonb IS NOT NULL`,
	`INSERT INTO victory_progress (universe_id, user_id, win, share, state, wealth, value, updated_at)
	SELECT $1, x.user_id, x.win, x.share, x.state, x.wealth, x.value, x.updated_at
	FROM jsonb_to_recordset($2::jsonb -> 'victory') AS x(user_id uuid, win text, share double precision,
		state jsonb, wealth bigint, value bigint, updated_at timestamptz)
	WHERE EXISTS (SELECT 1 FROM users WHERE id = x.user_id)`,
	`DELETE FROM rival_victory_progress WHERE universe_id = $1 AND $2::jsonb IS NOT NULL`,
	`INSERT INTO rival_victory_progress (universe_id, slot, win, share, state, wealth, value, updated_at)
	SELECT $1, x.slot, x.win, x.share, x.state, x.wealth, x.value, x.updated_at
	FROM jsonb_to_recordset($2::jsonb -> 'rival_victory') AS x(slot int, win text, share double precision,
		state jsonb, wealth bigint, value bigint, updated_at timestamptz)
	WHERE EXISTS (SELECT 1 FROM universe_rivals WHERE universe_id = $1 AND slot = x.slot)`,
	// Saves from before helper files were kept leave them as they are.
	`DELETE FROM universe_helper_data WHERE universe_id = $1 AND $2::jsonb ? 'helpers'`,
	`INSERT INTO universe_helper_data (universe_id, user_id, helper, blob_key, saved_at)
	SELECT $1, x.user_id, x.helper, x.blob_key, x.saved_at
	FROM jsonb_to_recordset(coalesce($2::jsonb -> 'helpers', '[]')) AS x(user_id uuid, helper text, blob_key text,
		saved_at timestamptz)
	WHERE EXISTS (SELECT 1 FROM universe_members WHERE universe_id = $1 AND user_id = x.user_id)`,
	`DELETE FROM game_results WHERE universe_id = $1 AND $2::jsonb IS NOT NULL`,
	`INSERT INTO game_results (universe_id, winner_id, win, how, share, text, decided_at, winner_rival,
		choice, chosen_by, chosen_at, day, ending)
	SELECT $1, CASE WHEN EXISTS (SELECT 1 FROM users WHERE id = x.winner_id) THEN x.winner_id END,
		x.win, x.how, x.share, x.text, x.decided_at, x.winner_rival,
		x.choice, CASE WHEN EXISTS (SELECT 1 FROM users WHERE id = x.chosen_by) THEN x.chosen_by END,
		x.chosen_at, x.day, x.ending
	FROM jsonb_to_recordset(CASE WHEN jsonb_typeof($2::jsonb -> 'result') = 'object'
			THEN jsonb_build_array($2::jsonb -> 'result') ELSE '[]'::jsonb END)
		AS x(winner_id uuid, win text, how text, share double precision, text text, decided_at timestamptz,
			winner_rival text, choice text, chosen_by uuid, chosen_at timestamptz, day int, ending jsonb)`,
	// The referee's last census of the traders, for settling (victory's
	// brief); saves from before it was kept leave it as it is.
	`DELETE FROM victory_briefs WHERE universe_id = $1 AND $2::jsonb ? 'brief'`,
	`INSERT INTO victory_briefs (universe_id, brief, taken_at)
	SELECT $1, x.brief, x.taken_at
	FROM jsonb_to_recordset(CASE WHEN jsonb_typeof($2::jsonb -> 'brief') = 'object'
			THEN jsonb_build_array($2::jsonb -> 'brief') ELSE '[]'::jsonb END) AS x(brief jsonb, taken_at timestamptz)`,
}
