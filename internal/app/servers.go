package app

import (
	"context"
	"encoding/json"
	"fmt"
	"text/tabwriter"
)

type serverJSON struct {
	Number           int      `json:"number"`
	Name             string   `json:"name"`
	Product          string   `json:"product"`
	DC               string   `json:"dc"`
	IPv4             string   `json:"ipv4"`
	IPv6Net          string   `json:"ipv6_net"`
	Status           string   `json:"status"`
	Cancelled        bool     `json:"cancelled"`
	CancellationDate string   `json:"cancellation_date,omitempty"`
	IPs              []string `json:"ips"`
	Subnets          []string `json:"subnets"`
}

func runServers(ctx context.Context, args []string, d Deps) error {
	fs := newFlagSet("servers", d)
	asJSON := fs.Bool("json", false, "print JSON instead of a table")
	// servers needs no config; --config is accepted so that one command
	// line prefix works for every command.
	configFlag(fs)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return usageError{fmt.Sprintf("servers takes no arguments, got %q", fs.Args())}
	}
	client, err := robotClient(d)
	if err != nil {
		return err
	}
	servers, err := client.Servers(ctx)
	if err != nil {
		return err
	}

	if *asJSON {
		out := make([]serverJSON, 0, len(servers))
		for _, s := range servers {
			subnets := make([]string, 0, len(s.Subnets))
			for _, sn := range s.Subnets {
				subnets = append(subnets, sn.String())
			}
			ips := s.IPs
			if ips == nil {
				ips = []string{}
			}
			out = append(out, serverJSON{
				Number: s.Number, Name: s.Name, Product: s.Product, DC: s.DC,
				IPv4: s.IPv4, IPv6Net: s.IPv6Net, Status: s.Status,
				Cancelled: s.Canceled, CancellationDate: s.CancellationDate,
				IPs: ips, Subnets: subnets,
			})
		}
		enc := json.NewEncoder(d.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}

	tw := tabwriter.NewWriter(d.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NUMBER\tNAME\tPRODUCT\tDC\tIPV4\tIPV6\tSTATUS")
	for _, s := range servers {
		status := s.Status
		if s.Canceled {
			status = "cancelled until " + s.CancellationDate
		}
		ipv6 := s.IPv6Net
		if ipv6 != "" {
			ipv6 += "/64"
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", s.Number, s.Name, s.Product, s.DC, s.IPv4, ipv6, status)
	}
	return tw.Flush()
}
