package limaembed

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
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

// The gate answers its own diagnostic address in process, and only while a
// check runs, so the allowlist has no say over it. It names no such address,
// and RFC 2544 space is not public, so applying the allowlist here refused the
// browser check its own page and no direct environment could ever be
// authorized. The gate still decides.
func TestDirectEgressLeavesTheGateDiagnosticToTheGate(t *testing.T) {
	open := func(string, netip.AddrPort) bool { return true }
	shut := func(string, netip.AddrPort) bool { return false }
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, netguard.FileName), []byte("allow 203.0.113.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := netguard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	diagnostic := addr(t, warden.DiagnosticAddress)
	if policy.Allows("tcp", diagnostic) {
		t.Fatal("the allowlist admitted the diagnostic address by itself; this test no longer covers the refusal it had to survive")
	}
	if !confineEgress(true, policy, open)("tcp", diagnostic) {
		t.Fatal("the allowlist refused the gate's own diagnostic service")
	}
	if confineEgress(true, policy, shut)("tcp", diagnostic) {
		t.Fatal("a closed gate was overridden for the diagnostic address")
	}
}

// The gate counts every connection it refuses, and the environment's isolation
// check reads those counters as its evidence that the guest cannot reach the
// host, the management interface or the local network. Asking the allowlist
// first and returning on its refusal skipped the gate for exactly those
// addresses, so the counters never moved and the check could only ever report
// "管理接口拒绝访问的证据不完整". Both still have to admit a destination.
func TestDirectEgressStillAsksTheGateAboutAddressesTheAllowlistRefuses(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, netguard.FileName), []byte("allow 203.0.113.7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := netguard.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	host := addr(t, "192.168.5.2:17777") // the management interface's kind of address
	if policy.Allows("tcp", host) {
		t.Fatal("the allowlist admitted a host address; this test no longer covers the refusal it is about")
	}

	var asked []netip.AddrPort
	counting := func(_ string, dst netip.AddrPort) bool {
		asked = append(asked, dst)
		return false // the gate refuses it too, and counts the refusal
	}
	if confineEgress(true, policy, counting)("tcp", host) {
		t.Fatal("an address neither the allowlist nor the gate admits was let through")
	}
	if len(asked) != 1 || asked[0] != host {
		t.Fatalf("the gate was not asked about an address the allowlist refused: %v", asked)
	}

	// An open gate cannot override the allowlist, and it is still consulted.
	asked = nil
	open := func(_ string, dst netip.AddrPort) bool { asked = append(asked, dst); return true }
	if confineEgress(true, policy, open)("tcp", host) {
		t.Fatal("the allowlist's refusal was overridden by an open gate")
	}
	if len(asked) != 1 {
		t.Fatalf("the gate was asked %d times, want once", len(asked))
	}
}
