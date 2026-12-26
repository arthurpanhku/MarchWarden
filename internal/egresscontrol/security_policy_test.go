package egresscontrol

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	mdns "github.com/miekg/dns"
)

func managedPolicy(t *testing.T, body string) (*netguard.Policy, *egresslog.Log) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "network"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := netguard.LoadManaged(dir)
	if err != nil {
		t.Fatal(err)
	}
	log := egresslog.New(dir)
	p.Observed = func(network, destination string, d netguard.Decision) error {
		return RecordDecision(log, p, network, destination, d)
	}
	return p, log
}

func TestFinalAdmissionDoesNotRecordPrematureAllows(t *testing.T) {
	for _, open := range []bool{true, false} {
		p, log := managedPolicy(t, "allow 1.1.1.1:443\nrecord destinations\n")
		gate := func(string, netip.AddrPort) bool { return open }
		admitted := Outbound(p, gate)("tcp", addr(t, "1.1.1.1:443"))
		if admitted != open {
			t.Fatalf("open=%v admitted=%v", open, admitted)
		}
		rows, err := log.Entries()
		if err != nil || len(rows) != 1 || rows[0].Allowed != open || rows[0].Stage != "admission" {
			t.Fatalf("premature or missing admission open=%v: %+v %v", open, rows, err)
		}
		if Outbound(p, gate)("tcp", addr(t, "9.9.9.9:443")) {
			t.Fatal("unlisted destination admitted")
		}
	}
	open := func(string, netip.AddrPort) bool { return true }
	if Outbound(nil, open)("tcp", addr(t, "1.1.1.1:443")) {
		t.Fatal("missing policy opened an exit")
	}
}

func TestMonitorCannotReopenARealGateOrItsRevokedLease(t *testing.T) {
	p, log := managedPolicy(t, "mode monitor\n")
	cfg := warden.InitialConfig()
	gate, err := warden.NewEgressGate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if Outbound(p, gate.Allows)("tcp", addr(t, "1.1.1.1:443")) {
		t.Fatal("monitor bypassed an initially closed gate")
	}
	if err := gate.BeginCheck(); err != nil {
		t.Fatal(err)
	}
	status := gate.Status()
	report := warden.SafetyReport{ID: "fixture", Policy: warden.SafetyPolicyVersion, RunID: status.RunID,
		CheckID: status.CheckID, Configuration: status.Configuration}
	// The current check timestamp is set by the caller, not supplied by a guest.
	report.CreatedAt = time.Now()
	for _, id := range []string{"egress_policy", "egress_transport", "dns_transport", "guest_settings", "browser_settings", "filesystem_boundary", "management_boundary", "fail_closed", "udp_policy", "ipv6_policy", "network_posture"} {
		report.Checks = append(report.Checks, warden.SafetyCheck{ID: id, State: warden.CheckPassed, Critical: true, Evidence: "fixture", CheckedAt: report.CreatedAt})
	}
	if err := gate.Grant(report); err != nil {
		t.Fatal(err)
	}
	confined := Outbound(p, gate.Allows)
	if !confined("tcp", addr(t, "1.1.1.1:443")) {
		t.Fatal("open gate blocked a monitored public deviation")
	}
	gate.Close("revoked")
	if confined("tcp", addr(t, "1.1.1.1:443")) {
		t.Fatal("monitor reopened revoked gate")
	}
	events, err := log.Entries()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range events {
		found = found || event.Outcome == "would_block" && event.Allowed
	}
	if !found {
		t.Fatalf("monitor deviation was not recorded: %+v", events)
	}
}

func TestDialRechecksAdmissionAndSeparatesTransportOutcomes(t *testing.T) {
	for _, failed := range []bool{false, true} {
		p, log := managedPolicy(t, "allow 1.1.1.1:443\nrecord destinations\n")
		peerClosed := false
		var peer net.Conn
		dial := func(context.Context, string, string) (net.Conn, error) {
			if failed {
				return nil, errors.New("synthetic transport failure")
			}
			var c net.Conn
			c, peer = net.Pipe()
			return c, nil
		}
		open := func(string, netip.AddrPort) bool { return true }
		c, err := Dial(p, open, dial, log)(context.Background(), "tcp", "1.1.1.1:443")
		if (err != nil) != failed {
			t.Fatalf("failed=%v err=%v", failed, err)
		}
		if c != nil {
			_ = c.Close()
			_ = peer.Close()
			peerClosed = true
		}
		if !failed && !peerClosed {
			t.Fatal("successful transport missing")
		}
		events, err := log.Entries()
		outcome := "connected"
		if failed {
			outcome = "failed"
		}
		if err != nil || len(events) != 1 || events[0].Stage != "connect" || events[0].Outcome != outcome {
			t.Fatalf("wrong transport evidence: %+v %v", events, err)
		}
	}
	p, log := managedPolicy(t, "allow 1.1.1.1:443\n")
	calls := 0
	dial := func(context.Context, string, string) (net.Conn, error) {
		calls++
		return nil, errors.New("must not dial")
	}
	open := func(string, netip.AddrPort) bool { return true }
	closed := func(string, netip.AddrPort) bool { return false }
	for _, tc := range []struct {
		address string
		gate    func(string, netip.AddrPort) bool
	}{
		{"9.9.9.9:443", open}, {"1.1.1.1:443", closed}, {"unresolved.example:443", open},
	} {
		if _, err := Dial(p, tc.gate, dial, log)(context.Background(), "tcp", tc.address); err == nil {
			t.Fatal("dial bypassed policy or gate")
		}
	}
	if calls != 0 {
		t.Fatal("rejected admission invoked transport")
	}
}

