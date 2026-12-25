//go:build !warden_cloud

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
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
	folded := egresslog.Fold(entries)
	var refused, allowed []egresslog.Summary
	for _, row := range folded {
		if row.Allowed {
			allowed = append(allowed, row)
		} else {
			refused = append(refused, row)
		}
	}
	if len(folded) == 0 {
		fmt.Fprintf(w, "The gate has nothing on record %s.\n", window)
		if recording, err := netguard.Load(string(e.state)); err == nil && !recording.RecordDestinations {
			fmt.Fprintf(w, "Where it went is not recorded. Add `record destinations` to %s to keep that too.\n",
				e.state.Path(netguard.FileName))
		}
		return 0
	}
	// Refusals first: what the gate stopped is what an audit opens with.
	e.egressSection(w, "Refused", refused, window)
	// An empty list of destinations means nothing was reached only when the
	// record is being kept. Saying so is the difference between "it went
	// nowhere" and "nobody was writing it down".
	// What was recorded is printed whatever the switch says now: turning
	// recording off stops new destinations being kept, it does not unmake the
	// ones already written, and leaving them out would claim there is nothing
	// on record while the file says otherwise.
	recording, err := netguard.Load(string(e.state))
	keeping := err == nil && recording.RecordDestinations
	if len(allowed) > 0 {
		e.egressSection(w, "Allowed", allowed, window)
	}
	if !keeping {
		if len(allowed) > 0 {
			fmt.Fprintf(w, "Allowed destinations are not being recorded now; those above were kept while it was on. Add `record destinations` to %s to go on recording.\n\n",
				e.state.Path(netguard.FileName))
		} else {
			fmt.Fprintf(w, "Allowed: not recorded. Add `record destinations` to %s to keep where the environment went.\n\n",
				e.state.Path(netguard.FileName))
		}
	}
	fmt.Fprintln(w, "Attempts are folded: a destination reached or refused many times is counted, not repeated.")
	return 0
}

func (e *app) egressSection(w io.Writer, title string, rows []egresslog.Summary, window string) {
	if len(rows) == 0 {
		fmt.Fprintf(w, "%s: nothing %s.\n\n", title, window)
		return
	}
	total := egresslog.Attempts(rows)
	fmt.Fprintf(w, "%s: %d attempt(s) to %d destination(s) %s.\n\n", title, total, len(rows), window)
	width := len("DESTINATION")
	for _, row := range rows {
		if n := len(row.Destination); n > width {
			width = n
		}
	}
	fmt.Fprintf(w, "%-8s %-*s %9s  %-19s %s\n", "NETWORK", width, "DESTINATION", "ATTEMPTS", "LAST", "RULE")
	for _, row := range rows {
		fmt.Fprintf(w, "%-8s %-*s %9d  %-19s %s\n", row.Network, width, row.Destination, row.Attempts,
			row.Last.Local().Format("2006-01-02 15:04:05"), row.Rule)
	}
	fmt.Fprintln(w)
}
