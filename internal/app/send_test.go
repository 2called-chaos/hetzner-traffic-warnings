package app_test

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// At 19:10 on 2 Dec, .11 went over its hourly, daily and monthly limits in
// the same hour.
const sendTime = "2026-12-02 19:40"

func TestCheckEmailsEachWarning(t *testing.T) {
	h := checkHarness(t, at(sendTime))

	r := h.run("check")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	var subjects []string
	for _, m := range h.notifier.sent {
		subjects = append(subjects, m.subject)
	}
	want := []string{
		"[traffic] 192.0.2.11 over hourly limit: 19.90 GB / 2.93 GB",
		"[traffic] 192.0.2.11 over daily limit: 27.23 GB / 9.77 GB",
		"[traffic] 192.0.2.11 over monthly limit: 54.75 GB / 50 GB",
	}
	if strings.Join(subjects, "\n") != strings.Join(want, "\n") {
		t.Errorf("subjects:\n%s\nwant:\n%s", strings.Join(subjects, "\n"), strings.Join(want, "\n"))
	}
	if r.stdout != "" {
		t.Errorf("sending prints nothing to stdout, got %q", r.stdout)
	}
	if !strings.Contains(r.stderr, "sent 3 of 3 Warning(s)") {
		t.Errorf("stderr should count what was sent: %s", r.stderr)
	}
	if n := countCalls(h, "GET /server"); n != 1 {
		t.Errorf("want one GET /server per run, got %d", n)
	}
}

func TestCheckEmailBody(t *testing.T) {
	h := checkHarness(t, at(sendTime))

	h.run("check")

	if len(h.notifier.sent) != 3 {
		t.Fatalf("want 3 emails, got %d", len(h.notifier.sent))
	}
	daily := h.notifier.sent[1].body
	want := `192.0.2.11 (lukas) went over its daily Traffic Limit.

Address:   192.0.2.11
Label:     lukas
Server:    web-1 (#1000001)
Period:    daily, 2026-12-02 00:00–19:00 (so far)
Traffic:   27884.3 MB (in 660.4 MB, out 27224.0 MB)
Limit:     10000 MB

Times are Europe/Berlin (CET, UTC+01:00), as in Robot.
`
	if !strings.HasPrefix(daily, want) {
		t.Errorf("daily body:\n%s\nwant it to start with:\n%s", daily, want)
	}
	hourly, monthly := h.notifier.sent[0].body, h.notifier.sent[2].body
	for _, c := range []struct{ body, want string }{
		{hourly, "Period:    hourly, 2026-12-02 18:00–19:00\n"},
		{hourly, "Traffic:   20380.1 MB (in 203.1 MB, out 20177.0 MB)\n"},
		{hourly, "Limit:     3000 MB\n"},
		{monthly, "Period:    monthly, 2026-12-01 00:00 – 2026-12-02 19:00 (so far)\n"},
		{monthly, "Traffic:   54.75 GB (in 1.30 GB, out 53.46 GB)\n"},
		{monthly, "Limit:     50 GB\n"},
	} {
		if !strings.Contains(c.body, c.want) {
			t.Errorf("body missing %q:\n%s", c.want, c.body)
		}
	}
}

func TestCheckEmailWithoutLabelOrServerName(t *testing.T) {
	h := checkHarness(t, at(sendTime))
	h.robot.on("GET /server", 403, "error_rate_limit.json")
	h.env[app.EnvConfig] = smtpConfig + "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"3000MB\""

	r := h.run("check")

	if r.code != 0 || len(h.notifier.sent) != 1 {
		t.Fatalf("a missing Server name must not stop the Warning: exit %d, sent %d, stderr: %s", r.code, len(h.notifier.sent), r.stderr)
	}
	body := h.notifier.sent[0].body
	if !strings.HasPrefix(body, "192.0.2.11 went over its hourly") || strings.Contains(body, "Label:") || !strings.Contains(body, "Server:    #1000001\n") {
		t.Errorf("body:\n%s", body)
	}
	if !strings.Contains(r.stderr, "Server names unavailable") {
		t.Errorf("stderr should note the missing names: %s", r.stderr)
	}
}

func TestCheckNoServerCallWithoutWarnings(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 10:40"))

	r := h.run("check")

	if r.code != 0 || len(h.notifier.sent) != 0 {
		t.Fatalf("want a quiet run, got exit %d, sent %v, stderr: %s", r.code, h.notifier.sent, r.stderr)
	}
	if n := countCalls(h, "GET /server"); n != 0 {
		t.Errorf("GET /server only when there is a Warning to send, got %d", n)
	}
}

func TestCheckSendFailureNamesUnsentWarnings(t *testing.T) {
	h := checkHarness(t, at(sendTime))
	h.notifier.fail = func(subject string) error {
		if strings.Contains(subject, "daily") {
			return errors.New("550 mailbox full")
		}
		return nil
	}

	r := h.run("check")

	if r.code != 1 {
		t.Errorf("want exit code 1, got %d", r.code)
	}
	if len(h.notifier.sent) != 2 {
		t.Errorf("the other Warnings are still sent, got %d", len(h.notifier.sent))
	}
	for _, want := range []string{"sent 2 of 3", "1 Warning(s) not sent", "over daily limit 2026-12-02 00:00–19:00", "550 mailbox full"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr missing %q: %s", want, r.stderr)
		}
	}
}

