package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresslog"
)

// egressCmd shows what the network gate refused. The gate's own report says
// how the environment is configured; this says what the environment actually
// tried to reach and was turned away from, which is the part an audit asks
// for and the part that used to leave no trace at all.
func (e *app) egressCmd(_ context.Context, args []string) int {
	asJSON, since := false, time.Duration(0)
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			asJSON = true
		case "--since":
			if i+1 >= len(args) {
				fmt.Fprintln(e.io.Stderr, "Usage: warden egress [--since 24h] [--json]")
				return exitUsage
			}
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil || d <= 0 {
				fmt.Fprintf(e.io.Stderr, "Not a positive duration: %s\n", args[i])
				return exitUsage
			}
			since = d
		default:
			fmt.Fprintln(e.io.Stderr, "Usage: warden egress [--since 24h] [--json]")
			return exitUsage
		}
	}

	entries, err := egresslog.New(string(e.state)).Entries()
	if err != nil {
		fmt.Fprintf(e.io.Stderr, "Could not read the egress record: %v\n", err)
		return 1
	}
	if since > 0 {
		cutoff := time.Now().Add(-since)
		kept := entries[:0]
		for _, entry := range entries {
			if entry.Time.After(cutoff) {
				kept = append(kept, entry)
			}
		}
		entries = kept
	}
	if asJSON {
		return e.egressJSON(entries)
	}
	return e.egressTable(entries, since)
}

func (e *app) egressJSON(entries []egresslog.Entry) int {
	if entries == nil {
		entries = []egresslog.Entry{}
	}
	b, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		fmt.Fprintf(e.io.Stderr, "Could not write the record: %v\n", err)
		return 1
	}
	fmt.Fprintln(e.io.Stdout, string(b))
	return 0
}

// egressTable folds the record the way a reader wants it: one line per
// destination and rule, with how many times it was refused and when it was
// last tried. The record itself already folds retries; this folds across the
// windows those produced.
func (e *app) egressTable(entries []egresslog.Entry, since time.Duration) int {
	w := e.io.Stdout
	window := "since the record began"
	if since > 0 {
		window = "in the last " + since.String()
	}
	if len(entries) == 0 {
		fmt.Fprintf(w, "The gate refused nothing %s.\n", window)
		return 0
	}

	type row struct {
		network, destination, rule string
		attempts                   int
		last                       time.Time
	}
	folded := map[string]*row{}
	for _, entry := range entries {
		key := entry.Network + "\x00" + entry.Destination + "\x00" + entry.Rule
		r, ok := folded[key]
		if !ok {
			r = &row{network: entry.Network, destination: entry.Destination, rule: entry.Rule}
			folded[key] = r
		}
		r.attempts += entry.Attempts
		if entry.Time.After(r.last) {
			r.last = entry.Time
		}
	}
	rows := make([]*row, 0, len(folded))
	total := 0
	for _, r := range folded {
		rows = append(rows, r)
		total += r.attempts
	}
	// Most attempts first: the destination something keeps reaching for is
	// the one worth looking at.
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].attempts != rows[j].attempts {
			return rows[i].attempts > rows[j].attempts
		}
		return rows[i].destination < rows[j].destination
	})

	fmt.Fprintf(w, "The gate refused %d attempt(s) to %d destination(s) %s.\n\n", total, len(rows), window)
	width := len("DESTINATION")
	for _, r := range rows {
		if n := len(r.destination); n > width {
			width = n
		}
	}
	fmt.Fprintf(w, "%-8s %-*s %9s  %-19s %s\n", "NETWORK", width, "DESTINATION", "ATTEMPTS", "LAST", "RULE")
	for _, r := range rows {
		fmt.Fprintf(w, "%-8s %-*s %9d  %-19s %s\n", r.network, width, r.destination, r.attempts,
			r.last.Local().Format("2006-01-02 15:04:05"), r.rule)
	}
	fmt.Fprintln(w, "\nAttempts are folded: a program that retries a refused destination is counted, not repeated.")
	return 0
}
