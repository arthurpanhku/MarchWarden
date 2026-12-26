package limaembed

import (
	"os"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/guard"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
)

// This installation is shared by managed MarchWarden and standalone VMs;
// WARDEN_CONFIG must never disable the SFTP write guard.
func installFileGuard(dir, vm string, mode netguard.Mode) (*guard.Guard, *egresslog.Log, error) {
	g, record, err := guard.LoadRecorded(dir, vm, mode)
	if err != nil {
		return nil, nil, err
	}
	if os.Getenv(warden.ConfigEnv) == "" {
		g.Product = ""
	}
	reversesshfs.Guard = g.Allow
	return g, record, nil
}
