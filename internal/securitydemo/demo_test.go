package securitydemo

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/warden"
)

func TestDemoPreservesUserProfileAndProducesIndependentEvidence(t *testing.T) {
	t.Setenv("AGENT_VM_GUARDED_WRITES", "")
	sentinel := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(sentinel, []byte("user-profile-must-not-be-loaded"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(warden.ConfigEnv, sentinel)
	output := t.TempDir()
	first, err := Run(context.Background(), output)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Run(context.Background(), output)
	if err != nil {
		t.Fatal(err)
	}
	if first.Directory == second.Directory {
		t.Fatal("repeat demo overwrote existing evidence")
	}
	for _, report := range []Report{first, second} {
		if !report.Passed || report.LiveLeaseExpiry || !report.SyntheticEvidence || report.Scope != "local-protocol-demo" || len(report.Cases) != 22 {
			t.Fatalf("ambiguous or incomplete report: %+v", report)
		}
		bytes, err := os.ReadFile(filepath.Join(report.Directory, "report.json"))
		if err != nil {
			t.Fatal(err)
		}
		var stored Report
		if err := json.Unmarshal(bytes, &stored); err != nil {
			t.Fatal(err)
		}
		if !stored.Passed || len(stored.Cases) != 22 {
			t.Fatalf("stored report differs from result: %+v", stored)
		}
		for _, mode := range []string{"block", "monitor"} {
			path := filepath.Join(report.Directory, mode)
			events, err := egresslog.New(path).Entries()
			if err != nil {
				t.Fatal(err)
			}
			sawAdmission, sawConnection, sawFailure, sawMonitor := false, false, false, false
			for _, event := range events {
				sawAdmission = sawAdmission || event.Stage == "admission"
				sawConnection = sawConnection || event.Stage == "connect" && event.Outcome == "connected"
				sawFailure = sawFailure || event.Stage == "connect" && event.Outcome == "failed"
				sawMonitor = sawMonitor || event.Outcome == "would_block"
			}
			if !sawAdmission || !sawConnection || !sawFailure || sawMonitor != (mode == "monitor") {
				t.Fatalf("missing or misleading network evidence for %s: %+v", mode, events)
			}
			content, err := os.ReadFile(filepath.Join(path, "project", ".envrc"))
			if err != nil {
				t.Fatal(err)
			}
			if (string(content) == "synthetic-changed\n") != (mode == "monitor") {
				t.Fatalf("mode %s wrote wrong fixture", mode)
			}
			guardEvents, err := egresslog.NewRecord(filepath.Join(path, "guard", "decisions.jsonl")).Entries()
			if err != nil || len(guardEvents) == 0 {
				t.Fatalf("file guard evidence missing: %+v %v", guardEvents, err)
			}
		}
	}
	content, err := os.ReadFile(sentinel)
	if err != nil || string(content) != "user-profile-must-not-be-loaded" {
		t.Fatal("user profile changed")
	}
}

func TestDemoFailurePreservesAnExplicitFailedReport(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := Run(ctx, t.TempDir())
	if err == nil || !errors.Is(err, context.Canceled) || report.Passed {
		t.Fatalf("cancellation reported as success: %+v %v", report, err)
	}
	data, err := os.ReadFile(filepath.Join(report.Directory, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored Report
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Passed || stored.Error == "" {
		t.Fatalf("failure artifact hid error: %s", data)
	}
}

func TestDemoDoesNotReplaceAnOutputFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), path); err == nil {
		t.Fatal("output file accepted as a directory")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "keep" {
		t.Fatal("existing file overwritten")
	}
}
