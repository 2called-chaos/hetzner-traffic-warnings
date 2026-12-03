package app

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/robot"
)

// stringList is a repeatable string flag.
type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// runExport prints the Limit Export: the account's IPs and subnets with the
// limits Robot currently holds, as TOML that the config loader accepts.
func runExport(ctx context.Context, args []string, d Deps) error {
	fs := newFlagSet("export", d)
	var serverRefs stringList
	fs.Var(&serverRefs, "server", "only export this server's addresses (number or name; repeatable)")
	onlyMissing := fs.Bool("only-missing", false, "leave out addresses that are already in the config")
	cfgPath := configFlag(fs)
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) > 0 {
		return usageError{fmt.Sprintf("export takes no arguments, got %q", positional)}
	}
	cfg, haveCfg, err := loadConfig(*cfgPath, d)
	if err != nil {
		return err
	}
	if *onlyMissing && !haveCfg {
		return usageError{"--only-missing needs a config (--config, $" + EnvConfigFile + " or $" + EnvConfig + ")"}
	}
	client, err := robotClient(d)
	if err != nil {
		return err
	}
	servers, err := client.Servers(ctx)
	if err != nil {
		return err
	}
	wanted := map[int]bool{}
	for _, ref := range serverRefs {
		s, err := findServer(servers, ref)
		if err != nil {
			return err
		}
		wanted[s.Number] = true
	}
	addrs, err := client.Addresses(ctx)
	if err != nil {
		return err
	}

	// Group by server, in the order `servers` lists them; addresses whose
	// server is unknown (should not happen) go last.
	byServer := map[int][]robot.AccountAddress{}
	for _, a := range addrs {
		if len(wanted) > 0 && !wanted[a.ServerNumber] {
			continue
		}
		if *onlyMissing {
			if _, ok := cfg.Find(a.Address); ok {
				continue
			}
		}
		byServer[a.ServerNumber] = append(byServer[a.ServerNumber], a)
	}
	order := make([]int, 0, len(servers))
	names := map[int]string{}
	for _, s := range servers {
		order = append(order, s.Number)
		names[s.Number] = s.Name
	}
	for n := range byServer {
		if _, ok := names[n]; !ok {
			order = append(order, n)
		}
	}

	w := d.Stdout
	fmt.Fprintf(w, "# Monitored Addresses exported from Hetzner Robot on %s.\n", d.Now().Format("2006-01-02"))
	fmt.Fprintln(w, "# Limits: hourly and daily in MB, monthly in GB; 1 GB = 1024 MB, as in Robot.")
	fmt.Fprintln(w, "# Leave out a limit to have no limit for that period.")
	if !*onlyMissing {
		fmt.Fprint(w, smtpTemplate)
	}
	count := 0
	for _, n := range order {
		list := byServer[n]
		if len(list) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n# Server %d %s\n", n, names[n])
		for _, a := range list {
			writeAddress(w, a)
			count++
		}
	}
	if count == 0 {
		fmt.Fprintln(w, "\n# Nothing to export.")
	}
	return nil
}

func writeAddress(w io.Writer, a robot.AccountAddress) {
	fmt.Fprintln(w, "[[address]]")
	fmt.Fprintf(w, "address = %s\n", strconv.Quote(a.Address))
	if a.Limits == nil {
		fmt.Fprintln(w, "enabled = true")
		fmt.Fprintln(w, "# Robot no longer reports traffic limits; set them yourself, e.g.:")
		fmt.Fprintln(w, "# hourly  = \"1000MB\"")
		fmt.Fprintln(w, "# daily   = \"10000MB\"")
		fmt.Fprintln(w, "# monthly = \"100GB\"")
		fmt.Fprintln(w)
		return
	}
	fmt.Fprintf(w, "enabled = %t\n", a.Limits.Warnings)
	if a.Limits.HourlyMB > 0 {
		fmt.Fprintf(w, "hourly  = \"%dMB\"\n", a.Limits.HourlyMB)
	}
	if a.Limits.DailyMB > 0 {
		fmt.Fprintf(w, "daily   = \"%dMB\"\n", a.Limits.DailyMB)
	}
	if a.Limits.MonthlyGB > 0 {
		fmt.Fprintf(w, "monthly = \"%dGB\"\n", a.Limits.MonthlyGB)
	}
	fmt.Fprintln(w)
}

// smtpTemplate is a commented-out state_file and [smtp] table for a new
// config. It must come before the first [[address]], as TOML requires.
const smtpTemplate = `
# Remember sent Warnings and catch up after missed runs (needs a disk that
# persists between runs; leave out to run stateless with --lookback).
# state_file = "/var/lib/hetzner-traffic-warnings/state.json"

# Where Warnings are emailed. The password comes only from $` + EnvSMTPPassword + `.
# [smtp]
# host     = "smtp.example.com"
# port     = 587              # default: 587 for starttls, 465 for tls, 25 for none
# tls      = "starttls"       # starttls (default), tls or none
# username = "traffic@example.com"   # leave out if the server needs no login
# from     = "Traffic Warnings <traffic@example.com>"
# to       = ["ops@example.com"]
`
