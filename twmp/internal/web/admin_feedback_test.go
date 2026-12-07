package web

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func tinyPNG(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// getRaw is a GET that keeps the body's bytes and type.
func (b *browser) getRaw(path string) (int, string, []byte) {
	b.t.Helper()
	resp, err := b.c.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), body
}

func TestAdminFeedback(t *testing.T) {
	st := newSite(t)
	player, game := st.readyGame(t, "invite")
	words := "the port panel hides the cargo " + uniqueHandle() + "\nsecond line"
	code, reply := player.postFeedback(game+"/feedback", words, player.csrf(), "", map[string]any{
		"picture":  tinyPNG(t),
		"viewport": map[string]any{"w": 1440, "h": 900, "dpr": 2},
		"screen":   map[string]any{"lines": []string{"Command [TL=00:00:00]:[1] (?=Help)? :"}},
		"helper":   map[string]any{"view": map[string]any{"menu": "port-panel-view"}},
	})
	if code != http.StatusOK {
		t.Fatalf("send: %d %s", code, reply)
	}
	e, _ := savedFeedback(t, st, reply)
	id := strconv.FormatInt(e.ID, 10)
	base := "/admin/feedback/" + id
	paths := []string{"/admin/feedback", base, base + ".json", base + "/picture.png"}

	// A player who isn't an admin sees none of it, nor can mark it.
	for _, p := range paths {
		if code, _, _ := player.get(p); code != http.StatusForbidden {
			t.Fatalf("non-admin GET %s: %d", p, code)
		}
	}
	if code, _, _ := player.post(base+"/handled", nil); code != http.StatusForbidden {
		t.Fatalf("non-admin marked it handled: %d", code)
	}

	admin := st.browser(t)
	adminEmail := uniqueEmail()
	st.signInByEmail(t, admin, adminEmail, uniqueHandle())
	grantAdmin(t, st, adminEmail)
	first := strings.SplitN(words, "\n", 2)[0]
	if code, _, body := admin.get("/admin/feedback"); code != 200 || !strings.Contains(body, first) || !strings.Contains(body, "/admin/users/"+e.UserID) || !strings.Contains(body, game) {
		t.Fatalf("list: %d", code)
	}
	if _, _, body := admin.get("/admin"); !strings.Contains(body, "feedback open") {
		t.Fatal("dashboard has no feedback count")
	}
	code, _, body := admin.get(base)
	for _, want := range []string{"second line", "Command [TL=00:00:00]", "port-panel-view", "1440x900 @ 2x", base + "/picture.png", base + ".json"} {
		if !strings.Contains(body, want) {
			t.Fatalf("detail %d lacks %q", code, want)
		}
	}
	if code, ctype, pic := admin.getRaw(base + "/picture.png"); code != 200 || ctype != "image/png" || !bytes.HasPrefix(pic, []byte("\x89PNG")) {
		t.Fatalf("picture: %d %s", code, ctype)
	}
	code, ctype, raw := admin.getRaw(base + ".json")
	var got struct {
		ID    int64
		Body  string
		State map[string]json.RawMessage
	}
	if code != 200 || !strings.HasPrefix(ctype, "application/json") || json.Unmarshal(raw, &got) != nil || got.ID != e.ID || got.Body != strings.TrimSpace(words) || got.State["server"] == nil {
		t.Fatalf("json: %d %s %.200s", code, ctype, raw)
	}

	// Marking it handled moves it from Open to Handled; Reopen moves it back.
	if code, loc, _ := admin.post(base+"/handled", nil); code != http.StatusSeeOther || !strings.HasPrefix(loc, base) {
		t.Fatalf("handle: %d %s", code, loc)
	}
	if _, _, body := admin.get("/admin/feedback?show=open"); strings.Contains(body, first) {
		t.Fatal("handled entry still open")
	}
	if _, _, body := admin.get("/admin/feedback?show=handled"); !strings.Contains(body, first) {
		t.Fatal("handled entry not under Handled")
	}
	admin.post(base+"/handled", map[string][]string{"action": {"reopen"}})
	if _, _, body := admin.get("/admin/feedback?show=open"); !strings.Contains(body, first) {
		t.Fatal("reopened entry not open")
	}

	for _, p := range []string{"/admin/feedback/999999999", "/admin/feedback/x", "/admin/feedback/999999999/picture.png"} {
		if code, _, _ := admin.get(p); code != http.StatusNotFound {
			t.Fatalf("GET %s: %d", p, code)
		}
	}
}
