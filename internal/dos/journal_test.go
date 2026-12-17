package dos

import (
	"bytes"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// clockProg is a .COM program that sees everything a journal covers: it
// hooks INT 1Ch to count timer ticks, polls the keyboard (INT 21h AH=06h)
// and, for each key, prints the key and then, as letters A-P, the low
// nibbles of the DOS time's hundredths and seconds, its tick count, the
// BIOS tick counter and the PIT counter. 'q' exits.
var clockProg = []byte{
	0xBA, 0x51, 0x01, 0xB8, 0x1C, 0x25, 0xCD, 0x21, // mov dx,handler; mov ax,251Ch; int 21h
	0xB4, 0x06, 0xB2, 0xFF, 0xCD, 0x21, 0x74, 0xF8, // L: mov ah,6; mov dl,FFh; int 21h; jz L
	0x3C, 0x71, 0x74, 0x43, // cmp al,'q'; je done
	0x88, 0xC3, 0xB4, 0x02, 0x88, 0xDA, 0xCD, 0x21, // print the key
	0xB4, 0x2C, 0xCD, 0x21, // get time
	0x88, 0xD0, 0xE8, 0x21, 0x00, // hundredths
	0x88, 0xF0, 0xE8, 0x1C, 0x00, // seconds
	0xA0, 0x5C, 0x01, 0xE8, 0x16, 0x00, // our tick count
	0x1E, 0xB8, 0x40, 0x00, 0x8E, 0xD8, 0xA0, 0x6C, 0x00, 0x1F, 0xE8, 0x09, 0x00, // BIOS ticks
	0xE4, 0x40, 0xE4, 0x40, 0xE8, 0x02, 0x00, // PIT
	0xEB, 0xC2, // jmp L
	0x24, 0x0F, 0x04, 0x41, 0x88, 0xC2, 0xB4, 0x02, 0xCD, 0x21, 0xC3, // nib: print 'A'+(al&15)
	0x2E, 0xFE, 0x06, 0x5C, 0x01, 0xCF, // handler: inc byte cs:[count]; iret
	0xB8, 0x00, 0x4C, 0xCD, 0x21, // done: exit
	0x00, // count
}

// memJournal keeps a journal in memory.
type memJournal struct {
	mu  sync.Mutex
	evs []JournalEvent
	pos int
}

func (j *memJournal) Put(e JournalEvent) error {
	j.mu.Lock()
	j.evs = append(j.evs, e)
	j.mu.Unlock()
	return nil
}

func (j *memJournal) Next() (JournalEvent, error) {
	if j.pos >= len(j.evs) {
		return JournalEvent{}, io.EOF
	}
	j.pos++
	return j.evs[j.pos-1], nil
}

func clockMachine(t *testing.T, dir string, in *Input) (*Machine, *bytes.Buffer) {
	t.Helper()
	var out bytes.Buffer
	m := New(dir, Console{Out: &out, In: in})
	if err := m.Load(`C:\CLOCK.COM`, "", nil); err != nil {
		t.Fatal(err)
	}
	return m, &out
}

// A run recorded while keys arrive at random moments replays to the same
// output, at the same instruction, with no keyboard.
func TestJournalReplay(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644); err != nil {
		t.Fatal(err)
	}
	in := NewInput()
	m, out := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Date(2026, 12, 2, 23, 59, 59, 0, time.FixedZone("X", -5*3600))
	m.Record(j, start)
	go func() {
		for _, k := range []byte("abcdefghijklmnopq") {
			time.Sleep(time.Duration(rand.IntN(40)) * time.Millisecond)
			in.Write([]byte{k})
		}
	}()
	if err := m.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	kinds := map[byte]int{}
	for _, e := range j.evs {
		kinds[e.Kind]++
	}
	if kinds[JTick] == 0 || kinds[JKeys] == 0 || kinds[JPIT] == 0 || kinds[JEnd] != 1 {
		t.Fatalf("journal kinds = %v", kinds)
	}
	if len(out.String()) != 16*6 {
		t.Fatalf("recorded output = %q", out.String())
	}

	r, rout := clockMachine(t, dir, nil)
	r.Replay(j, start)
	if err := r.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if rout.String() != out.String() {
		t.Errorf("replayed output\n%q, recorded\n%q", rout.String(), out.String())
	}
	if r.CPU.Cycles != m.CPU.Cycles {
		t.Errorf("replay ran %d instructions, the recording %d", r.CPU.Cycles, m.CPU.Cycles)
	}
}

// Keys queued before recording starts (type-ahead, or a helper's sends
// while the game loads) are journaled when the program first sees them,
// so the replay, whose queue starts empty, has them too.
func TestJournalTypeAhead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644); err != nil {
		t.Fatal(err)
	}
	in := NewInput()
	in.Write([]byte("abq"))
	m, out := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Date(2026, 12, 2, 23, 59, 59, 0, time.UTC)
	m.Record(j, start)
	if err := m.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if len(out.String()) != 2*6 {
		t.Fatalf("recorded output = %q", out.String())
	}
	r, rout := clockMachine(t, dir, nil)
	r.Replay(j, start)
	if err := r.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if rout.String() != out.String() {
		t.Errorf("replayed output %q, recorded %q", rout.String(), out.String())
	}
}

