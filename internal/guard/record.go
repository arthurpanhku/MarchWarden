package guard

import (
	"path/filepath"

	"github.com/arthurpanhku/Warden/internal/diagnostics"
	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
)

// LoadRecorded returns a guard owned by one share/runtime, without changing
// process-global SFTP state. All records are write admission, not write results.
func LoadRecorded(dir, name string, mode netguard.Mode) (*Guard, *egresslog.Log, error) {
	g, err := Load(dir, name)
	if err != nil {
		return nil, nil, err
	}
	record := egresslog.NewRecord(filepath.Join(dir, "guard", "decisions.jsonl"))
	g.Product, g.Monitor = "MarchWarden", mode == netguard.Monitor
	g.Observe = func(root, rel, rule string, allowed, monitored bool) error {
		outcome := "blocked"
		if allowed {
			outcome = "allowed"
		}
		if monitored {
			outcome = "would_block"
		}
		err := record.Record(egresslog.Entry{Network: "file", Destination: filepath.Join(root, rel), Rule: rule,
			Allowed: allowed, Stage: "write_admission", Outcome: outcome, Mode: string(mode)})
		if err != nil {
			diagnostics.Log("error", "security-record", "file decision write failed; write refused")
		}
		return err
	}
	return g, record, nil
}
