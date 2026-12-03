package robot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Usage is traffic in GB, as Robot reports it.
type Usage struct {
	In  float64 `json:"in"`
	Out float64 `json:"out"`
	Sum float64 `json:"sum"`
}

// Location is the time zone Robot reports traffic in (CET/CEST).
var Location = mustLoadLocation("Europe/Berlin")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("loading time zone %s: %v", name, err))
	}
	return loc
}

// HourUsage is the Usage of one address in one hour.
type HourUsage struct {
	Address string
	// Start of the hour in Location. The hour ends one hour later.
	Start time.Time
	Usage Usage
}

// HourlyTraffic returns per-hour Usage for the given addresses on one day
// (day is interpreted in Location). Addresses are IPs or subnets in prefix
// notation. Hours that have not ended yet are reported by Robot as 0, so
// callers must only trust hours that ended before now. Addresses without
// data are absent from the result.
func (c *Client) HourlyTraffic(ctx context.Context, day time.Time, addrs []string) ([]HourUsage, error) {
	if len(addrs) == 0 {
		return nil, nil
	}
	day = day.In(Location)
	date := day.Format("2006-01-02")
	form := url.Values{
		"type":          {"day"},
		"from":          {date + "T00"},
		"to":            {date + "T24"}, // `to` excludes its hour; T24 includes 23:00–24:00.
		"single_values": {"true"},
	}
	for _, a := range addrs {
		if ip, _, isSubnet := strings.Cut(a, "/"); isSubnet {
			form.Add("subnet[]", ip)
		} else {
			form.Add("ip[]", a)
		}
	}
	var wire struct {
		Traffic struct {
			// An object keyed by address, or [] when there is no data.
			Data json.RawMessage `json:"data"`
		} `json:"traffic"`
	}
	if err := c.do(ctx, "POST", "/traffic", form, &wire); err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("querying traffic for %s: %w", date, err)
	}
	data := bytes.TrimSpace(wire.Traffic.Data)
	if len(data) == 0 || data[0] == '[' {
		return nil, nil
	}
	var byAddr map[string]map[string]Usage
	if err := json.Unmarshal(data, &byAddr); err != nil {
		return nil, fmt.Errorf("decoding traffic for %s: %w", date, err)
	}
	var out []HourUsage
	for addr, hours := range byAddr {
		for key, u := range hours {
			h, err := strconv.Atoi(key)
			if err != nil || h < 0 || h > 23 {
				return nil, fmt.Errorf("traffic for %s: unexpected hour key %q", date, key)
			}
			start := time.Date(day.Year(), day.Month(), day.Day(), h, 0, 0, 0, Location)
			out = append(out, HourUsage{Address: addr, Start: start, Usage: u})
		}
	}
	return out, nil
}
