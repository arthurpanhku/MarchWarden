package netguard

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestManagedPolicyDefaultsClosedWithMissingOrEmptyAllowlist(t *testing.T) {
	t.Setenv("AGENT_VM_UNSAFE_OPEN_NETWORK", "1")
	for _, body := range []string{"missing", "", "# no rules\n", "record destinations\n", "deny 8.8.8.8\n", "allow 1.1.1.1:443\n"} {
		t.Run(body, func(t *testing.T) {
			dir := t.TempDir()
			if body != "missing" {
				write(t, dir, body)
			}
			p, err := LoadManaged(dir)
			if err != nil {
				t.Fatal(err)
			}
			if p.Mode != Block || p.Open || !p.DecidesNames() {
				t.Fatalf("unexpected managed defaults: %+v", p)
			}
			if p.Allows("tcp", ap("9.9.9.9:443")) || p.Name("other.example") {
				t.Fatal("empty or partial policy opened unlisted destinations")
			}
		})
	}
}

func TestManagedAllowlistPreservesPortsAndExplicitDomains(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "allow 1.1.1.1:443\ndomain allowed.example\ndeny 8.8.8.8\n")
	p, err := LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Allows("tcp", ap("1.1.1.1:443")) || p.Allows("tcp", ap("1.1.1.1:80")) {
		t.Fatal("allow port was not enforced")
	}
	if p.Allows("tcp", ap("9.9.9.9:443")) {
		t.Fatal("address opened before authorized DNS answer")
	}
	p.Answered("not-allowed.example", []net.IP{net.ParseIP("9.9.9.9")})
	if p.Allows("tcp", ap("9.9.9.9:443")) {
		t.Fatal("unlisted name populated address allowlist")
	}
	p.Answered("allowed.example", []net.IP{net.ParseIP("9.9.9.9"), net.ParseIP("8.8.8.8")})
	if !p.Allows("tcp", ap("9.9.9.9:443")) || p.Allows("tcp", ap("8.8.8.8:443")) {
		t.Fatal("DNS answer defeated deny precedence")
	}
}

func TestMonitorRecordsDeviationsWithoutRelaxingIsolation(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mode monitor\ndeny 1.1.1.1\ndeny-domain denied.example\n")
	p, err := LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	var decisions []Decision
	p.Observed = func(_, _ string, d Decision) error { decisions = append(decisions, d); return nil }
	if !p.Allows("tcp", ap("1.1.1.1:443")) || !p.Name("denied.example") {
		t.Fatal("monitor blocked a policy deviation")
	}
	for _, d := range decisions {
		if !d.Allowed || !d.WouldBlock {
			t.Fatalf("deviation was not identified: %+v", d)
		}
	}
	for _, target := range []string{"127.0.0.1:80", "10.0.0.1:80", "169.254.169.254:80"} {
		if p.Allows("tcp", ap(target)) {
			t.Fatalf("monitor opened isolated destination %s", target)
		}
	}
	if p.Allows("icmp", ap("1.1.1.1:80")) {
		t.Fatal("monitor opened unsupported transport")
	}
	p.Observed = func(_, _ string, _ Decision) error { return errors.New("disk full") }
	if p.Allows("tcp", ap("1.1.1.1:443")) || p.Name("denied.example") {
		t.Fatal("monitor admitted an unrecorded deviation")
	}
}

func TestModeMustBeExplicitValidAndUnique(t *testing.T) {
	for _, body := range []string{"mode", "mode allow", "mode Monitor", "mode block extra", "mode monitor\nmode block", "mode block\nmode block"} {
		dir := t.TempDir()
		write(t, dir, body)
		if _, err := LoadManaged(dir); err == nil {
			t.Fatalf("invalid mode accepted: %q", body)
		}
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, FileName), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManaged(dir); err == nil {
		t.Fatal("unreadable policy became default internet access")
	}
}

func TestEvaluationAndAnswerRegistrationDoNotPublishPrematureAllows(t *testing.T) {
	p := &Policy{Mode: Block, Domains: []string{"allowed.example"}}
	calls := 0
	p.Allowed = func(_, _, _ string) { calls++ }
	_ = p.Evaluate("tcp", ap("1.1.1.1:443"))
	_ = p.NameDecision("allowed.example")
	p.Answered("allowed.example", []net.IP{net.ParseIP("1.1.1.1")})
	if calls != 0 {
		t.Fatal("evaluation or DNS registration emitted an admission record")
	}
	if !p.Allows("tcp", ap("1.1.1.1:443")) || calls != 1 {
		t.Fatal("final allow did not publish exactly once")
	}
}
