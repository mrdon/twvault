package tw103d

import (
	"strings"
	"testing"
)

// Mail and an announcement, replayed on a session that sent them. The
// sysop is asked whom the mail is from; a partial name is not enough.
func TestReplayMail(t *testing.T) {
	d := replay(t, "103d_mail.jsonl", 5, "mail", `{"who":"bob","body":"Stay out of 342.\nOr else."}`)
	if !d.OK {
		t.Errorf("mail: %+v", d)
	}
	for _, c := range []struct {
		start int64
		who   string
	}{{12, "Zed"}, {17, "Ca"}} {
		d = replay(t, "103d_mail.jsonl", c.start, "mail", `{"who":"`+c.who+`","body":"`+strings.ToLower(c.who)+`"}`)
		if d.OK || d.Reason != "no_target" {
			t.Errorf("mail %s: %+v", c.who, d)
		}
	}
	d = replay(t, "103d_mail.jsonl", 23, "announce", `{"body":"Tester rules sector 342"}`)
	if !d.OK {
		t.Errorf("announce: %+v", d)
	}
}

func TestMailLine(t *testing.T) {
	if b, err := mailLine("a\r\nb\tc é"); err != nil || b != "a b c" {
		t.Errorf("mailLine = %q, %v", b, err)
	}
	if _, err := mailLine(strings.Repeat("x", 161)); err == nil {
		t.Error("161 characters taken")
	}
	if _, err := mailLine(" \n "); err == nil {
		t.Error("empty body taken")
	}
}
