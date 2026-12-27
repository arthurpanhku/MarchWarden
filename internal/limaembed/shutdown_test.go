package limaembed

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/lima-vm/lima/v2/pkg/networks/usernet"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
	"github.com/spf13/cobra"
)

func TestHostagentWorkerFlushesRecordsBeforeReturningForProcessExit(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(map[bool]string{false: "normal exit", true: "command error"}[failed], func(t *testing.T) {
			state := t.TempDir()
			t.Setenv("AGENT_VM_STATE_DIR", state)
			t.Setenv(warden.ConfigEnv, "")
			t.Setenv("AGENT_VM_GUARDED_WRITES", "")
			if err := os.WriteFile(filepath.Join(state, "network"), []byte("mode monitor\n"), 0600); err != nil {
				t.Fatal(err)
			}
			oldOutbound, oldGuard := usernet.Outbound, reversesshfs.Guard
			t.Cleanup(func() { usernet.Outbound = oldOutbound; reversesshfs.Guard = oldGuard })
			handled, err := runHostagent([]string{"hostagent", "synthetic"}, func() *cobra.Command {
				return &cobra.Command{Use: "hostagent INSTANCE", RunE: func(*cobra.Command, []string) error {
					for range 4 {
						if usernet.Outbound("tcp", netip.MustParseAddrPort("127.0.0.1:8080")) {
							t.Fatal("private destination was admitted")
						}
						if !reversesshfs.Guard(state, ".envrc", false) {
							t.Fatal("monitor write denied")
						}
					}
					if failed {
						return errors.New("synthetic command failure")
					}
					return nil
				}}
			})
			if !handled || (err != nil) != failed {
				t.Fatalf("handled=%v err=%v", handled, err)
			}
			for _, record := range []*egresslog.Log{egresslog.New(state), egresslog.NewRecord(filepath.Join(state, "guard", "decisions.jsonl"))} {
				events, err := record.Entries()
				if err != nil {
					t.Fatal(err)
				}
				rows := egresslog.Fold(events)
				if len(rows) != 1 || rows[0].Attempts != 4 {
					t.Fatalf("worker exited with pending counts: %+v", rows)
				}
			}
		})
	}
}
