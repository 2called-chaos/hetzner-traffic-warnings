package app

import (
	"fmt"
	"strconv"
	"strings"

	"hetzner-traffic-warnings/internal/warn"
)

// server identifies the Server an address belongs to; Name may be empty.
type server struct {
	Number int
	Name   string
}

func (s server) String() string {
	switch {
	case s.Number == 0:
		return "unknown"
	case s.Name == "":
		return fmt.Sprintf("#%d", s.Number)
	default:
		return fmt.Sprintf("%s (#%d)", s.Name, s.Number)
	}
}

// message is the email for one Warning. The subject uses GB so it reads at a
// glance; the body uses Robot's units (MB for hourly and daily, GB for
// monthly) so it compares directly with the limits set in Robot.
func message(w warn.Warning, srv server) (subject, body string) {
	subject = fmt.Sprintf("[traffic] %s over %s limit: %.2f GB / %s GB",
		w.Address.Address, w.Kind, w.Usage.Sum, trimFloat(w.Limit.GB(), 2))

	var b strings.Builder
	name := w.Address.Address
	if w.Address.Label != "" {
		name += " (" + w.Address.Label + ")"
	}
	fmt.Fprintf(&b, "%s went over its %s Traffic Limit.\n\n", name, w.Kind)
	window := formatWindow(w.WindowStart, w.WindowEnd)
	if w.Kind != warn.Hourly {
		window += " (so far)"
	}
	row := func(k, v string) { fmt.Fprintf(&b, "%-10s %s\n", k+":", v) }
	row("Address", w.Address.Address)
	if w.Address.Label != "" {
		row("Label", w.Address.Label)
	}
	row("Server", srv.String())
	row("Period", fmt.Sprintf("%s, %s", w.Kind, window))
	row("Traffic", fmt.Sprintf("%s (in %s, out %s)",
		formatAmount(w.Kind, w.Usage.Sum), formatAmount(w.Kind, w.Usage.In), formatAmount(w.Kind, w.Usage.Out)))
	row("Limit", formatLimit(w.Kind, w.Limit))
	fmt.Fprintf(&b, "\nTimes are Europe/Berlin (%s), as in Robot.\n", w.WindowEnd.Format("MST, UTC-07:00"))
	b.WriteString("You get one Warning per Limit Period, in the hour the limit is first crossed.\n")
	b.WriteString("\n-- \nhetzner-traffic-warnings\n")
	return subject, b.String()
}

// trimFloat formats f with at most prec decimals, without trailing zeros.
func trimFloat(f float64, prec int) string {
	s := strconv.FormatFloat(f, 'f', prec, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
