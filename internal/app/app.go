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
	"os"
	"strings"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/config"
	"github.com/2called-chaos/hetzner-traffic-warnings/internal/robot"
)

// Environment variables read by the program. Secrets are only ever read from
// the environment, never from the config.
const (
	EnvRobotUser     = "HETZNER_ROBOT_USER"
	EnvRobotPassword = "HETZNER_ROBOT_PASSWORD"
	EnvConfigFile    = "HTW_CONFIG_FILE" // path to the TOML config
	EnvConfig        = "HTW_CONFIG"      // the whole TOML config as a value
	EnvSMTPPassword  = "HTW_SMTP_PASSWORD"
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
	Version      string
}

// usageError means the command line was wrong; Run exits with code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

const usage = `Usage: hetzner-traffic-warnings [--config <path>] <command> [flags]

Commands:
  check                 Warn about Traffic Limits crossed since the last run
                        [--dry-run] [--lookback 1h]
  servers               List the account's servers
  addresses <server>    List a server's IPs and subnets and whether the config covers them
  export                Print the account's addresses and Robot's limits as config TOML
                        [--server <number|name>]... [--only-missing]
  test-email            Send one test email through the config's [smtp] settings
  version               Print the version

The config is read from --config <path> (before or after the command), else
from the file named by $HTW_CONFIG_FILE, else from the TOML document in
$HTW_CONFIG.
Secrets come from the environment only: $HETZNER_ROBOT_USER,
$HETZNER_ROBOT_PASSWORD and $HTW_SMTP_PASSWORD.

https://github.com/2called-chaos/hetzner-traffic-warnings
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
	global, args, err := globalFlags(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return usageError{"missing command"}
	}
	// Flags given before the command are passed on to it, ahead of its own.
	cmdArgs := append(global, args[1:]...)
	switch args[0] {
	case "servers":
		return runServers(ctx, cmdArgs, d)
	case "addresses":
		return runAddresses(ctx, cmdArgs, d)
	case "export":
		return runExport(ctx, cmdArgs, d)
	case "check":
		return runCheck(ctx, cmdArgs, d)
	case "test-email":
		return runTestEmail(ctx, cmdArgs, d)
	case "help", "-h", "--help":
		fmt.Fprint(d.Stdout, usage)
		return nil
	case "version", "--version":
		v := d.Version
		if v == "" {
			v = "unknown"
		}
		fmt.Fprintln(d.Stdout, "hetzner-traffic-warnings", v)
		return nil
	default:
		return usageError{fmt.Sprintf("unknown command %q", args[0])}
	}
}

// globalFlags splits off the flags that may come before the command: only
// --config, which every command accepts.
func globalFlags(args []string) (global, rest []string, err error) {
	for len(args) > 0 {
		a := args[0]
		switch {
		case a == "--config" || a == "-config":
			if len(args) < 2 {
				return nil, nil, usageError{a + " needs a path"}
			}
			global, args = append(global, "--config", args[1]), args[2:]
		case strings.HasPrefix(a, "--config=") || strings.HasPrefix(a, "-config="):
			global, args = append(global, a), args[1:]
		default:
			return global, args, nil
		}
	}
	return global, args, nil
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

// configFlag registers --config on fs.
func configFlag(fs *flag.FlagSet) *string {
	return fs.String("config", "", "path to the TOML config (default: $"+EnvConfigFile+", else $"+EnvConfig+")")
}

// loadConfig loads the config from --config, $HTW_CONFIG_FILE or $HTW_CONFIG,
// in that order. ok is false when none of them is set.
func loadConfig(flagPath string, d Deps) (cfg *config.Config, ok bool, err error) {
	path := flagPath
	if path == "" {
		path = d.Getenv(EnvConfigFile)
	}
	if path != "" {
		doc, err := os.ReadFile(path)
		if err != nil {
			return nil, false, fmt.Errorf("reading config: %w", err)
		}
		cfg, err := config.Parse(path, string(doc))
		return cfg, err == nil, err
	}
	if doc := d.Getenv(EnvConfig); doc != "" {
		cfg, err := config.Parse("$"+EnvConfig, doc)
		return cfg, err == nil, err
	}
	return &config.Config{}, false, nil
}

// parseInterspersed parses flags that may appear before or after positional
// arguments (the flag package alone stops at the first positional one).
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}
