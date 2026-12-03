// Package config loads the TOML configuration: the Monitored Addresses and
// their Traffic Limits. Secrets never live here; they come from the
// environment.
package config

import (
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// MBPerGB matches Robot, which converts GB to MB with a factor of 1024.
const MBPerGB = 1024

// Config is the whole configuration.
type Config struct {
	// StateFile is the path of the state file; empty means stateless.
	StateFile string
	// SMTP is nil when the config has no [smtp] table.
	SMTP      *SMTP
	Addresses []Address
}

// TLS modes for SMTP.
const (
	TLSStartTLS = "starttls" // plain connection upgraded with STARTTLS (default)
	TLSImplicit = "tls"      // TLS from the first byte ("SMTPS")
	TLSNone     = "none"     // no encryption; only sensible on localhost
)

// SMTP says how Warnings are emailed. The password is not part of it: it
// only ever comes from the environment.
type SMTP struct {
	Host string
	Port int
	TLS  string
	// Username is empty when the server needs no login.
	Username string
	From     string
	To       []string
}

// Address is a Monitored Address with its Traffic Limits.
type Address struct {
	// Address is a canonical IP ("192.0.2.1") or subnet ("2001:db8::/64").
	Address string
	Label   string
	Enabled bool
	// Limits per Limit Period; nil means no limit for that period.
	Hourly, Daily, Monthly *Size
}

// Find returns the configured address matching addr (compared canonically).
func (c *Config) Find(addr string) (Address, bool) {
	key, err := Canonical(addr)
	if err != nil {
		return Address{}, false
	}
	for _, a := range c.Addresses {
		if a.Address == key {
			return a, true
		}
	}
	return Address{}, false
}

// Size is an amount of traffic in MB (1 GB = 1024 MB).
type Size float64

// MB returns the size in megabytes.
func (s Size) MB() float64 { return float64(s) }

// GB returns the size in gigabytes.
func (s Size) GB() float64 { return float64(s) / MBPerGB }

// FormatMB formats as Robot does for hourly and daily limits, e.g. "3000MB".
func (s Size) FormatMB() string { return strconv.FormatFloat(s.MB(), 'f', -1, 64) + "MB" }

// FormatGB formats as Robot does for monthly limits, e.g. "50GB".
func (s Size) FormatGB() string { return strconv.FormatFloat(s.GB(), 'f', -1, 64) + "GB" }

var sizeRE = regexp.MustCompile(`^\s*([0-9]+(?:\.[0-9]+)?)\s*([A-Za-z]+)\s*$`)

// ParseSize parses "3000MB", "50GB", "1.5 TB" (case-insensitive units).
func ParseSize(s string) (Size, error) {
	m := sizeRE.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("%q is not a size: write a number with a unit, e.g. \"3000MB\" or \"50GB\"", s)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil || n <= 0 || math.IsInf(n, 0) {
		return 0, fmt.Errorf("%q: size must be a positive number", s)
	}
	switch strings.ToUpper(m[2]) {
	case "MB":
		return Size(n), nil
	case "GB":
		return Size(n * MBPerGB), nil
	case "TB":
		return Size(n * MBPerGB * MBPerGB), nil
	default:
		return 0, fmt.Errorf("%q: unknown unit %q, use MB, GB or TB", s, m[2])
	}
}

type fileAddress struct {
	Address string  `toml:"address"`
	Label   string  `toml:"label"`
	Enabled *bool   `toml:"enabled"`
	Hourly  *string `toml:"hourly"`
	Daily   *string `toml:"daily"`
	Monthly *string `toml:"monthly"`
}

type fileSMTP struct {
	Host     string   `toml:"host"`
	Port     int      `toml:"port"`
	TLS      string   `toml:"tls"`
	Username string   `toml:"username"`
	From     string   `toml:"from"`
	To       []string `toml:"to"`
}

type file struct {
	StateFile string        `toml:"state_file"`
	SMTP      *fileSMTP     `toml:"smtp"`
	Address   []fileAddress `toml:"address"`
}

// Parse parses a TOML document. source names it in error messages.
func Parse(source, doc string) (*Config, error) {
	var f file
	md, err := toml.Decode(doc, &f)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", source, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, k := range undecoded {
			keys[i] = k.String()
		}
		return nil, fmt.Errorf("config %s: unknown key(s): %s", source, strings.Join(keys, ", "))
	}

	cfg := &Config{StateFile: strings.TrimSpace(f.StateFile)}
	var errs []error
	if f.SMTP != nil {
		smtp, err := parseSMTP(*f.SMTP)
		if err != nil {
			errs = append(errs, fmt.Errorf("config %s: [smtp]: %w", source, err))
		}
		cfg.SMTP = smtp
	}
	seen := map[string]int{}
	for i, fa := range f.Address {
		where := fmt.Sprintf("config %s: address #%d", source, i+1)
		if fa.Address == "" {
			errs = append(errs, fmt.Errorf("%s: \"address\" is required", where))
			continue
		}
		where = fmt.Sprintf("config %s: address %q", source, fa.Address)
		addr, err := Canonical(fa.Address)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", where, err))
			continue
		}
		if prev, dup := seen[addr]; dup {
			errs = append(errs, fmt.Errorf("%s: duplicate of address #%d", where, prev))
			continue
		}
		seen[addr] = i + 1
		a := Address{Address: addr, Label: fa.Label, Enabled: fa.Enabled == nil || *fa.Enabled}
		for _, lim := range []struct {
			name string
			in   *string
			out  **Size
		}{{"hourly", fa.Hourly, &a.Hourly}, {"daily", fa.Daily, &a.Daily}, {"monthly", fa.Monthly, &a.Monthly}} {
			if lim.in == nil {
				continue
			}
			s, err := ParseSize(*lim.in)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %s: %w", where, lim.name, err))
				continue
			}
			*lim.out = &s
		}
		cfg.Addresses = append(cfg.Addresses, a)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

