// Package replays keeps every turn's recording and what is made from it:
// the highlights tagged from its event stream, the timed screen output
// the replay viewer plays, and GIF clips of highlights. The recording is
// replayed once, when the turn ends: that checks it replays exactly and
// gives the events and screen, which are stored so watching a highlight
// never runs the game again. See docs/replay.md and docs/events.md.
//
// Blobs (write-once, per universe and turn, next to the turn's snapshot
// snap-<seq>.zip):
//
//	universes/<id>/rec-<seq>.twrec         the recording
//	universes/<id>/rec-<seq>.screen.gz     its timed screen output
//	universes/<id>/clips/<highlight>-<key>.gif   a highlight's clip, as
//	                                             clip.Options.GIFKey names it
//	universes/<id>/clips/<highlight>-thumb-<key>.png  its thumbnail (thumb.go)
package replays

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/turns"
)

// Service keeps recordings and serves what is made from them. It is the
// turns service's Recorder.
type Service struct {
	Pool  *pgxpool.Pool
	Blobs blob.Store
	// WorkDir holds scratch game directories for replays (a cache).
	WorkDir string

	once   sync.Once
	sem    chan struct{} // one replay at a time: each takes a core
	thumbs chan struct{} // thumbnails rendering (thumb.go)
	wg     sync.WaitGroup
}

func (s *Service) init() {
	s.once.Do(func() { s.sem, s.thumbs = make(chan struct{}, 1), make(chan struct{}, thumbRenders) })
}

var snapRE = regexp.MustCompile(`^(universes/[^/]+)/snap-(\d+)\.zip$`)

// recordingKey is the recording blob's key for the turn that saved
// snapshotKey.
func recordingKey(snapshotKey string) (key string, seq int, err error) {
	m := snapRE.FindStringSubmatch(snapshotKey)
	if m == nil {
		return "", 0, fmt.Errorf("replays: unexpected snapshot key %q", snapshotKey)
	}
	seq, _ = strconv.Atoi(m[2])
	return fmt.Sprintf("%s/rec-%06d.twrec", m[1], seq), seq, nil
}

