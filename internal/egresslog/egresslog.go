// Package egresslog keeps what the network gate refused, so that a closed
// gate can be shown to have refused something rather than only asserted to
// be closed.
//
// It is deliberately not part of the diagnostic bundle. That bundle is made
// to be shared — it redacts addresses, URLs and credentials so a person can
// send it for support. This record is the opposite: the destinations are the
// evidence, so it keeps them, and it stays on the operator's machine. The
// two artefacts answer different questions and must not share a store, or
// one of them ends up wrong: either the bundle leaks, or the evidence reads
// "refused [ip] by deny [ip]".
package egresslog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/arthurpanhku/Warden/internal/host"
)

// Entry is one refusal, as written. Attempts counts the refusals of the same
// destination and rule that were folded into this one.
type Entry struct {
	Time        time.Time `json:"time"`
	Network     string    `json:"network"`
	Destination string    `json:"destination"`
	Rule        string    `json:"rule"`
	Attempts    int       `json:"attempts"`
	// Allowed separates where the environment went from where it was turned
	// away. Entries written before this existed recorded only refusals, so
	// its absence reads as a refusal and old records stay readable.
	Allowed bool `json:"allowed,omitempty"`
}

const (
	// Window is how long a destination stays quiet after being recorded.
	Window = time.Minute
	// Tracked bounds how many destinations are remembered at once. Past it
	// the least recently refused is forgotten and its next refusal reads as
	// a first one: a count that restarts beats unbounded memory in the path
	// that decides every connection.
	Tracked = 1024
	// MaxBytes is the size at which the record rolls over. One previous file
	// is kept, so the record costs at most twice this.
	MaxBytes = 4 << 20
)

type Log struct {
	path     string
	maxBytes int64
	window   time.Duration
	tracked  int
	now      func() time.Time

	mu   sync.Mutex
	seen map[string]*refusal
}

type refusal struct {
	last     time.Time
	attempts int
}

// New places the record beside the profile, in its own directory so that it
// is not swept into the diagnostic bundle.
func New(profile string) *Log {
	return &Log{
		path:     filepath.Join(profile, "egress", "refusals.jsonl"),
		maxBytes: MaxBytes, window: Window, tracked: Tracked, now: time.Now,
		seen: map[string]*refusal{},
	}
}

// Refused is called from the gate's decision path for a connection or name
// it turns away.
func (l *Log) Refused(network, destination, rule string) {
	l.observe(network, destination, rule, false)
}

// Allowed is called for a connection the gate lets through. It runs on every
// connection the environment makes, not only the rare refused ones, so the
// common path must stay a map lookup and a counter: a destination is written
// when it is first reached and then at most once a window, with how many
// times it was reached since. Writing each connection would be both ruinous
// for the record and felt in the environment.
func (l *Log) Allowed(network, destination, rule string) {
	l.observe(network, destination, rule, true)
}

// observe is called from the gate's decision path, once per connection or
// name. A program that cannot reach a destination retries, and
// a few hundred retries a second would fill the record and bury every other
// refusal — the evidence would be destroyed by the thing it is evidence of.
// So the first refusal of a destination is written, and the ones after it
// are counted and reported at the end of the window.
func (l *Log) observe(network, destination, rule string, allowed bool) {
	key := network + "\x00" + destination + "\x00" + rule + "\x00" + strconv.FormatBool(allowed)
	now := l.now()

	l.mu.Lock()
	seen, known := l.seen[key]
	if !known {
		if len(l.seen) >= l.tracked {
			l.forgetOldestLocked()
		}
		l.seen[key] = &refusal{last: now}
		l.mu.Unlock()
		l.write(Entry{Time: now, Network: network, Destination: destination, Rule: rule, Attempts: 1, Allowed: allowed})
		return
	}
	seen.attempts++
	if now.Sub(seen.last) < l.window {
		l.mu.Unlock() // inside the quiet window: counted, not written
		return
	}
	// Read the count before clearing it. How many times a destination was
	// refused is the part worth reading.
	attempts := seen.attempts
	seen.last, seen.attempts = now, 0
	l.mu.Unlock()
	l.write(Entry{Time: now, Network: network, Destination: destination, Rule: rule, Attempts: attempts, Allowed: allowed})
}

