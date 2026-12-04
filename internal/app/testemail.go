package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/robot"
)

// runTestEmail sends one email through the config's [smtp] settings, so the
// mail setup can be checked before a real Warning depends on it.
func runTestEmail(ctx context.Context, args []string, d Deps) error {
	fs := newFlagSet("test-email", d)
	cfgPath := configFlag(fs)
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return usageError{fmt.Sprintf("test-email takes no arguments, got %q", positional)}
	}
	cfg, haveCfg, err := loadConfig(*cfgPath, d)
	if err != nil {
		return err
	}
	if !haveCfg {
		return usageError{"test-email needs a config (--config, $" + EnvConfigFile + " or $" + EnvConfig + ")"}
	}
	if cfg.SMTP == nil {
		return fmt.Errorf("the config has no [smtp] table; add one (see `export` for a template)")
	}
	notifier, err := newNotifier(cfg, d)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "unknown host"
	}
	version := d.Version
	if version == "" {
		version = "unknown"
	}
	now := d.Now().In(robot.Location)
	subject := "[traffic] test email from hetzner-traffic-warnings"
	body := fmt.Sprintf(`This is a test email from hetzner-traffic-warnings.
If you can read it, Warnings will reach you the same way.

Sent from: %s
Sent at:   %s
Version:   %s
`, host, now.Format("2006-01-02 15:04:05 MST"), version)
	if err := notifier.Send(ctx, subject, body); err != nil {
		return fmt.Errorf("sending test email: %w", err)
	}
	fmt.Fprintf(d.Stdout, "sent a test email to %s via %s:%d\n", strings.Join(cfg.SMTP.To, ", "), cfg.SMTP.Host, cfg.SMTP.Port)
	return nil
}