func TestDNSPolicyCoversCustomExchangesAndRegistersOnlyAuthorizedAnswers(t *testing.T) {
	p, log := managedPolicy(t, "domain allowed.example\nrecord destinations\n")
	calls := 0
	exchange := func(_ context.Context, q *mdns.Msg) (*mdns.Msg, error) {
		calls++
		r := new(mdns.Msg).SetReply(q)
		for _, text := range []string{"allowed.example. 60 IN CNAME cdn.example.", "cdn.example. 60 IN A 1.1.1.1", "unrelated.example. 60 IN A 9.9.9.9"} {
			rr, err := mdns.NewRR(text)
			if err != nil {
				t.Fatal(err)
			}
			r.Answer = append(r.Answer, rr)
		}
		return r, nil
	}
	wrapped := DNS(p, exchange, log)
	q := new(mdns.Msg).SetQuestion("denied.example.", mdns.TypeA)
	reply, err := wrapped(context.Background(), q)
	if err != nil || reply.Rcode != mdns.RcodeNameError || calls != 0 {
		t.Fatalf("denied query reached upstream: %+v %v calls=%d", reply, err, calls)
	}
	q.SetQuestion("allowed.example.", mdns.TypeA)
	if _, err := wrapped(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	if !p.Evaluate("tcp", addr(t, "1.1.1.1:443")).Allowed {
		t.Fatal("authorized CNAME address not admitted")
	}
	if p.Evaluate("tcp", addr(t, "9.9.9.9:443")).Allowed {
		t.Fatal("unrelated answer poisoned destination allowlist")
	}
	q.Question = append(q.Question, mdns.Question{Name: "denied.example.", Qtype: mdns.TypeA, Qclass: mdns.ClassINET})
	reply, err = wrapped(context.Background(), q)
	if err != nil || reply.Rcode != mdns.RcodeFormatError || calls != 1 {
		t.Fatal("multi-question query escaped validation")
	}
}

func TestDNSFailureDoesNotBecomeAnAllowedOrResolvedRecord(t *testing.T) {
	p, log := managedPolicy(t, "domain allowed.example\nrecord destinations\n")
	q := new(mdns.Msg).SetQuestion("allowed.example.", mdns.TypeA)
	wrapped := DNS(p, func(context.Context, *mdns.Msg) (*mdns.Msg, error) { return nil, warden.ErrGateClosed }, log)
	if _, err := wrapped(context.Background(), q); err == nil {
		t.Fatal("closed DNS transport succeeded")
	}
	events, err := log.Entries()
	if err != nil || len(events) != 1 || events[0].Allowed || events[0].Stage != "dns_result" || events[0].Outcome != "failed" {
		t.Fatalf("failed DNS exchange was claimed as allowed: %+v %v", events, err)
	}
}

func TestRecordFailurePreventsMonitorAdmissionAndClosesUnrecordedConnection(t *testing.T) {
	p, _ := managedPolicy(t, "mode monitor\n")
	p.Observed = func(_, _ string, _ netguard.Decision) error { return errors.New("disk full") }
	open := func(string, netip.AddrPort) bool { return true }
	if Outbound(p, open)("tcp", addr(t, "1.1.1.1:443")) {
		t.Fatal("unrecorded monitor admission")
	}
	// Make the actual transport result record unwritable after dial succeeds.
	blockedDir := t.TempDir()
	brokenLog := egresslog.NewRecord(blockedDir)
	client, peer := net.Pipe()
	defer peer.Close()
	dial := func(context.Context, string, string) (net.Conn, error) { return client, nil }
	c, err := Dial(p, open, dial, brokenLog)(context.Background(), "tcp", "1.1.1.1:443")
	if err == nil || c != nil {
		t.Fatal("unrecorded monitored connection returned to guest")
	}
	if _, err := client.Write([]byte("x")); err == nil {
		t.Fatal("unrecorded connection was not closed")
	}
}
