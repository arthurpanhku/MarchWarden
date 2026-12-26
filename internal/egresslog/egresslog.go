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

// Entry records one stage/outcome, with repeated matching attempts counted.
type Entry struct {
	PolicyViolation bool `json:"policy_violation,omitempty"`
	// Empty stage/outcome identifies a legacy policy-only record.
	Stage       string    `json:"stage,omitempty"`
	Outcome     string    `json:"outcome,omitempty"`
	Mode        string    `json:"mode,omitempty"`
	Time        time.Time `json:"time"`
	Network     string    `json:"network"`
	Destination string    `json:"destination"`
	Rule        string    `json:"rule"`
	Attempts    int       `json:"attempts"`
	// Allowed describes the outcome at Stage, never application traffic.
	// Legacy entries have unknown final admission. An absent Allowed field
	// still reads as a refusal, preserving older records.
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

// recordMu complements OS locks on platforms whose locks are process-scoped.
var recordMu sync.Mutex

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
	entry    Entry
}

// New places the record beside the profile, in its own directory so that it
// is not swept into the diagnostic bundle.
func New(profile string) *Log {
	return NewRecord(filepath.Join(profile, "egress", "refusals.jsonl"))
}

// NewRecord also serves the separate guarded-file admission record.
func NewRecord(path string) *Log {
	return &Log{
		path:     path,
		maxBytes: MaxBytes, window: Window, tracked: Tracked, now: time.Now,
		seen: map[string]*refusal{},
	}
}

// Refused is called from the gate's decision path for a connection or name
// it turns away.
func (l *Log) Refused(network, destination, rule string) {
	l.observe(network, destination, rule, false)
}

// Allowed is the legacy policy-only callback. Managed runtimes use Record
// after composing the policy and gate and attach explicit stage/outcome fields.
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
	_ = l.Record(Entry{Network: network, Destination: destination, Rule: rule, Allowed: allowed})
}

func entryKey(e Entry) string {
	return e.Network + "\x00" + e.Destination + "\x00" + e.Rule + "\x00" + strconv.FormatBool(e.Allowed) +
		"\x00" + e.Stage + "\x00" + e.Outcome + "\x00" + e.Mode + "\x00" + strconv.FormatBool(e.PolicyViolation)
}

// Record keeps stage and outcome distinct. Callers making an admission
// decision must propagate errors rather than allowing unrecorded deviations.
func (l *Log) Record(entry Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry.Time, entry.Attempts = l.now(), 1
	key := entryKey(entry)
	seen, known := l.seen[key]
	if !known {
		if len(l.seen) >= l.tracked {
			if err := l.forgetOldestLocked(); err != nil {
				return err
			}
		}
		if err := l.writeLocked(entry); err != nil {
			return err
		}
		l.seen[key] = &refusal{last: entry.Time, entry: entry}
		return nil
	}
	seen.attempts++
	seen.entry.Time = entry.Time
	if entry.Time.Sub(seen.last) < l.window {
		return nil
	}
	if err := l.flushOneLocked(seen); err != nil {
		return err
	}
	seen.last = entry.Time
	return nil
}

func (l *Log) flushOneLocked(seen *refusal) error {
	if seen.attempts == 0 {
		return nil
	}
	e := seen.entry
	e.Attempts = seen.attempts
	if err := l.writeLocked(e); err != nil {
		return err
	}
	seen.attempts = 0
	return nil
}

// Flush preserves pending counts on orderly shutdown. This bounded operational
// record is not a signed task audit; an abrupt process loss may lose its window.
func (l *Log) Flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var err error
	for _, seen := range l.seen {
		err = errors.Join(err, l.flushOneLocked(seen))
	}
	return err
}

func (l *Log) forgetOldestLocked() error {
	var key string
	var oldest time.Time
	for k, seen := range l.seen {
		if key == "" || seen.last.Before(oldest) {
			key, oldest = k, seen.last
		}
	}
	if err := l.flushOneLocked(l.seen[key]); err != nil {
		return err
	}
	delete(l.seen, key)
	return nil
}

func (l *Log) writeLocked(entry Entry) error {
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	if err := host.EnsurePrivateDir(filepath.Dir(l.path)); err != nil {
		return err
	}
	recordMu.Lock()
	defer recordMu.Unlock()
	lockFile, err := openLogLock(l.path + ".lock")
	if err != nil {
		return err
	}
	defer lockFile.Close()
	if err := lock(lockFile); err != nil {
		return err
	}
	defer unlock(lockFile)
	if err := l.rollLocked(int64(len(line))); err != nil {
		return err
	}
	f, err := l.openLocked()
	if err != nil {
		return err
	}
	_, err = f.Write(line)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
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

func (l *Log) rollLocked(incoming int64) error {
	st, err := os.Lstat(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("decision record is not a regular file")
	}
	if st.Size()+incoming <= l.maxBytes {
		return nil
	}
	// Remove the old generation first for Windows, where rename cannot replace.
	if err := os.Remove(l.path + ".1"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(l.path, l.path+".1")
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
	PolicyViolation bool      `json:"policy_violation,omitempty"`
	Category        string    `json:"category"`
	Stage           string    `json:"stage,omitempty"`
	Outcome         string    `json:"outcome,omitempty"`
	Mode            string    `json:"mode,omitempty"`
	Allowed         bool      `json:"allowed"`
	Network         string    `json:"network"`
	Destination     string    `json:"destination"`
	Rule            string    `json:"rule"`
	Attempts        int       `json:"attempts"`
	First           time.Time `json:"first"`
	Last            time.Time `json:"last"`
}

// Fold turns the record into what a reader wants: one row per destination
// and rule, busiest first. The record folds retries within a window; this
// adds up the windows, so a destination appears once however long it was
// refused for. Both the command line and the workbench read it through
// here, so the two can never disagree about what the record says.
func Fold(entries []Entry) []Summary {
	rows := map[string]*Summary{}
	for _, entry := range entries {
		key := entryKey(entry)
		row, ok := rows[key]
		if !ok {
			row = &Summary{Category: category(entry), PolicyViolation: entry.PolicyViolation, Stage: entry.Stage, Outcome: entry.Outcome, Mode: entry.Mode, Allowed: entry.Allowed, Network: entry.Network, Destination: entry.Destination, Rule: entry.Rule, First: entry.Time}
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

// category keeps transport failures out of policy refusals. Unknown future
// formats remain visible without being presented as successful activity.
func category(e Entry) string {
	if e.Stage == "" {
		if e.Allowed {
			return "allowed"
		}
		return "refused"
	}
	switch e.Stage + "/" + e.Outcome {
	case "admission/allowed":
		return "allowed"
	case "admission/blocked":
		return "refused"
	case "admission/would_block":
		return "monitored"
	case "connect/connected":
		return "connected"
	case "connect/failed":
		return "connection_failed"
	case "dns_result/resolved":
		return "resolved"
	case "dns_result/failed":
		return "dns_failed"
	default:
		return "other"
	}
}
