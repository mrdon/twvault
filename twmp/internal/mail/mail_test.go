package mail

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/config"
)

// The server introduces itself by the sender's domain: Google's SMTP
// relay wants a unique HELO, and a container's hostname is random.
func TestHELOIsSenderDomain(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	helo := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(5 * time.Second))
		c.Write([]byte("220 test\r\n"))
		line, _ := bufio.NewReader(c).ReadString('\n')
		helo <- strings.TrimSpace(line)
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	s := New(config.SMTP{Host: "127.0.0.1", Port: port, Security: "none",
		From: "TW Kelvin <noreply@example.org>"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s.Send(ctx, Message{To: "a@example.com", Subject: "s", Body: "b"}) // the fake server hangs up
	if got := <-helo; got != "EHLO example.org" {
		t.Errorf("greeting %q, want EHLO example.org", got)
	}
}
