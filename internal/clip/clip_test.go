package clip

import (
	"bufio"
	"bytes"
	"encoding/json"
	"image/gif"
	"os"
	"testing"
	"time"
)

// write is a replay's output with its times.
type write struct {
	At   time.Duration
	Data []byte
}

// session is the timed output of a recorded 1.03d session (a new
// trader, moves, the computer, two port trades), as game.Replay gave it;
// see TestReplayClip103d in internal/game, which writes it.
func session(t *testing.T) []write {
	t.Helper()
	f, err := os.Open("testdata/103d_session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []write
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var c struct {
			At   int64  `json:"at_ms"`
			Data []byte `json:"data"`
		}
		if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		out = append(out, write{time.Duration(c.At) * time.Millisecond, c.Data})
	}
	return out
}

func render(t *testing.T, ws []write, opt Options) (*gif.GIF, int) {
	t.Helper()
	c := New(opt)
	for _, w := range ws {
		c.Write(w.At, w.Data)
	}
	var b bytes.Buffer
	if err := c.Encode(&b); err != nil {
		t.Fatal(err)
	}
	if p := os.Getenv("CLIP_OUT"); p != "" {
		os.WriteFile(p, b.Bytes(), 0o644)
	}
	size := b.Len()
	g, err := gif.DecodeAll(&b)
	if err != nil {
		t.Fatalf("the GIF doesn't decode: %v", err)
	}
	return g, size
}

func TestWholeSession(t *testing.T) {
	ws := session(t)
	g, size := render(t, ws, Options{})
	t.Logf("%v of output: %d frames, %d bytes", ws[len(ws)-1].At, len(g.Image), size)
	if g.Config.Width != 720 || g.Config.Height != 400 {
		t.Errorf("size %dx%d, want 720x400", g.Config.Width, g.Config.Height)
	}
	if len(g.Image) < 10 || len(g.Image) > len(ws)+1 {
		t.Errorf("%d frames from %d writes", len(g.Image), len(ws))
	}
	if size > 1<<20 {
		t.Errorf("%d bytes: too big to share", size)
	}
	first := g.Image[0].Bounds()
	if first.Dx() != 720 || first.Dy() != 400 {
		t.Errorf("first frame %v, want the whole screen", first)
	}
	smaller := 0
	for i, img := range g.Image {
		if !img.Bounds().In(first) {
			t.Errorf("frame %d %v is off the screen", i, img.Bounds())
		}
		if img.Bounds().Dx()*img.Bounds().Dy() < 720*400 {
			smaller++
		}
		if d := g.Delay[i]; d < 2 || (i < len(g.Image)-1 && d > 150) {
			t.Errorf("frame %d shows for %d0 ms", i, d)
		}
	}
	if smaller == 0 {
		t.Error("every frame is the whole screen; only changes should be stored")
	}
	if g.Delay[len(g.Delay)-1] != 300 {
		t.Errorf("last frame holds %d0 ms, want 3 s", g.Delay[len(g.Delay)-1])
	}
}

// A clip from part way in opens on the screen as it was then, and output
// after To is left out.
func TestRange(t *testing.T) {
	ws := session(t)
	end := ws[len(ws)-1].At
	all, _ := render(t, ws, Options{})
	part, _ := render(t, ws, Options{From: end / 3, To: end * 2 / 3})
	if len(part.Image) >= len(all.Image) || len(part.Image) < 2 {
		t.Errorf("%d frames in a third of the session, %d in all of it", len(part.Image), len(all.Image))
	}
	if b := part.Image[0].Bounds(); b.Dx() != 720 || b.Dy() != 400 {
		t.Errorf("first frame %v, want the whole screen", b)
	}
	// Something is on screen at the start: not a blank frame.
	colours := map[uint8]bool{}
	for _, p := range part.Image[0].Pix {
		colours[p] = true
	}
	if len(colours) < 2 {
		t.Error("the clip opens on a blank screen")
	}
}

func TestEmpty(t *testing.T) {
	c := New(Options{})
	var b bytes.Buffer
	if err := c.Encode(&b); err != nil {
		t.Fatal(err)
	}
	if g, err := gif.DecodeAll(&b); err != nil || len(g.Image) != 1 {
		t.Errorf("empty clip: %v", err)
	}
}