func parseSMTP(f fileSMTP) (*SMTP, error) {
	s := &SMTP{Host: f.Host, Port: f.Port, TLS: strings.ToLower(f.TLS), Username: f.Username, From: f.From, To: f.To}
	var errs []error
	if s.Host == "" {
		errs = append(errs, errors.New(`"host" is required`))
	}
	defaultPort := map[string]int{TLSStartTLS: 587, TLSImplicit: 465, TLSNone: 25}
	if s.TLS == "" {
		s.TLS = TLSStartTLS
	}
	if _, ok := defaultPort[s.TLS]; !ok {
		errs = append(errs, fmt.Errorf(`"tls" must be %q, %q or %q, got %q`, TLSStartTLS, TLSImplicit, TLSNone, f.TLS))
	} else if s.Port == 0 {
		s.Port = defaultPort[s.TLS]
	}
	if s.Port < 0 || s.Port > 65535 {
		errs = append(errs, fmt.Errorf(`"port" %d is not a port`, s.Port))
	}
	if _, err := mail.ParseAddress(s.From); err != nil {
		errs = append(errs, fmt.Errorf(`"from" %q is not an email address`, s.From))
	}
	if len(s.To) == 0 {
		errs = append(errs, errors.New(`"to" needs at least one recipient`))
	}
	for _, to := range s.To {
		if _, err := mail.ParseAddress(to); err != nil {
			errs = append(errs, fmt.Errorf(`"to": %q is not an email address`, to))
		}
	}
	return s, errors.Join(errs...)
}

// Canonical normalises an IP or subnet so "2001:DB8::/64" and "2001:db8::/64"
// compare equal. Subnets must be given with their network address.
func Canonical(s string) (string, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return "", fmt.Errorf("not a valid IP or subnet")
		}
		if p.Masked() != p {
			return "", fmt.Errorf("subnet has host bits set, did you mean %s?", p.Masked())
		}
		return p.String(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return "", fmt.Errorf("not a valid IP or subnet")
	}
	return a.String(), nil
}
