package app_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// The test seam: every test runs a whole command through app.Run with a fake
// Robot API, a fixed clock and a recording notifier, and checks only what
// comes out (stdout, stderr, exit code, messages sent).

const (
	testUser     = "#ws+test"
	testPassword = "secret"
)

// fakeRobot replays recorded JSON responses keyed by "METHOD /path"; for
// POST /traffic the key also has the query type and start, e.g.
// "POST /traffic day 2026-12-03T00", and for month queries the end too:
// "POST /traffic month 2026-12-01..2026-12-02".
type fakeRobot struct {
	t      *testing.T
	mu     sync.Mutex
	routes map[string]fakeResponse
	calls  []string
	forms  []url.Values // form of each POST, in order
}

type fakeResponse struct {
	status  int
	fixture string // file under testdata/robot
}

func newFakeRobot(t *testing.T) *fakeRobot {
	return &fakeRobot{t: t, routes: map[string]fakeResponse{}}
}

// on registers a response; fixture is relative to testdata/robot.
func (f *fakeRobot) on(methodPath string, status int, fixture string) *fakeRobot {
	f.routes[methodPath] = fakeResponse{status, fixture}
	return f
}

func (f *fakeRobot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			f.t.Errorf("fake Robot: bad form: %v", err)
		}
		if r.URL.Path == "/traffic" {
			key += " " + r.PostForm.Get("type") + " " + r.PostForm.Get("from")
			if r.PostForm.Get("type") == "month" {
				key += ".." + r.PostForm.Get("to")
			}
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, key)
	if r.Method == http.MethodPost {
		f.forms = append(f.forms, r.PostForm)
	}
	f.mu.Unlock()
	if u, p, ok := r.BasicAuth(); !ok || u != testUser || p != testPassword {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error":{"status":401,"code":"UNAUTHORIZED","message":"Unauthorized"}}`))
		return
	}
	resp, ok := f.routes[key]
	if !ok {
		f.t.Errorf("fake Robot: unexpected request %s", key)
		w.WriteHeader(http.StatusNotImplemented)
		return
	}
	body, err := os.ReadFile(filepath.Join("testdata", "robot", resp.fixture))
	if err != nil {
		f.t.Fatalf("fake Robot: %v", err)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.status)
	w.Write(body)
}

type recordingNotifier struct {
	sent []sentMessage
	// fail, when set, makes Send fail for the messages it returns an error for.
	fail func(subject string) error
}

type sentMessage struct{ subject, body string }

func (n *recordingNotifier) Send(_ context.Context, subject, body string) error {
	if n.fail != nil {
		if err := n.fail(subject); err != nil {
			return err
		}
	}
	n.sent = append(n.sent, sentMessage{subject, body})
	return nil
}

type harness struct {
	t        *testing.T
	robot    *fakeRobot
	env      map[string]string
	now      time.Time
	notifier *recordingNotifier // nil: the app builds its own (real SMTP)
}

type result struct {
	code           int
	stdout, stderr string
}

var berlin = mustLoadLocation("Europe/Berlin")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return &harness{
		t:     t,
		robot: newFakeRobot(t),
		env: map[string]string{
			app.EnvRobotUser:     testUser,
			app.EnvRobotPassword: testPassword,
		},
		now:      time.Date(2026, 12, 3, 15, 40, 0, 0, berlin),
		notifier: &recordingNotifier{},
	}
}

func (h *harness) run(args ...string) result {
	h.t.Helper()
	srv := httptest.NewServer(h.robot)
	defer srv.Close()
	var stdout, stderr bytes.Buffer
	var notifier app.Notifier
	if h.notifier != nil {
		notifier = h.notifier
	}
	code := app.Run(context.Background(), args, app.Deps{
		Stdout:       &stdout,
		Stderr:       &stderr,
		Getenv:       func(k string) string { return h.env[k] },
		RobotBaseURL: srv.URL,
		HTTPClient:   srv.Client(),
		Now:          func() time.Time { return h.now },
		Notifier:     notifier,
	})
	return result{code, stdout.String(), stderr.String()}
}
