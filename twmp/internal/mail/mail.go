// Package mail sends twmp's own email (sign-in links, later "your turn"
// notices). SMTP settings come from the environment; with none set (dev
// only), messages are logged and printed to stderr instead, so the sign-in
// link can be copied from the terminal.
package mail

import (
	"context"
	"fmt"
	"io"
	netmail "net/mail"
	"os"
	"strings"

	gomail "github.com/wneessen/go-mail"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/config"
)

// Message is a plain-text email. Plain text reads fine everywhere and
// suits the BBS flavour.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers mail.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// New picks SMTP when configured, otherwise the dev logger.
func New(c config.SMTP) Sender {
	if c.Host == "" {
		return &LogSender{Out: os.Stderr}
	}
	return &SMTPSender{cfg: c}
}

// LogSender writes messages to the log and Out instead of sending them.
type LogSender struct {
	Out io.Writer
}

// Send logs the message.
func (l *LogSender) Send(_ context.Context, m Message) error {
	log.Info("twmp: mail not sent (no SMTP configured)", "to", m.To, "subject", m.Subject, "body", m.Body)
	fmt.Fprintf(l.Out, "\n--- mail to %s: %s ---\n%s\n--- end mail ---\n\n", m.To, m.Subject, m.Body)
	return nil
}

// SMTPSender sends through an SMTP relay with go-mail, using the same
// security choices as kit: implicit TLS on 465, mandatory STARTTLS
// otherwise, plaintext only when asked for (local test servers).
type SMTPSender struct {
	cfg config.SMTP
}

// Send delivers the message.
func (s *SMTPSender) Send(ctx context.Context, m Message) error {
	msg := gomail.NewMsg()
	if err := msg.From(s.cfg.From); err != nil {
		return fmt.Errorf("mail from %q: %w", s.cfg.From, err)
	}
	if err := msg.To(m.To); err != nil {
		return fmt.Errorf("mail to: %w", err)
	}
	msg.Subject(m.Subject)
	msg.SetMessageID()
	msg.SetDate()
	msg.SetBodyString(gomail.TypeTextPlain, m.Body)

	client, err := gomail.NewClient(s.cfg.Host, s.options()...)
	if err != nil {
		return fmt.Errorf("smtp client: %w", err)
	}
	if err := client.DialAndSendWithContext(ctx, msg); err != nil {
		return fmt.Errorf("smtp send: %w", err)
	}
	return nil
}

func (s *SMTPSender) options() []gomail.Option {
	opts := []gomail.Option{gomail.WithPort(s.cfg.Port)}
	// Introduce the server by the sender's domain, not the container's
	// random hostname: Google's SMTP relay asks for a unique HELO.
	if from, err := netmail.ParseAddress(s.cfg.From); err == nil {
		if _, domain, ok := strings.Cut(from.Address, "@"); ok {
			opts = append(opts, gomail.WithHELO(domain))
		}
	}
	sec := s.cfg.Security
	if sec == "" {
		sec = "starttls"
		if s.cfg.Port == 465 {
			sec = "tls"
		}
	}
	auth := gomail.SMTPAuthPlain
	switch sec {
	case "tls":
		opts = append(opts, gomail.WithSSLPort(false))
	case "none":
		opts = append(opts, gomail.WithTLSPolicy(gomail.NoTLS))
		auth = gomail.SMTPAuthPlainNoEnc
	default:
		opts = append(opts, gomail.WithTLSPortPolicy(gomail.TLSMandatory))
	}
	if s.cfg.Username == "" {
		return append(opts, gomail.WithSMTPAuth(gomail.SMTPAuthNoAuth))
	}
	return append(opts, gomail.WithSMTPAuth(auth),
		gomail.WithUsername(s.cfg.Username), gomail.WithPassword(s.cfg.Password))
}
