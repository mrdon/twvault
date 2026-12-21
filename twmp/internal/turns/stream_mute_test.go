package turns

import (
	"strings"
	"testing"
)

// A resumed call's catch-up is muted, but its last turn reaches the
// client on unmute: without it the helper never learns the game waits
// at its command prompt.
func TestTapKeepsCatchUpsLastTurn(t *testing.T) {
	tap := newEventTap()
	tap.mute()
	in := `{"type":"start"}` + "\n" +
		`{"type":"turn","seq":1,"prompt":{"kind":"pause"}}` + "\n" + `{"type":"turn_end","seq":1}` + "\n" +
		`{"type":"turn","seq":2,"prompt":{"kind":"command"}}` + "\n" + `{"type":"sector","n":734}` + "\n" +
		`{"type":"turn_end","seq":2}` + "\n" + `{"type":"open"}` + "\n"
	// In pieces, split mid-line, as a buffered writer may.
	for _, part := range []string{in[:30], in[30:71], in[71:]} {
		_, _ = tap.Write([]byte(part))
	}
	tap.unmute()
	_, _ = tap.Write([]byte(`{"type":"turn","seq":3}` + "\n"))
	tap.close()
	var got strings.Builder
	buf := make([]byte, 64)
	for {
		n, err := tap.Read(buf)
		got.Write(buf[:n])
		if err != nil {
			break
		}
	}
	want := `{"type":"start"}` + "\n" +
		`{"type":"turn","seq":2,"prompt":{"kind":"command"}}` + "\n" + `{"type":"sector","n":734}` + "\n" +
		`{"type":"turn_end","seq":2}` + "\n" + `{"type":"turn","seq":3}` + "\n"
	if got.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", got.String(), want)
	}
}
