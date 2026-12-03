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
	form := addressForm(addrs)
	form.Set("type", "day")
	form.Set("from", date+"T00")
	form.Set("to", date+"T24") // `to` excludes its hour; T24 includes 23:00–24:00.
	form.Set("single_values", "true")
	var byAddr map[string]map[string]Usage
	if err := c.traffic(ctx, form, date, &byAddr); err != nil {
		return nil, err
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

// DayUsage is the Usage of one address on one day.
type DayUsage struct {
	Address string
	// Day is midnight at the start of the day, in Location.
	Day   time.Time
	Usage Usage
}

// DailyTraffic returns per-day Usage for the given addresses from day `from`
// through day `to`, both included (interpreted in Location). Both must be in
// the same month: Robot refuses queries that cross a month boundary.
// Addresses without data are absent from the result.
func (c *Client) DailyTraffic(ctx context.Context, from, to time.Time, addrs []string) ([]DayUsage, error) {
	if len(addrs) == 0 {
		return nil, nil
	}
	from, to = from.In(Location), to.In(Location)
	if from.Year() != to.Year() || from.Month() != to.Month() || to.Day() < from.Day() {
		return nil, fmt.Errorf("daily traffic: %s – %s must lie within one month", from.Format("2006-01-02"), to.Format("2006-01-02"))
	}
	span := from.Format("2006-01-02") + " – " + to.Format("2006-01-02")
	form := addressForm(addrs)
	form.Set("type", "month")
	form.Set("from", from.Format("2006-01-02"))
	form.Set("to", to.Format("2006-01-02")) // `to` includes its day.
	form.Set("single_values", "true")
	var byAddr map[string]map[string]Usage
	if err := c.traffic(ctx, form, span, &byAddr); err != nil {
		return nil, err
	}
	var out []DayUsage
	for addr, days := range byAddr {
		for key, u := range days {
			d, err := strconv.Atoi(key)
			if err != nil || d < 1 || d > 31 {
				return nil, fmt.Errorf("traffic for %s: unexpected day key %q", span, key)
			}
			day := time.Date(from.Year(), from.Month(), d, 0, 0, 0, 0, Location)
			out = append(out, DayUsage{Address: addr, Day: day, Usage: u})
		}
	}
	return out, nil
}

func addressForm(addrs []string) url.Values {
	form := url.Values{}
	for _, a := range addrs {
		if ip, _, isSubnet := strings.Cut(a, "/"); isSubnet {
			form.Add("subnet[]", ip) // Robot wants the subnet without its mask.
		} else {
			form.Add("ip[]", a)
		}
	}
	return form
}

// traffic runs a POST /traffic query and decodes its data, keyed by address,
// into out. No data (Robot answers [] or 404) leaves out untouched.
func (c *Client) traffic(ctx context.Context, form url.Values, span string, out any) error {
	var wire struct {
		Traffic struct {
			// An object keyed by address, or [] when there is no data.
			Data json.RawMessage `json:"data"`
		} `json:"traffic"`
	}
	if err := c.do(ctx, "POST", "/traffic", form, &wire); err != nil {
		if IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("querying traffic for %s: %w", span, err)
	}
	data := bytes.TrimSpace(wire.Traffic.Data)
	if len(data) == 0 || data[0] == '[' {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decoding traffic for %s: %w", span, err)
	}
	return nil
}

// Add returns the sum of two Usages.
func (u Usage) Add(v Usage) Usage {
	return Usage{In: u.In + v.In, Out: u.Out + v.Out, Sum: u.Sum + v.Sum}
}
