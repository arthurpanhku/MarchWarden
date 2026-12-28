package warden

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/netguard"
)

// Measure from just before atomic replacement to peer-observed EOF.
// The admission report is a fixture. No VM or public service is involved.
func TestPolicyReplacementRevokesTunnel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, netguard.FileName)
	initial := []byte("mode monitor\ndomain example.com\n")
	if err := os.WriteFile(path, initial, 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := netguard.LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewEgressGate(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close("done")
	stop := g.WatchPolicy(policy)
	defer stop()
	report := fixtureGrant(t, g)
	epoch := g.Status().Epoch
	local, peer := net.Pipe()
	defer peer.Close()
	c, err := g.track(local, epoch)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := os.WriteFile(path+".next", []byte("mode block\ndomain example.org\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := peer.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := os.Rename(path+".next", path); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatal("expected tunnel EOF", err)
	}
	t.Logf("revocation_us=%d", time.Since(start).Microseconds())
	if g.Status().Mode != GateClosed || g.AllowsDNS() || g.Renew(report.ID) == nil || g.Grant(report) == nil {
		t.Fatal("stale authority retained")
	}
	if err := os.WriteFile(path, initial, 0600); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(g.BeginCheck(), errPolicyStale) {
		t.Fatal("reverted bytes revived stale runtime")
	}
}

func TestLiveModeSwitchRequiresFreshGrant(t *testing.T) {
	profile := t.TempDir()
	dir := filepath.Join(profile, "state")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "network")
	body := "# mode block\nmode monitor # keep\nrecord destinations\ndomain example.com\n"
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	policy, err := netguard.LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewEgressGate(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	stop := g.WatchPolicy(policy)
	defer stop()
	defer g.Close("done")
	old := fixtureGrant(t, g)
	run := g.Status().RunID
	for _, mode := range []netguard.Mode{netguard.Block, netguard.Monitor} {
		if err := SaveSecurityMode(profile, mode); err != nil {
			t.Fatal(err)
		}
		if g.Renew(old.ID) == nil || g.Status().Mode != GateClosed || g.Status().MonitorWrites() {
			t.Fatal("old authorization survived switch")
		}
		if err := g.BeginCheck(); err != nil {
			t.Fatal(err)
		}
		if g.Grant(old) == nil {
			t.Fatal("replayed report")
		}
		old = fixtureSafetyReport(g)
		if err := g.Grant(old); err != nil {
			t.Fatal(err)
		}
		status := g.Status()
		monitor := mode == netguard.Monitor
		if status.RunID != run || status.SecurityMode != mode || status.MonitorWrites() != monitor || !policy.NameDecision("example.com").Allowed || policy.NameDecision("example.org").Allowed != monitor {
			t.Fatalf("wrong policy in %s", mode)
		}
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != body {
		t.Fatal("edited unrelated rules or comments")
	}
}

func TestInvalidPolicyDuringCheckCannotGrant(t *testing.T) {
	dir := t.TempDir()
	policy, err := netguard.LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewEgressGate(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	stop := g.WatchPolicy(policy)
	defer stop()
	if err := g.BeginCheck(); err != nil {
		t.Fatal(err)
	}
	report := fixtureSafetyReport(g)
	if err := os.WriteFile(filepath.Join(dir, "network"), []byte("mode invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if g.Grant(report) == nil || g.BeginCheck() == nil || g.Status().Mode != GateClosed {
		t.Fatal("invalid mode retained authorization")
	}
}
