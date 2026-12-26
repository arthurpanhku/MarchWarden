package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arthurpanhku/Warden/internal/egresslog"
)

func writeRefusals(t *testing.T, state string, lines ...string) {
	t.Helper()
	dir := filepath.Join(state, "egress")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "refusals.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// With nothing refused the command must say so plainly rather than printing
// an empty table: "nothing was refused" is itself a finding.
func TestEgressReportsAnEmptyRecord(t *testing.T) {
	se := newStartEnv(t)
	if code := se.run("egress"); code != 0 {
		t.Fatalf("exit %d: %s", code, se.out())
	}
	if !strings.Contains(se.stdout.String(), "nothing on record") {
		t.Fatalf("an empty record was not reported: %s", se.out())
	}
}

// The reader wants one line per destination with the total attempts, not one
// line per window the record happened to fold into.
func TestEgressFoldsWindowsAndRanksByAttempts(t *testing.T) {
	se := newStartEnv(t)
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":1}`,
		`{"time":"2026-12-25T09:01:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":4312}`,
		`{"time":"2026-12-25T09:02:00Z","network":"dns","destination":"ads.example.com","rule":"deny-domain ads.example.com","attempts":7}`,
	)
	if code := se.run("egress"); code != 0 {
		t.Fatalf("exit %d: %s", code, se.out())
	}
	out := se.stdout.String()
	if !strings.Contains(out, "4313") {
		t.Fatalf("the two windows for one destination were not added up: %s", out)
	}
	if strings.Count(out, "10.1.2.3:22") != 1 {
		t.Fatalf("the destination was listed more than once: %s", out)
	}
	if !strings.Contains(out, "2 destination(s)") {
		t.Fatalf("the destination count is wrong: %s", out)
	}
	// Most attempts first: the destination something keeps reaching for is
	// the one worth looking at.
	if strings.Index(out, "10.1.2.3:22") > strings.Index(out, "ads.example.com") {
		t.Fatalf("the busiest destination was not listed first: %s", out)
	}
}

// The destination and the rule are the evidence, so they must survive to the
// report unredacted and unabbreviated.
func TestEgressKeepsDestinationAndRule(t *testing.T) {
	se := newStartEnv(t)
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"203.0.113.9:443","rule":"not resolved for an allowed domain","attempts":3}`,
	)
	se.run("egress")
	out := se.stdout.String()
	for _, want := range []string{"203.0.113.9:443", "not resolved for an allowed domain", "tcp"} {
		if !strings.Contains(out, want) {
			t.Fatalf("%q is missing from the report: %s", want, out)
		}
	}
}

// --json is what an audit consumes, so it must be the record itself rather
// than the table reformatted.
func TestEgressJSONIsTheRecord(t *testing.T) {
	se := newStartEnv(t)
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":9}`,
	)
	if code := se.run("egress", "--json"); code != 0 {
		t.Fatalf("exit %d: %s", code, se.out())
	}
	var entries []egresslog.Entry
	if err := json.Unmarshal([]byte(se.stdout.String()), &entries); err != nil {
		t.Fatalf("the output is not the record: %v\n%s", err, se.out())
	}
	if len(entries) != 1 || entries[0].Destination != "10.1.2.3:22" || entries[0].Attempts != 9 {
		t.Fatalf("the record did not survive: %+v", entries)
	}
}

// An empty record must still be valid JSON, so a pipeline reading it does
// not have to special-case "nothing happened".
func TestEgressJSONIsAlwaysAnArray(t *testing.T) {
	se := newStartEnv(t)
	se.run("egress", "--json")
	var entries []egresslog.Entry
	if err := json.Unmarshal([]byte(se.stdout.String()), &entries); err != nil || entries == nil {
		t.Fatalf("an empty record is not an empty array: %v\n%s", err, se.out())
	}
}

func TestEgressRejectsABadCommandLine(t *testing.T) {
	for _, args := range [][]string{{"--what"}, {"--since"}, {"--since", "soon"}, {"--since", "-1h"}} {
		se := newStartEnv(t)
		if code := se.run(append([]string{"egress"}, args...)...); code != exitUsage {
			t.Errorf("%v: exit %d, want %d\n%s", args, code, exitUsage, se.out())
		}
	}
}

