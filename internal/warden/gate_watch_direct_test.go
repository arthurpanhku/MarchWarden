package warden

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/guestprofile"
)

// The watcher re-reads the configuration every second and closes the gate when
// it cannot confirm it. A direct environment has no node to apply, so asking
// for one here found none on every tick and closed the gate of a healthy run
// — within a second of any grant, and in the middle of the very check that was
// collecting the evidence. Whichever stage happened to be in flight failed, so
// the environment could never be authorized and the failure moved around.
func TestGateWatcherKeepsADirectEnvironmentOpenWithNoAppliedNode(t *testing.T) {
	profile := t.TempDir()
	if _, err := guestprofile.Create(profile, guestprofile.Options{}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(profile, "config.json")
	instance := filepath.Join(profile, "state", "lima", "qa")
	if err := os.MkdirAll(instance, 0o700); err != nil {
		t.Fatal(err)
	}
	// A profile with no proxy store at all: what a first direct run has.
	cfg := DefaultConfig()
	cfg.EgressMode = "direct"
	b, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DirectEgress() {
		t.Fatalf("the fixture is not a direct profile: %+v", cfg)
	}
	g, err := NewEgressGate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	stop, err := StartGateControl(path, instance, g)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	fixtureGrant(t, g)
	// Three watcher ticks. Before the fix the first one closed the gate.
	time.Sleep(3200 * time.Millisecond)
	if state := g.Status(); state.Mode == GateClosed {
		t.Fatalf("the watcher closed a direct environment's gate: %s", state.Reason)
	}

	// The watcher still owns the configuration: a change it cannot reconcile
	// with the running gate closes a direct environment too.
	changed := cfg
	changed.Timezone = "Europe/Berlin"
	b, _ = json.Marshal(changed)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if g.Status().Mode == GateClosed {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("a changed configuration left a direct environment's gate open")
}