// Type-ahead queued once the tap is set but before the gate (a helper's
// sends while the game loads) reaches the tap once, when the program
// sees it, as in the replay: not also when it was queued.
func TestJournalTypeAheadTappedOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644); err != nil {
		t.Fatal(err)
	}
	var tapped []byte
	tap := func(p []byte) { tapped = append(tapped, p...) }
	in := NewInput()
	in.SetTap(tap)
	in.Write([]byte("abq"))
	m, _ := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Date(2026, 12, 2, 23, 59, 59, 0, time.UTC)
	m.Record(j, start)
	if err := m.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	recorded := string(tapped)
	tapped = nil
	r, _ := clockMachine(t, dir, nil)
	r.Replay(j, start)
	r.Console.In.SetTap(tap)
	if err := r.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if recorded != "abq" || string(tapped) != "abq" {
		t.Errorf("tapped %q recording, %q replaying; want \"abq\"", recorded, tapped)
	}
}

// A replay whose program does not match its journal reports where.
func TestJournalDiverges(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644)
	in := NewInput()
	m, _ := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Now()
	m.Record(j, start)
	in.Write([]byte("abq"))
	m.Run()
	// Move the first key a few instructions later than recorded.
	for i := range j.evs {
		if j.evs[i].Kind == JKeys {
			j.evs[i].At += 3
			break
		}
	}
	r, _ := clockMachine(t, dir, nil)
	r.Replay(j, start)
	err := r.Run()
	if _, ok := err.(*DivergedError); !ok {
		t.Fatalf("Run = %v, want a divergence", err)
	}
}

// Ending a replay early and going live plays on with the keyboard, the
// clock carrying on from the replayed time.
func TestJournalGoLive(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644)
	in := NewInput()
	m, _ := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	m.Record(j, start)
	in.Write([]byte("ab"))
	go func() {
		time.Sleep(100 * time.Millisecond)
		in.Write([]byte("q"))
	}()
	m.Run()
	// Drop the 'q' and the end: the journal ends with the program still
	// polling, and the fork types the rest.
	var cut []JournalEvent
	for _, e := range j.evs {
		if e.Kind == JKeys && e.Keys[0] == 'q' {
			break
		}
		cut = append(cut, e)
	}
	j.evs = cut
	live := NewInput()
	r, out := clockMachine(t, dir, live)
	r.Replay(j, start)
	r.ReplayDone = func() {
		r.GoLive()
		live.Write([]byte("cq"))
	}
	if err := r.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if got := out.String(); len(got) != 18 || got[0] != 'a' || got[6] != 'b' || got[12] != 'c' {
		t.Errorf("output = %q", got)
	}
	if r.Now().Year() != 2020 {
		t.Errorf("clock jumped to %v", r.Now())
	}
}

// A run suspended at a prompt is rebuilt by replaying its journal, then
// goes live with the clock moved on, recording on: old and new journal
// together replay as one run.
func TestJournalSuspendResume(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "CLOCK.COM"), clockProg, 0o644)
	in := NewInput()
	m, out := clockMachine(t, dir, in)
	j := &memJournal{}
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	m.Record(j, start)
	in.Write([]byte("ab"))
	go func() {
		time.Sleep(100 * time.Millisecond)
		m.Suspend()
	}()
	if err := m.Run(); err != ErrStopped {
		t.Fatalf("suspended run: %v", err)
	}
	if e := j.evs[len(j.evs)-1]; e.Kind != JEnd || e.Val != 1 || e.At != m.CPU.Cycles {
		t.Fatalf("journal ends %+v at %d", e, m.CPU.Cycles)
	}

	// Resume: copy the old journal as it replays, then record on.
	j2 := &memJournal{}
	live := NewInput()
	r, rout := clockMachine(t, dir, live)
	r.Replay(teeJournal{j, j2}, start)
	r.ReplayDone = func() {
		if r.CPU.Cycles != m.CPU.Cycles {
			t.Errorf("caught up to %d, suspended at %d", r.CPU.Cycles, m.CPU.Cycles)
		}
		if rout.String() != out.String() {
			t.Errorf("caught up to output %q, suspended with %q", rout.String(), out.String())
		}
		r.GoLiveRecording(j2, start.AddDate(1, 0, 0))
		go func() {
			// After a tick: the program sees the jump there.
			time.Sleep(100 * time.Millisecond)
			live.Write([]byte("cq"))
		}()
	}
	if err := r.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if r.Now().Year() != 2021 {
		t.Errorf("clock after resuming = %v", r.Now())
	}
	if got := rout.String(); len(got) != 18 || got[12] != 'c' {
		t.Fatalf("output = %q", got)
	}

	c, cout := clockMachine(t, dir, nil)
	c.Replay(j2, start)
	if err := c.Run(); err != nil {
		if _, ok := err.(*ErrExit); !ok {
			t.Fatal(err)
		}
	}
	if cout.String() != rout.String() || c.CPU.Cycles != r.CPU.Cycles {
		t.Errorf("replayed %q at %d, resumed run %q at %d", cout.String(), c.CPU.Cycles, rout.String(), r.CPU.Cycles)
	}
}

// teeJournal replays r while copying all but a stopped run's end into w,
// as replay.Tee does.
type teeJournal struct {
	r JournalReader
	w JournalWriter
}

func (t teeJournal) Next() (JournalEvent, error) {
	e, err := t.r.Next()
	if err == nil && (e.Kind != JEnd || e.Val == 0) {
		t.w.Put(e)
	}
	return e, err
}