// Recorded stores a turn's recording and tags it in the background.
func (s *Service) Recorded(ctx context.Context, r turns.Recording) error {
	s.init()
	key, seq, err := recordingKey(r.SnapshotKey)
	if err != nil {
		return err
	}
	f, err := os.Open(r.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := s.Blobs.Put(ctx, key, f); err != nil {
		return err
	}
	var id string
	err = s.Pool.QueryRow(ctx, `INSERT INTO turn_recordings
		(universe_id, user_id, snapshot_seq, recording_key, bytes, started_at)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
		r.UniverseID, r.UserID, seq, key, fi.Size(), r.Started).Scan(&id)
	if err != nil {
		return err
	}
	log.Info("twmp: turn recorded", "universe", r.UniverseID, "key", key, "bytes", fi.Size())
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.tag(context.Background(), id)
	}()
	return nil
}

// Start tags recordings a restart interrupted, in the background.
func (s *Service) Start(ctx context.Context) error {
	s.init()
	rows, err := s.Pool.Query(ctx, `SELECT id::text FROM turn_recordings
		WHERE tagged_at IS NULL AND tag_error IS NULL ORDER BY ended_at`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for _, id := range ids {
			s.tag(ctx, id)
		}
	}()
	return nil
}

// Wait waits for tagging under way to finish (until ctx ends).
func (s *Service) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// tag replays a stored recording, keeps its screen output and records
// its highlights. A recording that fails to replay is marked with why,
// and not tried again.
func (s *Service) tag(ctx context.Context, id string) {
	err := s.tagOnce(ctx, id)
	if err == nil || ctx.Err() != nil {
		return
	}
	log.Error("twmp: tagging a turn's recording", "recording", id, "err", err)
	if _, uerr := s.Pool.Exec(context.Background(),
		`UPDATE turn_recordings SET tag_error = $2 WHERE id::text = $1`, id, err.Error()); uerr != nil {
		log.Error("twmp: noting a tagging failure", "recording", id, "err", uerr)
	}
}

func (s *Service) tagOnce(ctx context.Context, id string) error {
	s.sem <- struct{}{}
	defer func() { <-s.sem }()
	rec, err := GetRecording(ctx, s.Pool, id)
	if err != nil {
		return err
	}
	file, cleanup, err := s.fetch(ctx, rec.Key)
	if err != nil {
		return err
	}
	defer cleanup()
	start := time.Now()
	p, err := Play(ctx, file, s.WorkDir)
	if err != nil {
		return err
	}
	screen, err := EncodeScreen(p.Screen)
	if err != nil {
		return err
	}
	screenKey := rec.Key[:len(rec.Key)-len(".twrec")] + ".screen.gz"
	if err := s.Blobs.Put(ctx, screenKey, bytes.NewReader(screen)); err != nil && !errors.Is(err, blob.ErrExists) {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, m := range p.Moments {
		if _, err := tx.Exec(ctx, `INSERT INTO highlights
			(recording_id, universe_id, user_id, kind, text, seq, start_ms, at_ms, end_ms, created_at, value)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (recording_id, seq, kind) DO NOTHING`,
			rec.ID, rec.UniverseID, rec.UserID, m.Kind, m.Text, m.Seq,
			m.Start.Milliseconds(), m.At.Milliseconds(), m.End.Milliseconds(),
			rec.StartedAt.Add(m.At), m.Value); err != nil { // when it happened, roughly: lists sort by it
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE turn_recordings SET screen_key = $2, duration_ms = $3, tagged_at = now()
		WHERE id = $1`, rec.ID, screenKey, p.Duration.Milliseconds()); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Info("twmp: turn tagged", "recording", rec.Key, "highlights", len(p.Moments),
		"session", p.Duration.Round(time.Second), "took", time.Since(start).Round(time.Millisecond),
		"screen_bytes", len(screen))
	return nil
}

// fetch copies a blob to a scratch file, since a replay reads a file.
func (s *Service) fetch(ctx context.Context, key string) (string, func(), error) {
	r, err := s.Blobs.Get(ctx, key)
	if err != nil {
		return "", nil, err
	}
	defer r.Close()
	if err := os.MkdirAll(s.WorkDir, 0o755); err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(s.WorkDir, "rec-*.twrec")
	if err != nil {
		return "", nil, err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	cleanup := func() { os.Remove(f.Name()) }
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return f.Name(), cleanup, nil
}

// Screen returns a tagged recording's timed screen output.
func (s *Service) Screen(ctx context.Context, rec *Recording) ([]Chunk, error) {
	if rec.ScreenKey == "" {
		return nil, ErrNotFound
	}
	r, err := s.Blobs.Get(ctx, rec.ScreenKey)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return DecodeScreen(r)
}

// GIF returns a highlight's clip with its stored filters, rendering it
// on first request and keeping it as a blob. The blob's key names the
// range, filters and renderer (clip.Options.GIFKey), so a GIF from an
// older renderer is made again rather than served.
func (s *Service) GIF(ctx context.Context, h *Highlight) ([]byte, error) {
	f, err := clip.ParseFilters(h.Filters)
	if err != nil {
		return nil, err
	}
	opt := clipOptions(h.StartMS, h.EndMS, f)
	key := filepath.ToSlash(filepath.Join("universes", h.UniverseID, "clips", h.ID+"-paced-"+opt.GIFKey()+".gif"))
	if h.GIFKey == key {
		if b, err := s.readBlob(ctx, key); err == nil {
			return b, nil
		}
	}
	rec, err := GetRecording(ctx, s.Pool, h.RecordingID)
	if err != nil {
		return nil, err
	}
	c, err := s.draw(ctx, rec, opt)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := c.Encode(&b); err != nil {
		return nil, err
	}
	switch err := s.Blobs.Put(ctx, key, bytes.NewReader(b.Bytes())); {
	case errors.Is(err, blob.ErrExists):
		// Made by a request at the same time, or before gif_key was set.
		if err := setGIF(ctx, s.Pool, h.ID, key); err != nil {
			return nil, err
		}
		return s.readBlob(ctx, key)
	case err != nil:
		return nil, err
	}
	if err := setGIF(ctx, s.Pool, h.ID, key); err != nil {
		return nil, err
	}
	h.GIFKey = key
	log.Info("twmp: clip rendered", "highlight", h.ID, "filters", h.Filters, "frames", c.Frames(), "bytes", b.Len())
	return b.Bytes(), nil
}

func (s *Service) readBlob(ctx context.Context, key string) ([]byte, error) {
	r, err := s.Blobs.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func ms(v int64) time.Duration { return time.Duration(v) * time.Millisecond }
