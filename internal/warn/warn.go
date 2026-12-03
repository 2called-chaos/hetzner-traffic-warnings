// Package warn decides which Warnings are due: given hour-by-hour Usage and
// the Traffic Limits, it finds the Limit Periods whose limit was crossed
// within a time window.
package warn

import (
	"sort"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/config"
	"github.com/2called-chaos/hetzner-traffic-warnings/internal/robot"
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

// Traffic is the Usage Find works from.
type Traffic struct {
	// Hours holds per-hour Usage of every day that has an hour ending in the
	// window, from that day's midnight on (daily and monthly totals start
	// there). It may contain unfinished hours; they are ignored.
	Hours []robot.HourUsage
	// Days holds per-day Usage of the earlier days of the same month as each
	// of those days, for monthly totals. Days on or after a day in Hours are
	// never counted towards it.
	Days []robot.DayUsage
}

// Find returns the Warnings due in window, ordered by time, then address,
// then kind. A limit's Warning is due when its Limit Period's running total
// first goes over the limit in an hour that ended within the window.
func Find(addrs []config.Address, t Traffic, window Window) []Warning {
	byAddr := map[string]config.Address{}
	for _, a := range addrs {
		if a.Enabled {
			byAddr[a.Address] = a
		}
	}

	type dayKey struct {
		addr string
		day  string // YYYY-MM-DD in robot.Location
	}
	byDay := map[dayKey][]robot.HourUsage{}
	for _, h := range t.Hours {
		a, ok := lookup(byAddr, h.Address)
		if !ok {
			continue
		}
		k := dayKey{a.Address, h.Start.In(robot.Location).Format("2006-01-02")}
		byDay[k] = append(byDay[k], h)
	}

	var out []Warning
	for k, hours := range byDay {
		a := byAddr[k.addr]
		sort.SliceStable(hours, func(i, j int) bool { return hours[i].Start.Before(hours[j].Start) })
		dayStart := midnight(hours[0].Start)
		monthStart := time.Date(dayStart.Year(), dayStart.Month(), 1, 0, 0, 0, 0, robot.Location)
		day := robot.Usage{}
		month := monthBefore(t.Days, a.Address, dayStart)
		for _, h := range hours {
			end := h.Start.Add(time.Hour)
			if end.After(window.To) {
				break // not ended yet: Robot reports 0 for it
			}
			dayBefore, monthBefore := day, month
			day, month = day.Add(h.Usage), month.Add(h.Usage)
			if !window.containsEnd(end) {
				continue
			}
			if a.Hourly != nil && over(h.Usage, *a.Hourly) {
				out = append(out, Warning{Address: a, Kind: Hourly, WindowStart: h.Start, WindowEnd: end, Usage: h.Usage, Limit: *a.Hourly})
			}
			if a.Daily != nil && !over(dayBefore, *a.Daily) && over(day, *a.Daily) {
				out = append(out, Warning{Address: a, Kind: Daily, WindowStart: dayStart, WindowEnd: end, Usage: day, Limit: *a.Daily})
			}
			if a.Monthly != nil && !over(monthBefore, *a.Monthly) && over(month, *a.Monthly) {
				out = append(out, Warning{Address: a, Kind: Monthly, WindowStart: monthStart, WindowEnd: end, Usage: month, Limit: *a.Monthly})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].WindowEnd.Equal(out[j].WindowEnd) {
			return out[i].WindowEnd.Before(out[j].WindowEnd)
		}
		if out[i].Address.Address != out[j].Address.Address {
			return out[i].Address.Address < out[j].Address.Address
		}
		return kindOrder[out[i].Kind] < kindOrder[out[j].Kind]
	})
	return out
}

var kindOrder = map[Kind]int{Hourly: 0, Daily: 1, Monthly: 2}

// monthBefore sums addr's Usage on the days of day's month before day.
func monthBefore(days []robot.DayUsage, addr string, day time.Time) robot.Usage {
	var u robot.Usage
	for _, d := range days {
		key, err := config.Canonical(d.Address)
		if err != nil || key != addr {
			continue
		}
		dd := d.Day.In(robot.Location)
		if dd.Year() == day.Year() && dd.Month() == day.Month() && dd.Day() < day.Day() {
			u = u.Add(d.Usage)
		}
	}
	return u
}

func midnight(t time.Time) time.Time {
	t = t.In(robot.Location)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, robot.Location)
}

func lookup(byAddr map[string]config.Address, addr string) (config.Address, bool) {
	key, err := config.Canonical(addr)
	if err != nil {
		return config.Address{}, false
	}
	a, ok := byAddr[key]
	return a, ok
}