func TestCheckNeedsSMTPToSend(t *testing.T) {
	h := checkHarness(t, at(sendTime))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"3000MB\""

	r := h.run("check")

	if r.code != 1 || !strings.Contains(r.stderr, "no [smtp] table") {
		t.Errorf("got %d: %s", r.code, r.stderr)
	}
	if len(h.robot.calls) != 0 {
		t.Errorf("should fail before calling Robot, got %v", h.robot.calls)
	}
	// --dry-run needs no [smtp].
	if r := h.run("check", "--dry-run"); r.code != 0 {
		t.Errorf("--dry-run without [smtp]: got %d: %s", r.code, r.stderr)
	}
}

func TestCheckSMTPUserNeedsPassword(t *testing.T) {
	h := checkHarness(t, at(sendTime))
	h.notifier = nil
	h.env[app.EnvConfig] = smtpConfig + "username = \"traffic\"\n" + "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"3000MB\""

	r := h.run("check")

	if r.code != 1 || !strings.Contains(r.stderr, "$"+app.EnvSMTPPassword+" is empty") {
		t.Errorf("got %d: %s", r.code, r.stderr)
	}
}

func TestCheckSendsOverSMTP(t *testing.T) {
	srv := newFakeSMTP(t)
	h := checkHarness(t, at(sendTime))
	h.notifier = nil
	h.env[app.EnvSMTPPassword] = "mail-secret"
	h.env[app.EnvConfig] = fmt.Sprintf(`
[smtp]
host     = "127.0.0.1"
port     = %d
tls      = "none"
username = "traffic"
from     = "Traffic <traffic@example.com>"
to       = ["ops@example.com", "oncall@example.com"]

[[address]]
address = "192.0.2.11"
label   = "lukas"
hourly  = "3000MB"
`, srv.port)

	r := h.run("check")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	mails := srv.received()
	if len(mails) != 1 {
		t.Fatalf("want one email, got %d", len(mails))
	}
	m := mails[0]
	if m.auth != "\x00traffic\x00mail-secret" {
		t.Errorf("AUTH PLAIN = %q", m.auth)
	}
	if m.from != "traffic@example.com" || strings.Join(m.to, ",") != "ops@example.com,oncall@example.com" {
		t.Errorf("envelope from %q to %v", m.from, m.to)
	}
	msg, err := mail.ReadMessage(strings.NewReader(m.data))
	if err != nil {
		t.Fatalf("not a valid email: %v\n%s", err, m.data)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if subject != "[traffic] 192.0.2.11 over hourly limit: 19.90 GB / 2.93 GB" {
		t.Errorf("Subject = %q", subject)
	}
	if got := msg.Header.Get("To"); got != "ops@example.com, oncall@example.com" {
		t.Errorf("To = %q", got)
	}
	body, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	if !strings.Contains(string(body), "Period:    hourly, 2026-12-02 18:00–19:00\r\n") {
		t.Errorf("body:\n%s", body)
	}
}

func countCalls(h *harness, call string) int {
	n := 0
	for _, c := range h.robot.calls {
		if c == call {
			n++
		}
	}
	return n
}

// fakeSMTP is just enough of an SMTP server for net/smtp: EHLO with AUTH
// PLAIN, MAIL, RCPT, DATA and QUIT. It records what each session delivered.
type fakeSMTP struct {
	t    *testing.T
	port int
	mu   sync.Mutex
	got  []smtpMail
}

type smtpMail struct {
	auth, from, data string
	to               []string
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &fakeSMTP{t: t, port: ln.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *fakeSMTP) received() []smtpMail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]smtpMail(nil), s.got...)
}

func (s *fakeSMTP) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	reply := func(line string) { fmt.Fprintf(conn, "%s\r\n", line) }
	reply("220 fake ESMTP")
	var m smtpMail
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch verb {
		case "EHLO", "HELO":
			reply("250-fake")
			reply("250 AUTH PLAIN")
		case "AUTH":
			parts := strings.Fields(line)
			if len(parts) == 3 {
				b, _ := base64.StdEncoding.DecodeString(parts[2])
				m.auth = string(b)
			}
			reply("235 ok")
		case "MAIL":
			m.from = strings.Trim(strings.TrimPrefix(line[len("MAIL FROM:"):], " "), "<>")
			reply("250 ok")
		case "RCPT":
			m.to = append(m.to, strings.Trim(line[len("RCPT TO:"):], " <>"))
			reply("250 ok")
		case "DATA":
			reply("354 go ahead")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(strings.TrimPrefix(l, "."))
			}
			m.data = data.String()
			s.mu.Lock()
			s.got = append(s.got, m)
			s.mu.Unlock()
			m = smtpMail{}
			reply("250 queued")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("502 not implemented")
		}
	}
}
