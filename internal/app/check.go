package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"hetzner-traffic-warnings/internal/config"
	"hetzner-traffic-warnings/internal/robot"
	"hetzner-traffic-warnings/internal/warn"
)

// maxLookback caps how far back one run looks; each day in the window costs
// one /traffic request (200 per hour allowed).
const maxLookback = 24 * time.Hour

func runCheck(ctx context.Context, args []string, d Deps) error {
	fs := newFlagSet("check", d)
	dryRun := fs.Bool("dry-run", false, "print the Warnings instead of sending them")
	lookback := fs.Duration("lookback", time.Hour, "warn about hours that ended within this long before now; match it to the schedule (max 24h)")
	cfgPath := configFlag(fs)
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return usageError{fmt.Sprintf("check takes no arguments, got %q", positional)}
	}
	if *lookback <= 0 || *lookback > maxLookback {
		return usageError{fmt.Sprintf("--lookback must be between 0 and %s, got %s", maxLookback, *lookback)}
	}
	cfg, haveCfg, err := loadConfig(*cfgPath, d)
	if err != nil {
		return err
	}
	if !haveCfg {
		return usageError{"check needs a config (--config, $" + EnvConfigFile + " or $" + EnvConfig + "); create one with `export`"}
	}
	if !*dryRun && d.Notifier == nil {
		return fmt.Errorf("no way to send Warnings is configured yet; use --dry-run")
	}
	client, err := robotClient(d)
	if err != nil {
		return err
	}

	now := d.Now().In(robot.Location)
	window := warn.Window{From: now.Add(-*lookback), To: now}

	if err := logUnlisted(ctx, client, cfg, d.Stderr); err != nil {
		return err
	}

	var monitored []string
	for _, a := range cfg.Addresses {
		if a.Enabled {
			monitored = append(monitored, a.Address)
		}
	}
	traffic, err := fetchTraffic(ctx, client, cfg, monitored, window)
	if err != nil {
		return err
	}
	warnings := warn.Find(cfg.Addresses, traffic, window)
	fmt.Fprintf(d.Stderr, "checked %d address(es) for limits crossed in hours ending %s – %s: %d Warning(s)\n",
		len(monitored), window.From.Format("2006-01-02 15:04"), window.To.Format("2006-01-02 15:04 MST"), len(warnings))
	if *dryRun {
		for _, w := range warnings {
			fmt.Fprintln(d.Stdout, describe(w))
		}
		return nil
	}
	for _, w := range warnings {
		if err := d.Notifier.Send(ctx, describe(w), describe(w)); err != nil {
			return fmt.Errorf("sending Warning %q: %w", describe(w), err)
		}
	}
	return nil
}

// fetchTraffic gets what warn.Find needs for window: the hours of every day
// with an hour ending in the window, and, when a monthly limit is set, the
// per-day Usage of those days' months up to the day before. That is one
// request per day plus one per month.
func fetchTraffic(ctx context.Context, client *robot.Client, cfg *config.Config, monitored []string, window warn.Window) (warn.Traffic, error) {
	var t warn.Traffic
	if len(monitored) == 0 {
		return t, nil
	}
	var days []time.Time
	// Hours that end within (From, To] start within (From-1h, To-1h].
	for day := midnight(window.From.Add(-time.Hour)); !day.After(window.To.Add(-time.Hour)); day = day.AddDate(0, 0, 1) {
		days = append(days, day)
		h, err := client.HourlyTraffic(ctx, day, monitored)
		if err != nil {
			return t, err
		}
		t.Hours = append(t.Hours, h...)
	}
	if !anyMonthly(cfg) {
		return t, nil
	}
	// The last day before each window day, per month; a window day on the
	// 1st needs nothing.
	var lastBefore []time.Time
	for _, day := range days {
		if day.Day() == 1 {
			continue
		}
		prev := day.AddDate(0, 0, -1)
		if n := len(lastBefore); n > 0 && lastBefore[n-1].Month() == prev.Month() {
			lastBefore[n-1] = prev
		} else {
			lastBefore = append(lastBefore, prev)
		}
	}
	for _, to := range lastBefore {
		from := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, to.Location())
		d, err := client.DailyTraffic(ctx, from, to, monitored)
		if err != nil {
			return t, err
		}
		t.Days = append(t.Days, d...)
	}
	return t, nil
}

func anyMonthly(cfg *config.Config) bool {
	for _, a := range cfg.Addresses {
		if a.Enabled && a.Monthly != nil {
			return true
		}
	}
	return false
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// logUnlisted notes every IP or subnet on the account that the config
// doesn't list, so a new Server doesn't go unmonitored unnoticed.
func logUnlisted(ctx context.Context, client *robot.Client, cfg *config.Config, w io.Writer) error {
	accountAddrs, err := client.Addresses(ctx)
	if err != nil {
		return err
	}
	var unlisted []string
	for _, a := range accountAddrs {
		if _, ok := cfg.Find(a.Address); !ok {
			unlisted = append(unlisted, a.Address)
		}
	}
	if len(unlisted) > 0 {
		fmt.Fprintf(w, "note: not in config, so not monitored: %s (add them with `export --only-missing`)\n", strings.Join(unlisted, ", "))
	}
	return nil
}

// describe is a one-line summary of a Warning, using Robot's units: MB for
// hourly and daily, GB for monthly.
func describe(w warn.Warning) string {
	label := ""
	if w.Address.Label != "" {
		label = " (" + w.Address.Label + ")"
	}
	return fmt.Sprintf("%s%s over %s limit %s: %s / %s (in %s, out %s)",
		w.Address.Address, label, w.Kind, formatWindow(w.WindowStart, w.WindowEnd),
		formatAmount(w.Kind, w.Usage.Sum), formatLimit(w.Kind, w.Limit),
		formatAmount(w.Kind, w.Usage.In), formatAmount(w.Kind, w.Usage.Out))
}

// formatWindow prints "2026-12-03 14:00–15:00", or with both dates when the
// window spans days ("2026-12-01 00:00 – 2026-12-02 19:00"). An end at
// midnight is written as 24:00 of the same day, as Robot does.
func formatWindow(start, end time.Time) string {
	endDay, endClock := end.Format("2006-01-02"), end.Format("15:04")
	if end.Hour() == 0 && end.Minute() == 0 {
		endDay, endClock = end.Add(-time.Minute).Format("2006-01-02"), "24:00"
	}
	if start.Format("2006-01-02") == endDay {
		return start.Format("2006-01-02 15:04") + "–" + endClock
	}
	return start.Format("2006-01-02 15:04") + " – " + endDay + " " + endClock
}

func formatAmount(k warn.Kind, gb float64) string {
	if k == warn.Monthly {
		return fmt.Sprintf("%.2f GB", gb)
	}
	return fmt.Sprintf("%.1f MB", gb*config.MBPerGB)
}

func formatLimit(k warn.Kind, s config.Size) string {
	if k == warn.Monthly {
		return fmt.Sprintf("%g GB", s.GB())
	}
	return fmt.Sprintf("%g MB", s.MB())
}
