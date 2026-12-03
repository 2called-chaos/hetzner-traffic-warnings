package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/robot"
)

// Address markers shown by `addresses`.
const (
	markMonitored   = "monitored"
	markDisabled    = "disabled"
	markNotInConfig = "not in config"
)

type addressJSON struct {
	Address string `json:"address"`
	Kind    string `json:"kind"` // "ip" or "subnet"
	Status  string `json:"status"`
	Label   string `json:"label,omitempty"`
	Hourly  string `json:"hourly,omitempty"`
	Daily   string `json:"daily,omitempty"`
	Monthly string `json:"monthly,omitempty"`
}

func runAddresses(ctx context.Context, args []string, d Deps) error {
	fs := newFlagSet("addresses", d)
	asJSON := fs.Bool("json", false, "print JSON instead of a table")
	cfgPath := configFlag(fs)
	positional, err := parseInterspersed(fs, args)
	if err != nil {
		return err
	}
	if len(positional) != 1 {
		return usageError{"addresses needs exactly one server number or name"}
	}
	cfg, haveCfg, err := loadConfig(*cfgPath, d)
	if err != nil {
		return err
	}
	if !haveCfg {
		fmt.Fprintln(d.Stderr, "note: no config given, so every address shows as \"not in config\"")
	}
	client, err := robotClient(d)
	if err != nil {
		return err
	}
	servers, err := client.Servers(ctx)
	if err != nil {
		return err
	}
	server, err := findServer(servers, positional[0])
	if err != nil {
		return err
	}

	var rows []addressJSON
	add := func(addr, kind string) {
		row := addressJSON{Address: addr, Kind: kind, Status: markNotInConfig}
		if a, ok := cfg.Find(addr); ok {
			row.Status = markMonitored
			if !a.Enabled {
				row.Status = markDisabled
			}
			row.Label = a.Label
			if a.Hourly != nil {
				row.Hourly = a.Hourly.FormatMB()
			}
			if a.Daily != nil {
				row.Daily = a.Daily.FormatMB()
			}
			if a.Monthly != nil {
				row.Monthly = a.Monthly.FormatGB()
			}
		}
		rows = append(rows, row)
	}
	for _, ip := range server.IPs {
		add(ip, "ip")
	}
	for _, sn := range server.Subnets {
		add(sn.String(), "subnet")
	}

	if *asJSON {
		if rows == nil {
			rows = []addressJSON{}
		}
		enc := json.NewEncoder(d.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	}
	fmt.Fprintf(d.Stdout, "Server %d %s\n", server.Number, server.Name)
	tw := tabwriter.NewWriter(d.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ADDRESS\tSTATUS\tLABEL\tHOURLY\tDAILY\tMONTHLY")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Address, r.Status, dash(r.Label), dash(r.Hourly), dash(r.Daily), dash(r.Monthly))
	}
	return tw.Flush()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// findServer matches a server by number, or by name (case-insensitive).
func findServer(servers []robot.Server, ref string) (robot.Server, error) {
	if n, err := strconv.Atoi(ref); err == nil {
		for _, s := range servers {
			if s.Number == n {
				return s, nil
			}
		}
		return robot.Server{}, fmt.Errorf("no server with number %d; run `servers` to list them", n)
	}
	var matches []robot.Server
	for _, s := range servers {
		if strings.EqualFold(s.Name, ref) {
			matches = append(matches, s)
		}
	}
	switch len(matches) {
	case 0:
		return robot.Server{}, fmt.Errorf("no server named %q; run `servers` to list them", ref)
	case 1:
		return matches[0], nil
	default:
		nums := make([]string, len(matches))
		for i, s := range matches {
			nums[i] = strconv.Itoa(s.Number)
		}
		return robot.Server{}, fmt.Errorf("several servers are named %q (%s); use the number instead", ref, strings.Join(nums, ", "))
	}
}