func (l *Log) forgetOldestLocked() {
	var oldestKey string
	var oldest time.Time
	for key, seen := range l.seen {
		if oldestKey == "" || seen.last.Before(oldest) {
			oldestKey, oldest = key, seen.last
		}
	}
	delete(l.seen, oldestKey)
}

// write never reports its error to the caller: a record that cannot be
// written must not stop the gate from refusing, and the gate's decision has
// already been made by the time this runs.
func (l *Log) write(entry Entry) {
	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	line = append(line, '\n')

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := host.EnsurePrivateDir(filepath.Dir(l.path)); err != nil {
		return
	}
	l.rollLocked(int64(len(line)))
	f, err := l.openLocked()
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(line)
}

// openLocked refuses anything that is not a regular file, so a symbolic link
// dropped in place cannot redirect the record.
func (l *Log) openLocked() (*os.File, error) {
	if st, err := os.Lstat(l.path); err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("egress record is not a regular file")
	}
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := host.ProtectFile(l.path); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (l *Log) rollLocked(incoming int64) {
	st, err := os.Lstat(l.path)
	if err != nil || !st.Mode().IsRegular() || st.Size()+incoming <= l.maxBytes {
		return
	}
	_ = os.Rename(l.path, l.path+".1")
}

// Entries reads the record back, oldest first, across the rollover. A line
// that does not parse is skipped rather than failing the read: a truncated
// last line must not hide everything before it.
func (l *Log) Entries() ([]Entry, error) {
	var entries []Entry
	for _, path := range []string{l.path + ".1", l.path} {
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return entries, err
		}
		for _, line := range splitLines(b) {
			var entry Entry
			if json.Unmarshal(line, &entry) == nil && entry.Destination != "" {
				entries = append(entries, entry)
			}
		}
	}
	return entries, nil
}

func splitLines(b []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			if i > start {
				lines = append(lines, b[start:i])
			}
			start = i + 1
		}
	}
	if start < len(b) {
		lines = append(lines, b[start:])
	}
	return lines
}

// Summary is one destination and rule, with every attempt the record folded
// into separate entries added back up.
type Summary struct {
	Allowed     bool      `json:"allowed"`
	Network     string    `json:"network"`
	Destination string    `json:"destination"`
	Rule        string    `json:"rule"`
	Attempts    int       `json:"attempts"`
	First       time.Time `json:"first"`
	Last        time.Time `json:"last"`
}

// Fold turns the record into what a reader wants: one row per destination
// and rule, busiest first. The record folds retries within a window; this
// adds up the windows, so a destination appears once however long it was
// refused for. Both the command line and the workbench read it through
// here, so the two can never disagree about what the record says.
func Fold(entries []Entry) []Summary {
	rows := map[string]*Summary{}
	for _, entry := range entries {
		key := entry.Network + "\x00" + entry.Destination + "\x00" + entry.Rule + "\x00" + strconv.FormatBool(entry.Allowed)
		row, ok := rows[key]
		if !ok {
			row = &Summary{Allowed: entry.Allowed, Network: entry.Network, Destination: entry.Destination, Rule: entry.Rule, First: entry.Time}
			rows[key] = row
		}
		row.Attempts += entry.Attempts
		if entry.Time.Before(row.First) {
			row.First = entry.Time
		}
		if entry.Time.After(row.Last) {
			row.Last = entry.Time
		}
	}
	folded := make([]Summary, 0, len(rows))
	for _, row := range rows {
		folded = append(folded, *row)
	}
	// Most attempts first: a destination something keeps reaching for is the
	// one worth looking at. Ties settle by name so the order is stable.
	sort.Slice(folded, func(i, j int) bool {
		if folded[i].Attempts != folded[j].Attempts {
			return folded[i].Attempts > folded[j].Attempts
		}
		return folded[i].Destination < folded[j].Destination
	})
	return folded
}

// Attempts is how many refusals the whole record holds.
func Attempts(folded []Summary) int {
	total := 0
	for _, row := range folded {
		total += row.Attempts
	}
	return total
}
