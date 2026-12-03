// Package notify delivers messages. SMTP is the only channel so far.
package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/config"
)

// SMTP sends each message as one email to all recipients.
type SMTP struct {
	Config   config.SMTP
	Password string
	// Now stamps the Date header.
	Now func() time.Time
	// TLSConfig is used for "tls" and "starttls"; nil means verify against
	// the system roots for Config.Host.
	TLSConfig *tls.Config
}

const timeout = 30 * time.Second

// Send delivers one email.
func (s *SMTP) Send(ctx context.Context, subject, body string) error {
	c := s.Config
	if c.Username != "" && s.Password == "" {
		return fmt.Errorf("SMTP user %q is set but no password: set it in the environment", c.Username)
	}
	msg, err := s.message(subject, body)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tlsConfig := s.TLSConfig
	if tlsConfig == nil {
		tlsConfig = &tls.Config{ServerName: c.Host}
	}
	var conn net.Conn
	if c.TLS == config.TLSImplicit {
		conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connecting to SMTP server %s: %w", addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("SMTP server %s: %w", addr, err)
	}
	defer client.Close()

	if c.TLS == config.TLSStartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("SMTP server %s does not offer STARTTLS; set tls = \"tls\" or \"none\" if that is intended", addr)
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("SMTP server %s: STARTTLS: %w", addr, err)
		}
	}
	if c.Username != "" {
		// PlainAuth refuses to send the password unencrypted, except to localhost.
		if err := client.Auth(smtp.PlainAuth("", c.Username, s.Password, c.Host)); err != nil {
			return fmt.Errorf("SMTP server %s: login as %q: %w", addr, c.Username, err)
		}
	}
	if err := client.Mail(envelope(c.From)); err != nil {
		return fmt.Errorf("SMTP server %s: sender %s: %w", addr, c.From, err)
	}
	for _, to := range c.To {
		if err := client.Rcpt(envelope(to)); err != nil {
			return fmt.Errorf("SMTP server %s: recipient %s: %w", addr, to, err)
		}
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP server %s: %w", addr, err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("SMTP server %s: writing message: %w", addr, err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("SMTP server %s: message refused: %w", addr, err)
	}
	return client.Quit()
}

// envelope returns the bare address of "Name <addr>" (validated by config).
func envelope(s string) string {
	if a, err := mail.ParseAddress(s); err == nil {
		return a.Address
	}
	return s
}

func (s *SMTP) message(subject, body string) ([]byte, error) {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	domain := "localhost"
	if _, d, ok := strings.Cut(envelope(s.Config.From), "@"); ok {
		domain = d
	}
	var b bytes.Buffer
	header := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	header("From", s.Config.From)
	header("To", strings.Join(s.Config.To, ", "))
	header("Subject", mime.QEncoding.Encode("utf-8", subject))
	header("Date", now().Format(time.RFC1123Z))
	header("Message-ID", "<"+hex.EncodeToString(id)+"@"+domain+">")
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	header("Auto-Submitted", "auto-generated")
	b.WriteString("\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n"))); err != nil {
		return nil, err
	}
	if err := qp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
