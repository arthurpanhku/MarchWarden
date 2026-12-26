package egresslog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func logFor(t *testing.T) (*Log, func(time.Duration)) {
	t.Helper()
	l := New(t.TempDir())
	clock := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return clock }
	return l, func(d time.Duration) { clock = clock.Add(d) }
}

func entries(t *testing.T, l *Log) []Entry {
	t.Helper()
	got, err := l.Entries()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The gate's claim is that it refuses things. Until this, a refusal left no
// trace, so a closed gate could only be asserted.
func TestARefusalIsKeptWithItsDestinationAndRule(t *testing.T) {
	l, _ := logFor(t)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	got := entries(t, l)
	if len(got) != 1 {
		t.Fatalf("want one entry, got %d", len(got))
	}
	if got[0].Destination != "10.1.2.3:22" || got[0].Rule != "deny 10.1.2.3/32" || got[0].Network != "tcp" {
		t.Fatalf("the refusal was not kept as itself: %+v", got[0])
	}
	if got[0].Attempts != 1 {
		t.Fatalf("a first refusal should count one attempt, got %d", got[0].Attempts)
	}
}

// The destination is the evidence. The diagnostic bundle redacts addresses
// because it is made to be shared; this record keeps them because an entry
// reading "refused [ip] by deny [ip]" would be worth nothing to an auditor.
func TestTheDestinationIsKeptVerbatim(t *testing.T) {
	l, _ := logFor(t)
	l.Refused("tcp", "203.0.113.9:443", "not resolved for an allowed domain")
	raw, err := os.ReadFile(l.path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "203.0.113.9:443") {
		t.Fatalf("the address was not written as itself: %s", raw)
	}
}

// A program that cannot reach something retries. Without folding, those
// retries would fill the record and bury every other refusal — the evidence
// destroyed by the behaviour it exists to record.
func TestRetriesAreFoldedAndCounted(t *testing.T) {
	l, advance := logFor(t)
	for range 5000 {
		l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	}
	if got := entries(t, l); len(got) != 1 {
		t.Fatalf("5000 attempts wrote %d entries, not 1", len(got))
	}
	// Another destination still gets through, which is the point of folding
	// rather than rate-limiting the record as a whole.
	l.Refused("tcp", "192.168.1.5:80", "host or private network")
	if got := entries(t, l); len(got) != 2 {
		t.Fatalf("a second destination was buried: %+v", got)
	}

	advance(Window + time.Second)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	got := entries(t, l)
	last := got[len(got)-1]
	if last.Attempts != 5000 {
		t.Fatalf("the attempts since the last entry were lost: %d", last.Attempts)
	}
}

// Refusing one destination must not hide another, and the same address
// refused by a different rule is a different fact.
func TestDistinctRefusalsStayDistinct(t *testing.T) {
	l, _ := logFor(t)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	l.Refused("tcp", "10.1.2.4:22", "deny 10.0.0.0/8")
	l.Refused("udp", "10.1.2.3:22", "deny 10.1.2.3/32")
	l.Refused("dns", "ads.example.com", "deny-domain ads.example.com")
	if got := entries(t, l); len(got) != 4 {
		t.Fatalf("distinct refusals were merged: %+v", got)
	}
}

// Memory in the path that decides every connection has to be bounded, even
// when a program walks a whole range of refused addresses.
func TestTrackedDestinationsAreBounded(t *testing.T) {
	l, _ := logFor(t)
	l.tracked = 8
	for i := range 200 {
		l.Refused("tcp", "10.0.0.1:"+string(rune('a'+i%100)), "host or private network")
	}
	l.mu.Lock()
	tracked := len(l.seen)
	l.mu.Unlock()
	if tracked > l.tracked {
		t.Fatalf("tracking %d destinations, over the limit of %d", tracked, l.tracked)
	}
}

// The record is bounded on disk too, and rolling it over must not lose what
// came before: Entries reads across the rollover.
func TestTheRecordRollsOverAndStaysReadable(t *testing.T) {
	l, advance := logFor(t)
	l.maxBytes = 512
	for i := range 60 {
		advance(Window + time.Second)
		l.Refused("tcp", "10.0.0.1:"+string(rune('a'+i)), "deny 10.0.0.0/8")
	}
	if _, err := os.Stat(l.path + ".1"); err != nil {
		t.Fatalf("the record never rolled over: %v", err)
	}
	st, err := os.Stat(l.path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Size() > l.maxBytes {
		t.Fatalf("the active record is %d bytes, over the %d limit", st.Size(), l.maxBytes)
	}
	if got := entries(t, l); len(got) < 2 {
		t.Fatalf("reading across the rollover lost nearly everything: %d entries", len(got))
	}
}

// The record lives outside the diagnostic bundle's directory on purpose. The
// bundle sweeps every file in its own folder, so a record kept there would
// be shared, redacted, and useless as evidence.
func TestTheRecordIsNotInTheDiagnosticLogDirectory(t *testing.T) {
	profile := t.TempDir()
	l := New(profile)
	if dir := filepath.Dir(l.path); dir == filepath.Join(profile, "logs") {
		t.Fatal("the egress record sits in the diagnostic bundle's directory")
	}
}

// A truncated final line must not hide everything written before it.
func TestAPartialLastLineDoesNotHideTheRest(t *testing.T) {
	l, advance := logFor(t)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	advance(Window + time.Second)
	l.Refused("tcp", "10.1.2.4:22", "deny 10.0.0.0/8")
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-`)
	f.Close()
	if got := entries(t, l); len(got) != 2 {
		t.Fatalf("a partial line cost %d of 2 entries", len(got))
	}
}

// Where the environment went and where it was turned away are the same
// record but different facts, so one must never be read as the other.
func TestAllowedAndRefusedStayApart(t *testing.T) {
	l, _ := logFor(t)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	l.Allowed("dns", "api.anthropic.com", "no allowed-domain list")
	l.Allowed("tcp", "10.1.2.3:22", "allow 10.0.0.0/8") // same address, other outcome
	got := entries(t, l)
	if len(got) != 3 {
		t.Fatalf("want three entries, got %d: %+v", len(got), got)
	}
	byOutcome := map[bool]int{}
	for _, entry := range got {
		byOutcome[entry.Allowed]++
	}
	if byOutcome[true] != 2 || byOutcome[false] != 1 {
		t.Fatalf("the outcomes were merged: %+v", got)
	}
}

// An entry written before allowed destinations were recorded has no such
// field. It must keep reading as a refusal rather than becoming an allow.
func TestAnOlderEntryReadsAsARefusal(t *testing.T) {
	l, _ := logFor(t)
	l.Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")
	raw, err := os.ReadFile(l.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "allowed") {
		t.Fatalf("a refusal should not carry the field at all: %s", raw)
	}
	if got := entries(t, l); len(got) != 1 || got[0].Allowed {
		t.Fatalf("an entry without the field did not read as a refusal: %+v", got)
	}
}

// Folding keeps the two apart as well, so a destination both reached and
// refused shows as two rows rather than one confused total.
func TestFoldKeepsTheOutcomesApart(t *testing.T) {
	folded := Fold([]Entry{
		{Network: "tcp", Destination: "10.1.2.3:22", Rule: "deny 10.1.2.3/32", Attempts: 3},
		{Network: "tcp", Destination: "10.1.2.3:22", Rule: "allow 10.0.0.0/8", Attempts: 9, Allowed: true},
	})
	if len(folded) != 2 {
		t.Fatalf("the outcomes were folded together: %+v", folded)
	}
	// Busiest first, whatever the outcome.
	if !folded[0].Allowed || folded[0].Attempts != 9 {
		t.Fatalf("the ranking ignored the attempts: %+v", folded)
	}
}

func TestStagesOutcomesAndModesNeverFoldIntoEachOther(t *testing.T) {
	l, _ := logFor(t)
	for _, e := range []Entry{
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "admission", Outcome: "allowed", Allowed: true, Mode: "block"},
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "connect", Outcome: "connected", Allowed: true, Mode: "block"},
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "connect", Outcome: "failed", Mode: "block"},
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "admission", Outcome: "would_block", Allowed: true, Mode: "monitor"},
	} {
		if err := l.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	if got := Fold(entries(t, l)); len(got) != 4 {
		t.Fatalf("distinct evidence merged: %+v", got)
	}
}

func TestFlushPreservesTheLastWindowAndEvictedCounts(t *testing.T) {
	l, _ := logFor(t)
	l.tracked = 1
	for range 4 {
		l.Refused("tcp", "1.1.1.1:80", "deny")
	}
	l.Refused("tcp", "9.9.9.9:80", "deny")
	for range 2 {
		l.Refused("tcp", "9.9.9.9:80", "deny")
	}
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := l.Flush(); err != nil {
		t.Fatal(err)
	}
	rows := Fold(entries(t, l))
	if len(rows) != 2 || rows[0].Attempts != 4 || rows[1].Attempts != 3 {
		t.Fatalf("lost or duplicated pending counts: %+v", rows)
	}
}

func TestWriteErrorsAreReturnedAndFailedFirstWritesAreRetried(t *testing.T) {
	l, _ := logFor(t)
	if err := os.MkdirAll(filepath.Dir(l.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(l.path, 0700); err != nil {
		t.Fatal(err)
	}
	e := Entry{Network: "tcp", Destination: "1.1.1.1:443", Outcome: "would_block", Stage: "admission"}
	for range 2 {
		if err := l.Record(e); err == nil {
			t.Fatal("record write failure was hidden")
		}
	}
	if err := os.Remove(l.path); err != nil {
		t.Fatal(err)
	}
	if err := l.Record(e); err != nil {
		t.Fatal(err)
	}
	if got := entries(t, l); len(got) != 1 || got[0].Attempts != 1 {
		t.Fatalf("failed write incorrectly suppressed retry: %+v", got)
	}
}

func TestConcurrentLogInstancesPreserveAllWriters(t *testing.T) {
	dir := t.TempDir()
	const writers = 4
	const count = 12
	failures := make(chan error, writers)
	for i := range writers {
		go func(i int) {
			log := New(dir)
			for j := range count {
				if err := log.Record(Entry{Network: "file", Destination: fmt.Sprintf("writer-%d/file-%d", i, j), Stage: "write_admission", Outcome: "blocked"}); err != nil {
					failures <- err
					return
				}
			}
			failures <- nil
		}(i)
	}
	for range writers {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	records, err := New(dir).Entries()
	if err != nil || len(records) != writers*count {
		t.Fatalf("concurrent writers lost evidence: count=%d err=%v", len(records), err)
	}
}
