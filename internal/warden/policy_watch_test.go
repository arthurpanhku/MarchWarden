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
	first := make(chan struct{})
	stop := g.WatchPolicy(func() bool {
		ok := policy.SourceCurrent()
		select {
		case <-first:
		default:
			close(first)
		}
		return ok
	})
	defer stop()
	<-first
	report := fixtureGrant(t, g)
	epoch := g.Status().Epoch
	local, peer := net.Pipe()
	defer peer.Close()
	c, err := g.track(local, epoch)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := os.WriteFile(path+".next", []byte("mode block\ndomain example.com\n"), 0600); err != nil {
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
