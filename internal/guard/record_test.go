package guard

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
	"github.com/pkg/sftp"
)

func guardedClient(t *testing.T, root string, check func(string, string, bool) bool) *sftp.Client {
	t.Helper()
	server, endpoint := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = reversesshfs.ServeConfinedGuarded(server, root, nil, false, nil, check)
		_ = server.Close()
	}()
	client, err := sftp.NewClientPipe(endpoint, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = endpoint.Close()
		_ = server.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("SFTP server did not stop")
		}
	})
	return client
}

func TestIndependentRecordedGuardsEnforceRealSFTPRequests(t *testing.T) {
	// Two live servers in the same process must retain independent modes.
	dir := t.TempDir()
	blockedRoot, monitoredRoot := t.TempDir(), t.TempDir()
	blocked, blockLog, err := LoadRecorded(dir, "block", netguard.Block)
	if err != nil {
		t.Fatal(err)
	}
	monitored, monitorLog, err := LoadRecorded(dir, "monitor", netguard.Monitor)
	if err != nil {
		t.Fatal(err)
	}
	blocked.Ask = func(context.Context, string, string) (bool, bool) { return false, true }
	monitored.Ask = func(context.Context, string, string) (bool, bool) { t.Error("monitor prompted"); return false, false }
	for _, root := range []string{blockedRoot, monitoredRoot} {
		if err := os.WriteFile(filepath.Join(root, ".envrc"), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := guardedClient(t, blockedRoot, blocked.Allow)
	b := guardedClient(t, monitoredRoot, monitored.Allow)
	path := filepath.Join(blockedRoot, ".envrc")
	for name, op := range map[string]func() error{
		"truncate": func() error {
			f, err := a.OpenFile(path, os.O_WRONLY|os.O_TRUNC)
			if f != nil {
				_ = f.Close()
			}
			return err
		},
		"remove": func() error { return a.Remove(path) },
		"chmod":  func() error { return a.Chmod(path, 0777) },
	} {
		if err := op(); err == nil {
			t.Fatalf("blocked SFTP %s succeeded", name)
		}
	}
	f, err := b.OpenFile(filepath.Join(monitoredRoot, ".envrc"), os.O_WRONLY|os.O_TRUNC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("monitored change")); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "original" {
		t.Fatalf("blocked SFTP changed host file: %q %v", content, err)
	}
	if err := blockLog.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := monitorLog.Flush(); err != nil {
		t.Fatal(err)
	}
	events, err := blockLog.Entries()
	if err != nil {
		t.Fatal(err)
	}
	sawBlock, sawMonitor := false, false
	for _, e := range events {
		sawBlock = sawBlock || e.Outcome == "blocked" && e.Mode == "block"
		sawMonitor = sawMonitor || e.Outcome == "would_block" && e.Mode == "monitor"
	}
	if !sawBlock || !sawMonitor {
		t.Fatalf("write decisions missing or crossed: %+v", events)
	}
}

func TestExistingShareFollowsModeChanges(t *testing.T) {
	t.Setenv("AGENT_VM_GUARDED_WRITES", "")
	dir, root := t.TempDir(), t.TempDir()
	g, log, err := LoadRecorded(dir, "live", netguard.Monitor)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Flush()
	g.Ask = func(context.Context, string, string) (bool, bool) { return false, true }
	var monitor atomic.Bool
	g.MonitorNow = monitor.Load
	c := guardedClient(t, root, g.Allow)
	path := filepath.Join(root, ".envrc")
	for _, enabled := range []bool{true, false, true} {
		monitor.Store(enabled)
		f, err := c.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
		if f != nil {
			_ = f.Close()
		}
		if (err == nil) != enabled {
			t.Fatalf("monitor=%t, open error %v", enabled, err)
		}
	}
}
