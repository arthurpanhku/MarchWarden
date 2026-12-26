package workbench

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/egresslog"
)

// The gate writes its record in the state folder; the panel first read the
// profile, then read AGENT_VM_STATE_DIR — which `warden serve` never sets,
// because it returns before the line that would. Both times the panel found
// no file and answered that the environment had been refused nothing, while
// the record sat unread on the same disk, and both times a test passed: the
// first used one folder for both ends, the second set the variable itself.
//
// So set nothing. This is the condition the server actually runs in: a
// profile, a state folder inside it, and no environment to fall back on.
func TestEgressPanelReadsWhereTheGateWrites(t *testing.T) {
	t.Setenv("AGENT_VM_STATE_DIR", "")
	os.Unsetenv("AGENT_VM_STATE_DIR")

	profile := t.TempDir()
	stateDir := filepath.Join(profile, "state")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	egresslog.New(stateDir).Refused("tcp", "10.1.2.3:22", "deny 10.1.2.3/32")

	recorder := httptest.NewRecorder()
	(&Server{profile: profile}).egressRefusals(recorder,
		httptest.NewRequest(http.MethodGet, "/api/egress/refusals", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	var reply struct {
		Destinations []egresslog.Summary `json:"destinations"`
		Attempts     int                 `json:"attempts"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Destinations) != 1 || reply.Attempts != 1 {
		t.Fatalf("the panel did not read the gate's record: %s", recorder.Body.String())
	}
	if got := reply.Destinations[0].Destination; got != "10.1.2.3:22" {
		t.Errorf("destination = %q", got)
	}
	if got := reply.Destinations[0].Rule; got != "deny 10.1.2.3/32" {
		t.Errorf("rule = %q", got)
	}
}

func TestEgressPanelKeepsTransportFailuresSeparateAndReportsConfiguredMode(t *testing.T) {
	profile := t.TempDir()
	dir := filepath.Join(profile, "state")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "network"), []byte("mode monitor\n"), 0600); err != nil {
		t.Fatal(err)
	}
	log := egresslog.New(dir)
	for _, e := range []egresslog.Entry{
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "admission", Outcome: "would_block", Allowed: true, Mode: "monitor", PolicyViolation: true},
		{Network: "tcp", Destination: "1.1.1.1:443", Stage: "connect", Outcome: "failed", Mode: "monitor", PolicyViolation: true},
	} {
		if err := log.Record(e); err != nil {
			t.Fatal(err)
		}
	}
	response := httptest.NewRecorder()
	(&Server{profile: profile}).egressRefusals(response, httptest.NewRequest(http.MethodGet, "/api/egress/refusals", nil))
	var reply struct {
		ConfiguredMode string              `json:"configuredMode"`
		Semantics      string              `json:"semantics"`
		Destinations   []egresslog.Summary `json:"destinations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if response.Code != 200 || reply.ConfiguredMode != "monitor" || reply.Semantics != "admission_and_transport_results" {
		t.Fatalf("wrong mode or semantics: %s", response.Body.String())
	}
	categories := map[string]bool{}
	for _, row := range reply.Destinations {
		categories[row.Category] = true
		if !row.PolicyViolation {
			t.Fatal("monitor deviation lost at API boundary")
		}
	}
	if !categories["monitored"] || !categories["connection_failed"] || categories["refused"] || categories["connected"] {
		t.Fatalf("failure misreported: %s", response.Body.String())
	}
}
