package replays

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"path"

	"github.com/mrdon/twvault/internal/clip"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/blob"
)

// A highlight's thumbnail is its clip's first frame: the screen the
// clip and the viewer open on, as the player saw it, drawn the way the
// GIF draws it (its filters included). It is rendered on first request
// and kept as a blob, so a page of cards costs one render per highlight
// ever:
//
//	universes/<id>/clips/<highlight>-thumb-<key>.png
//
// The key covers the start, the filters and the renderer's version, so a
// thumbnail from an older renderer is made again rather than served.

// thumbRenders is how many thumbnails render at once: a page of cards
// asks for them all together, and each decodes a turn's whole screen.
const thumbRenders = 2

// ThumbWidth and ThumbHeight are a thumbnail's size: the whole screen.
const (
	ThumbWidth  = 720
	ThumbHeight = 400
)

// ThumbKey is the blob key of h's thumbnail.
func ThumbKey(h *Highlight) string {
	f, _ := clip.ParseFilters(h.Filters) // bad filters fail the render
	sum := clip.Options{From: ms(h.StartMS), To: ms(h.StartMS), Filters: f}.GIFKey()
	return path.Join("universes", h.UniverseID, "clips", h.ID+"-thumb-"+sum+".png")
}

// Thumb returns h's thumbnail, a PNG.
func (s *Service) Thumb(ctx context.Context, h *Highlight) ([]byte, error) {
	s.init()
	key := ThumbKey(h)
	if b, err := s.readBlob(ctx, key); err == nil {
		return b, nil
	} else if !errors.Is(err, blob.ErrNotFound) {
		return nil, err
	}
	select {
	case s.thumbs <- struct{}{}:
		defer func() { <-s.thumbs }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if b, err := s.readBlob(ctx, key); err == nil { // made while this one waited
		return b, nil
	}
	f, err := clip.ParseFilters(h.Filters)
	if err != nil {
		return nil, err
	}
	rec, err := GetRecording(ctx, s.Pool, h.RecordingID)
	if err != nil {
		return nil, err
	}
	scr, err := s.Screen(ctx, rec)
	if err != nil {
		return nil, err
	}
	c := clip.New(clip.Options{From: ms(h.StartMS), Filters: f})
	for _, ch := range scr {
		if ch.At >= h.StartMS {
			break
		}
		c.Write(ms(ch.At), ch.Data)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, c.Still()); err != nil {
		return nil, err
	}
	switch err := s.Blobs.Put(ctx, key, bytes.NewReader(b.Bytes())); {
	case errors.Is(err, blob.ErrExists):
		return s.readBlob(ctx, key)
	case err != nil:
		return nil, err
	}
	log.Info("twmp: thumbnail rendered", "highlight", h.ID, "bytes", b.Len())
	return b.Bytes(), nil
}
