package limaembed

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/netguard"
)

func addr(t *testing.T, s string) netip.AddrPort {
	t.Helper()
	a, err := netip.ParseAddrPort(s)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// Direct egress must not become a way around the allowlist. Both the gate and
// the policy have to admit a destination; either one refusing is enough.
func TestDirectEgressNeedsBothTheGateAndTheAllowlist(t *testing.T) {
	open := func(string, netip.AddrPort) bool { return true }
	shut := func(string, netip.AddrPort) bool { return false }
	// A policy that names one address and nothing else.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, netguard.FileName), []byte("allow 203.0.113.7\ndomain example.test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := netguard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	named, other := addr(t, "203.0.113.7:443"), addr(t, "198.51.100.9:443")

	confined := confineEgress(true, policy, open)
	if !confined("tcp", named) {
		t.Fatal("the allowlist's own address was refused")
	}
	if confined("tcp", other) {
		t.Fatal("direct egress reached an address the allowlist never named")
	}
	if confineEgress(true, policy, shut)("tcp", named) {
		t.Fatal("a closed gate was overridden by the allowlist")
	}

	// With a proxy the node is the only way out, so the gate is the whole
	// answer and the allowlist is not consulted here.
	if !confineEgress(false, policy, open)("tcp", other) {
		t.Fatal("proxy egress started consulting the allowlist")
	}
	// A missing policy must not silently open a direct environment.
	if confineEgress(true, nil, shut)("tcp", named) {
		t.Fatal("a closed gate was overridden by a missing policy")
	}
}
