package clip

import (
	"bytes"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseFilters(t *testing.T) {
	for in, want := range map[string]string{
		"":                                     "",
		"crt":                                  "crt",
		"crt,phosphor=green,baud=2400":         "baud=2400,phosphor=green,crt",
		"timelapse=4,cut_dead_time,baud=14400": "cut_dead_time,baud=14400,timelapse=4",
		"baud=9600,timelapse=2,phosphor=amber": "baud=9600,timelapse=2,phosphor=amber",
	} {
		f, err := ParseFilters(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if f.String() != want {
			t.Errorf("%q reads back as %q, want %q", in, f, want)
		}
		if again, _ := ParseFilters(f.String()); again != f {
			t.Errorf("%q doesn't round trip: %+v, %+v", in, f, again)
		}
	}
	for _, bad := range []string{"baud=300", "baud=1200", "baud", "timelapse=3", "phosphor=blue",
		"crt,crt", "baud=2400,baud=9600", "crt=1", "cut_dead_time=on", "sepia", ",", "crt,", "BAUD=2400"} {
		if f, err := ParseFilters(bad); err == nil {
			t.Errorf("%q accepted as %+v", bad, f)
		}
	}
}

func TestGIFKey(t *testing.T) {
	seen := map[string]string{}
	for _, f := range []Filters{{}, {CRT: true}, {Phosphor: "amber"}, {Phosphor: "green"}, {Baud: 2400},
		{Baud: 9600}, {Timelapse: 2}, {CutDeadTime: true}, {CutDeadTime: true, Baud: 2400, CRT: true}} {
		k := Options{From: time.Second, To: 5 * time.Second, Filters: f}.GIFKey()
		if prev, ok := seen[k]; ok {
			t.Errorf("%q and %q share the key %s", prev, f, k)
		}
		seen[k] = f.String()
	}
	a := Options{From: time.Second, To: 5 * time.Second, Filters: Filters{CRT: true}}
	if a.GIFKey() != a.GIFKey() {
		t.Error("the key isn't stable")
	}
	// Defaults spelled out are the same GIF.
	b := a
	b.MaxIdle, b.MinFrame, b.Hold = DefaultMaxIdle, DefaultMinFrame, DefaultHold
	if a.GIFKey() != b.GIFKey() {
		t.Error("explicit defaults change the key")
	}
	b.To = 6 * time.Second
	if a.GIFKey() == b.GIFKey() {
		t.Error("the range isn't in the key")
	}
}

// The timeline filters apply in order: dead time is cut from the session
// as played, the modem then sends the squeezed session, and a timelapse
// speeds up the result.
func TestTimelineOrder(t *testing.T) {
	type piece struct {
		at time.Duration
		n  int
	}
	var got []piece
	tl := newTimeline(Options{MaxIdle: DefaultMaxIdle, MinFrame: DefaultMinFrame,
		Filters: Filters{CutDeadTime: true, Baud: 2400, Timelapse: 2}})
	put := func(at time.Duration, p []byte) { got = append(got, piece{at, len(p)}) }
	tl.place(0, make([]byte, 50), put)             // 240 cps: 24 a frame, 50 take 208 ms
	tl.place(10*time.Second, make([]byte, 5), put) // cut to 100 ms, then waits for the modem
	ms := time.Millisecond
	want := []piece{{0, 24}, {50 * ms, 24}, {100 * ms, 2}, {104 * ms, 5}}
	if len(got) != len(want) {
		t.Fatalf("pieces %v, want %v", got, want)
	}
	for i := range want {
		if d := got[i].at - want[i].at; got[i].n != want[i].n || d < -ms || d > ms {
			t.Errorf("piece %d is %v, want %v", i, got[i], want[i])
		}
	}
}

func filtered(t *testing.T, f Filters) (*Clip, []byte) {
	t.Helper()
	c := New(Options{Filters: f})
	for _, w := range session(t) {
		c.Write(w.At, w.Data)
	}
	var b bytes.Buffer
	if err := c.Encode(&b); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("CLIP_FILTERS_OUT"); dir != "" {
		name := f.String()
		if name == "" {
			name = "none"
		}
		os.WriteFile(filepath.Join(dir, name+".gif"), b.Bytes(), 0o644)
	}
	return c, b.Bytes()
}

func running(g *gif.GIF) time.Duration {
	var d int
	for _, x := range g.Delay {
		d += x
	}
	return time.Duration(d) * 10 * time.Millisecond
}

// How long the real session runs with each filter, and that Length
// predicts the GIF.
func TestFilterLengths(t *testing.T) {
	lengths := map[string]time.Duration{}
	for _, f := range []Filters{{}, {CutDeadTime: true}, {Baud: 14400}, {Baud: 9600}, {Baud: 2400},
		{Timelapse: 2}, {Timelapse: 4}, {Baud: 2400, Timelapse: 4}, {Phosphor: "amber", CRT: true}} {
		c, b := filtered(t, f)
		g, err := gif.DecodeAll(bytes.NewReader(b))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		got := running(g)
		if d := c.Length() - got; d < 0 || d > 2*DefaultMinFrame {
			t.Errorf("%s: the GIF runs %v, Length says %v", f, got, c.Length())
		}
		t.Logf("%-28s %4d frames %6.1fs %7d bytes", f, len(g.Image), got.Seconds(), len(b))
		lengths[f.String()] = c.Length() - DefaultHold
	}
	plain := lengths[""]
	near := func(name string, want time.Duration) {
		t.Helper()
		if got := lengths[name]; got < want*9/10 || got > want*11/10 {
			t.Errorf("%s runs %v, want about %v", name, got, want)
		}
	}
	near("timelapse=2", plain/2)
	near("timelapse=4", plain/4)
	near("baud=2400,timelapse=4", lengths["baud=2400"]/4)
	near("phosphor=amber,crt", plain)
	if lengths["cut_dead_time"] > plain/2 {
		t.Errorf("cutting dead time leaves %v of %v", lengths["cut_dead_time"], plain)
	}
	if !(plain <= lengths["baud=14400"] && lengths["baud=14400"] < lengths["baud=9600"] &&
		lengths["baud=9600"] < lengths["baud=2400"]) {
		t.Errorf("slower modems aren't longer: %v", lengths)
	}
	if r := float64(lengths["baud=2400"]) / float64(plain); r < 3 || r > 6 {
		t.Errorf("2400 baud is %.1fx as long as play, want about 4x", r)
	}
}

func TestFiltersDeterministic(t *testing.T) {
	f := Filters{CutDeadTime: true, Baud: 9600, Timelapse: 2, Phosphor: "green", CRT: true}
	_, a := filtered(t, f)
	_, b := filtered(t, f)
	if !bytes.Equal(a, b) {
		t.Error("the same clip rendered twice differs")
	}
}

func TestLooks(t *testing.T) {
	_, plain := filtered(t, Filters{})
	_, amber := filtered(t, Filters{Phosphor: "amber"})
	_, crt := filtered(t, Filters{CRT: true})
	ga, _ := gif.DecodeAll(bytes.NewReader(amber))
	for i, c := range ga.Config.ColorModel.(color.Palette) {
		r, g, b, _ := c.RGBA()
		if r < g || g < b {
			t.Errorf("amber palette entry %d is %v", i, c)
		}
	}
	if len(amber) != len(plain) {
		t.Errorf("amber is %d bytes, plain %d: a palette swap should cost nothing", len(amber), len(plain))
	}
	gc, _ := gif.DecodeAll(bytes.NewReader(crt))
	if n := len(gc.Config.ColorModel.(color.Palette)); n != 32 {
		t.Errorf("CRT palette has %d colours, want 16 and their scanlines", n)
	}
	first := gc.Image[0]
	for _, y := range []int{0, 1, 200, 201} {
		dim := y%2 == 1
		for x := 0; x < 720; x++ {
			if p := first.ColorIndexAt(x, y); (p >= scanline) != dim {
				t.Fatalf("row %d pixel %d has entry %d", y, x, p)
			}
		}
	}
	if r := float64(len(crt)) / float64(len(plain)); r > 1.5 {
		t.Errorf("scanlines make the GIF %.1fx the size", r)
	}
}

func TestStill(t *testing.T) {
	c, _ := filtered(t, Filters{Phosphor: "green", CRT: true})
	img := c.Still()
	if b := img.Bounds(); b.Dx() != 720 || b.Dy() != 400 {
		t.Fatalf("still is %v", b)
	}
	colours := map[uint8]bool{}
	for _, p := range img.Pix {
		colours[p] = true
	}
	if len(colours) < 3 || len(img.Palette) != 32 {
		t.Errorf("still has %d colours of %d", len(colours), len(img.Palette))
	}
}
