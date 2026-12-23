package workbench

import (
	"testing"
)

// Switching into direct egress must not be blocked by the node it no longer
// needs. The exit rule is stored per node, so the save path routed every
// configuration write through that store; on a profile with no node applied
// it failed with "尚未选择代理节点", and the mode could never be turned on.
func TestSwitchingToDirectEgressNeedsNoAppliedNode(t *testing.T) {
	bare := t.TempDir() // a profile with no proxy store at all
	s := testServer(t)
	old, err := loadConfig(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if old.DirectEgress() {
		t.Fatal("a new profile must start on the proxy")
	}
	if err := old.RequireManagedProxy(bare); err == nil {
		t.Fatal("a profile with no proxy store must still demand a node on the proxy")
	}

	input := settingsView(old, Preferences{Keyboard: defaultKeyboard()})
	input.EgressMode = "direct"
	next, _, err := proposedSettings(input, old, bare)
	if err != nil {
		t.Fatalf("direct egress was rejected before any node existed: %v", err)
	}
	if !next.DirectEgress() {
		t.Fatalf("the proposed configuration did not switch to direct: %+v", next)
	}
	// With the mode on, the node requirement no longer applies anywhere.
	if err := next.RequireManagedProxy(bare); err != nil {
		t.Fatalf("direct egress still demanded a node: %v", err)
	}
	// The written configuration loads back as direct.
	if err := writePrivate(s.configPath, next); err != nil {
		t.Fatal(err)
	}
	saved, err := loadConfig(s.configPath)
	if err != nil {
		t.Fatalf("a direct configuration did not load back: %v", err)
	}
	if !saved.DirectEgress() || egressMode(saved) != "direct" {
		t.Fatalf("direct egress did not persist: %+v", saved)
	}
}

// An unset mode must keep behaving exactly as before: it reads back as the
// proxy it is, and an explicit "proxy" is stored as the empty default so an
// existing profile's configuration fingerprint never changes.
func TestUnsetEgressModeStaysOnTheProxy(t *testing.T) {
	bare := t.TempDir()
	s := testServer(t)
	old, _ := loadConfig(s.configPath)
	if egressMode(old) != "proxy" {
		t.Fatalf("an unset mode reported %q, want proxy", egressMode(old))
	}
	input := settingsView(old, Preferences{Keyboard: defaultKeyboard()})
	for _, mode := range []string{"", "proxy"} {
		input.EgressMode = mode
		next, _, err := proposedSettings(input, old, bare)
		if err != nil {
			t.Fatal(mode, err)
		}
		if next.EgressMode != "" {
			t.Fatalf("mode %q was stored as %q instead of the empty default", mode, next.EgressMode)
		}
		if next.RequireManagedProxy(bare) == nil {
			t.Fatalf("mode %q stopped requiring an applied node", mode)
		}
		if next.Fingerprint() != old.Fingerprint() {
			t.Fatalf("mode %q changed the configuration fingerprint of an unchanged profile", mode)
		}
	}
	input.EgressMode = "nonsense"
	if _, _, err := proposedSettings(input, old, bare); err == nil {
		t.Fatal("an unknown egress mode was accepted")
	}
}
