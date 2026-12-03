// Package app wires the commands together. Run is the single entry point
// used by main and by the tests.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"time"

	"hetzner-traffic-warnings/internal/robot"
)

// Environment variables read by the program. Secrets are only ever read from
// the environment, never from the config.
const (
	EnvRobotUser     = "HETZNER_ROBOT_USER"
	EnvRobotPassword = "HETZNER_ROBOT_PASSWORD"
)

// Notifier sends a message to the configured recipients.
type Notifier interface {
	Send(ctx context.Context, subject, body string) error
}

// Deps is everything Run needs from the outside world. Tests swap in a fake
// Robot API (RobotBaseURL), a fixed clock (Now) and a recording Notifier.
type Deps struct {
	Stdout       io.Writer
	Stderr       io.Writer
	Getenv       func(string) string
	RobotBaseURL string
	HTTPClient   *http.Client
	Now          func() time.Time
	Notifier     Notifier
}

// usageError means the command line was wrong; Run exits with code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

const usage = `Usage: hetzner-traffic-warnings <command> [flags]

Commands:
  servers      List the account's servers
`

// Run runs one command and returns the process exit code.
func Run(ctx context.Context, args []string, d Deps) int {
	err := run(ctx, args, d)
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	var ue usageError
	if errors.As(err, &ue) {
		fmt.Fprintf(d.Stderr, "error: %s\n\n%s", ue.msg, usage)
		return 2
	}
	fmt.Fprintf(d.Stderr, "error: %s\n", err)
	return 1
}

func run(ctx context.Context, args []string, d Deps) error {
	if len(args) == 0 {
		return usageError{"missing command"}
	}
	switch args[0] {
	case "servers":
		return runServers(ctx, args[1:], d)
	case "help", "-h", "--help":
		fmt.Fprint(d.Stdout, usage)
		return nil
	default:
		return usageError{fmt.Sprintf("unknown command %q", args[0])}
	}
}

func newFlagSet(name string, d Deps) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(d.Stderr)
	return fs
}

func robotClient(d Deps) (*robot.Client, error) {
	user, password := d.Getenv(EnvRobotUser), d.Getenv(EnvRobotPassword)
	var missing []string
	if user == "" {
		missing = append(missing, EnvRobotUser)
	}
	if password == "" {
		missing = append(missing, EnvRobotPassword)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing environment variable(s) %v: set them to a Robot webservice user (Robot → Settings → Web service and app settings)", missing)
	}
	return &robot.Client{BaseURL: d.RobotBaseURL, User: user, Password: password, HTTP: d.HTTPClient}, nil
}