// Where the environment went and where it was turned away are different
// questions, and an audit reads them apart. Mixing them into one list would
// bury a handful of refusals under everything the environment legitimately
// reached.
func TestEgressSeparatesAllowedFromRefused(t *testing.T) {
	se := newStartEnv(t)
	// The destinations are kept only when the policy asks, so this test has
	// to ask before it can check how they are reported.
	if err := os.WriteFile(se.state.Path("network"), []byte("record destinations\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":5}`,
		`{"time":"2026-12-25T09:01:00Z","network":"dns","destination":"api.anthropic.com","rule":"no allowed-domain list","attempts":42,"allowed":true}`,
	)
	if code := se.run("egress"); code != 0 {
		t.Fatalf("exit %d: %s", code, se.out())
	}
	out := se.stdout.String()
	refused, allowed := strings.Index(out, "Refused:"), strings.Index(out, "Allowed:")
	if refused < 0 || allowed < 0 {
		t.Fatalf("the two outcomes are not reported apart: %s", out)
	}
	if refused > allowed {
		t.Fatalf("refusals should be reported first: %s", out)
	}
	if strings.Index(out, "10.1.2.3:22") > allowed {
		t.Fatalf("a refusal was listed under the allowed destinations: %s", out)
	}
	if strings.Index(out, "api.anthropic.com") < allowed {
		t.Fatalf("an allowed destination was listed under the refusals: %s", out)
	}
}

// An empty list of allowed destinations means the environment reached
// nothing only when the record is being kept. Reporting the two alike would
// let "nobody was writing it down" pass for "it went nowhere".
func TestEgressSaysWhenDestinationsAreNotRecorded(t *testing.T) {
	se := newStartEnv(t)
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":5}`,
	)
	se.run("egress")
	out := se.stdout.String()
	if !strings.Contains(out, "not recorded") || !strings.Contains(out, "record destinations") {
		t.Fatalf("an unrecorded state was reported as an empty one: %s", out)
	}
}

// With the policy asking for it, the destinations are reported as
// themselves rather than as a note about the switch.
func TestEgressListsDestinationsOnceRecordingIsOn(t *testing.T) {
	se := newStartEnv(t)
	if err := os.WriteFile(se.state.Path("network"), []byte("record destinations\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:01:00Z","network":"dns","destination":"api.anthropic.com","rule":"no allowed-domain list","attempts":42,"allowed":true}`,
	)
	se.run("egress")
	out := se.stdout.String()
	if strings.Contains(out, "not recorded") {
		t.Fatalf("the switch is on but the report still says otherwise: %s", out)
	}
	if !strings.Contains(out, "api.anthropic.com") {
		t.Fatalf("the destination was not listed: %s", out)
	}
}

// Turning the switch off stops new destinations being kept; it does not
// unmake the ones already written. Leaving them out told the reader there
// was nothing on record while the file held the opposite, which is the one
// thing an evidence command must never do.
func TestEgressKeepsShowingDestinationsRecordedBeforeTheSwitchWentOff(t *testing.T) {
	se := newStartEnv(t)
	// No `record destinations` line: recording is off now, but these were
	// written while it was on.
	writeRefusals(t, string(se.state),
		`{"time":"2026-12-25T09:00:00Z","network":"tcp","destination":"10.1.2.3:22","rule":"deny 10.1.2.3/32","attempts":5}`,
		`{"time":"2026-12-25T09:01:00Z","network":"tcp","destination":"160.79.104.10:443","rule":"public internet","attempts":7,"allowed":true}`,
	)
	if code := se.run("egress"); code != 0 {
		t.Fatalf("exit %d: %s", code, se.out())
	}
	text := se.stdout.String()
	if !strings.Contains(text, "160.79.104.10:443") {
		t.Errorf("a destination recorded earlier was left out:\n%s", text)
	}
	if !strings.Contains(text, "not being recorded now") {
		t.Errorf("the reader is not told that recording has since stopped:\n%s", text)
	}
}

func TestEgressDistinguishesPolicyAdmissionFromTransportAndMonitorOutcomes(t *testing.T) {
	se := newStartEnv(t)
	writeRefusals(t, string(se.state),
		`{"network":"tcp","destination":"1.1.1.1:443","attempts":1,"allowed":true,"stage":"admission","outcome":"allowed"}`,
		`{"network":"tcp","destination":"1.1.1.1:443","attempts":1,"stage":"connect","outcome":"failed"}`,
		`{"network":"tcp","destination":"9.9.9.9:443","attempts":1,"allowed":true,"stage":"admission","outcome":"would_block","mode":"monitor"}`,
	)
	if code := se.run("egress"); code != 0 {
		t.Fatal(se.out())
	}
	out := se.stdout.String()
	for _, want := range []string{"Monitored (would block)", "Connection failed", "Allowed:", "not application data sent", "Legacy records"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "Refused:") {
		t.Fatalf("transport failure or monitor deviation reported as refusal: %s", out)
	}
}
