// Package warn decides which Warnings are due: given hour-by-hour Usage and
// the Traffic Limits, it finds the Limit Periods whose limit was crossed
// within a time window.
package warn

import (
	"sort"
	"time"

	"hetzner-traffic-warnings/internal/config"
	"hetzner-traffic-warnings/internal/robot"
)

// Kind is the kind of Limit Period.
type Kind string

const (
	Hourly  Kind = "hourly"
	Daily   Kind = "daily"
	Monthly Kind = "monthly"
)

// Warning says a Monitored Address went over a Traffic Limit.
type Warning struct {
	Address config.Address
	Kind    Kind
	// Window is the stretch of time the Usage covers: the hour itself for
	// hourly Warnings; for daily and monthly, the period's start up to the end
	// of the hour in which the limit was crossed.
	WindowStart, WindowEnd time.Time
	Usage                  robot.Usage // GB
	Limit                  config.Size
}

// Window is the half-open interval (From, To]: an hour counts when it ended
// after From and no later than To.
type Window struct{ From, To time.Time }

func (w Window) containsEnd(end time.Time) bool { return end.After(w.From) && !end.After(w.To) }

// over reports whether usage (GB) is over limit, using Robot's 1 GB = 1024 MB.
func over(u robot.Usage, limit config.Size) bool {
	return u.Sum*config.MBPerGB > limit.MB()
}

// Find returns the Warnings due in window, ordered by time, then address.
// hours may contain hours outside the window and unfinished hours; only
// hours that ended within the window can trigger a Warning.
func Find(addrs []config.Address, hours []robot.HourUsage, window Window) []Warning {
	byAddr := map[string]config.Address{}
	for _, a := range addrs {
		if a.Enabled {
			byAddr[a.Address] = a
		}
	}
	var out []Warning
	for _, h := range hours {
		a, ok := lookup(byAddr, h.Address)
		if !ok || a.Hourly == nil {
			continue
		}
		end := h.Start.Add(time.Hour)
		if !window.containsEnd(end) {
			continue
		}
		if over(h.Usage, *a.Hourly) {
			out = append(out, Warning{Address: a, Kind: Hourly, WindowStart: h.Start, WindowEnd: end, Usage: h.Usage, Limit: *a.Hourly})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].WindowEnd.Equal(out[j].WindowEnd) {
			return out[i].WindowEnd.Before(out[j].WindowEnd)
		}
		if out[i].Address.Address != out[j].Address.Address {
			return out[i].Address.Address < out[j].Address.Address
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

func lookup(byAddr map[string]config.Address, addr string) (config.Address, bool) {
	key, err := config.Canonical(addr)
	if err != nil {
		return config.Address{}, false
	}
	a, ok := byAddr[key]
	return a, ok
}
