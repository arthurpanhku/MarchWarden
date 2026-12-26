package limaembed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
)

func TestManagedSFTPGuardRequiresApprovalAndRecordsMonitorDeviations(t *testing.T) {
	t.Setenv(warden.ConfigEnv, filepath.Join(t.TempDir(), "config.json"))
	old := reversesshfs.Guard
	t.Cleanup(func() { reversesshfs.Guard = old })
	for _, mode := range []netguard.Mode{netguard.Block, netguard.Monitor} {
		t.Run(string(mode), func(t *testing.T) {
			dir, project := t.TempDir(), t.TempDir()
			g, record, err := installFileGuard(dir, "project", mode)
			if err != nil {
				t.Fatal(err)
			}
			asked := 0
			g.Ask = func(context.Context, string, string) (bool, bool) { asked++; return false, true }
			g.Tell = nil
			target := filepath.Join(project, ".envrc")
			if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			allowed := reversesshfs.Guard(project, ".envrc", false)
			if allowed {
				if err := os.WriteFile(target, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			want := mode == netguard.Monitor
			if allowed != want || asked != map[bool]int{true: 0, false: 1}[want] {
				t.Fatalf("mode=%s allowed=%v prompts=%d", mode, allowed, asked)
			}
			data, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			if (string(data) == "changed") != want {
				t.Fatal("guard refusal produced a file side effect")
			}
			events, err := record.Entries()
			if err != nil || len(events) != 1 {
				t.Fatalf("missing write decision: %+v %v", events, err)
			}
			outcome := "blocked"
			if want {
				outcome = "would_block"
			}
			if events[0].Outcome != outcome || events[0].Stage != "write_admission" {
				t.Fatalf("wrong write evidence: %+v", events[0])
			}
			if !reversesshfs.Guard(project, "src/main.go", false) {
				t.Fatal("ordinary project edit was blocked")
			}
		})
	}
}

func TestGuardMonitorRefusesWhenEvidenceCannotBeWritten(t *testing.T) {
	old := reversesshfs.Guard
	t.Cleanup(func() { reversesshfs.Guard = old })
	g, _, err := installFileGuard(t.TempDir(), "project", netguard.Monitor)
	if err != nil {
		t.Fatal(err)
	}
	g.Observe = func(_, _, _ string, _, _ bool) error { return errors.New("disk full") }
	if reversesshfs.Guard(t.TempDir(), ".envrc", false) {
		t.Fatal("unrecorded monitor write was allowed")
	}
}
