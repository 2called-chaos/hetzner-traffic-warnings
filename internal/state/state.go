// Package state is the optional memory between `check` runs (ADR 0001):
// which Warnings were sent, when the last run succeeded, and how many runs
// failed in a row. It lives in one JSON file.
package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const version = 1

// Keep is how long sent Warnings are remembered: long enough to cover the
// longest Limit Period (a month) plus the 24-hour catch-up.
const Keep = 62 * 24 * time.Hour

// State is the file's content.
type State struct {
	Version int `json:"version"`
	// LastSuccess is when the last run without errors started; nil before
	// the first one.
	LastSuccess *time.Time `json:"last_success,omitempty"`
	// NextFrom is where the next run's window starts: where the last
	// successful run's window ended, or, while runs fail, the start of the
	// first failed run's window. Nil before any run.
	NextFrom *time.Time `json:"next_from,omitempty"`
	// FailedRuns counts the failed runs since the last successful one.
	FailedRuns int `json:"failed_runs"`
	// FailureAlertSent is set once the failure email went out, until a run
	// succeeds.
	FailureAlertSent bool   `json:"failure_alert_sent"`
	Sent             []Sent `json:"sent"`
}

// Sent is one Warning that was sent. A Limit Period is identified by its
// kind and its start (the hour, midnight, or the 1st of the month).
type Sent struct {
	Address     string    `json:"address"`
	Kind        string    `json:"kind"`
	PeriodStart time.Time `json:"period_start"`
	SentAt      time.Time `json:"sent_at"`
}

// Load reads the state file. A missing file is a fresh state; anything
// unreadable is an error, so a damaged file never silently resets memory.
func Load(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &State{Version: version}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading state file: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var s State
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("state file %s is damaged (%v); fix or delete it (deleting forgets which Warnings were sent)", path, err)
	}
	if s.Version != version {
		return nil, fmt.Errorf("state file %s has version %d, this program understands %d", path, s.Version, version)
	}
	return &s, nil
}

// Save writes the state atomically (temporary file, then rename), creating
// the directory if needed. The file is readable by its owner only.
func (s *State) Save(path string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating state directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return fmt.Errorf("writing state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}
	return nil
}

// Failed records a failed run whose window started at from. The next run
// starts where the first failed run did, so nothing in between is lost.
func (s *State) Failed(from time.Time) {
	s.FailedRuns++
	if s.NextFrom == nil {
		s.NextFrom = &from
	}
}

// WasSent reports whether the Warning for this period was already sent.
func (s *State) WasSent(address, kind string, periodStart time.Time) bool {
	for _, e := range s.Sent {
		if e.Address == address && e.Kind == kind && e.PeriodStart.Equal(periodStart) {
			return true
		}
	}
	return false
}

// MarkSent records a sent Warning.
func (s *State) MarkSent(address, kind string, periodStart, at time.Time) {
	s.Sent = append(s.Sent, Sent{Address: address, Kind: kind, PeriodStart: periodStart, SentAt: at})
}

// Succeeded records a successful run that started at now and covered hours
// ending up to coveredUntil, and forgets Warnings older than Keep.
func (s *State) Succeeded(now, coveredUntil time.Time) {
	s.LastSuccess = &now
	s.NextFrom = &coveredUntil
	s.FailedRuns = 0
	s.FailureAlertSent = false
	kept := s.Sent[:0]
	for _, e := range s.Sent {
		if now.Sub(e.PeriodStart) < Keep {
			kept = append(kept, e)
		}
	}
	s.Sent = kept
}
