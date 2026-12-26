package containerenv

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresscontrol"
	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/miekg/dns"
)

func TestContainerNetworkUsesManagedPolicyAndRecordsFinalDecisions(t *testing.T) {
	for _, mode := range []netguard.Mode{netguard.Block, netguard.Monitor} {
		cfg := warden.InitialConfig()
		gate, err := warden.NewEgressGate(cfg)
		if err != nil {
			t.Fatal(err)
		}
		p := &netguard.Policy{Mode: mode, RecordDestinations: true}
		log := egresslog.New(t.TempDir())
		p.Observed = func(network, destination string, d netguard.Decision) error {
			return egresscontrol.RecordDecision(log, p, network, destination, d)
		}
		config := policyNetworkConfiguration(gate, nil, p, log)
		dst := netip.MustParseAddrPort("1.1.1.1:443")
		if config.Outbound("tcp", dst) {
			t.Fatal("closed container gate admitted traffic")
		}
		if err := gate.BeginCheck(); err != nil {
			t.Fatal(err)
		}
		s := gate.Status()
		r := warden.SafetyReport{Policy: warden.SafetyPolicyVersion, ID: "fixture", CheckID: s.CheckID, RunID: s.RunID, Configuration: s.Configuration, CreatedAt: time.Now()}
		for _, id := range []string{"egress_policy", "egress_transport", "dns_transport", "guest_settings", "browser_settings", "filesystem_boundary", "management_boundary", "fail_closed", "udp_policy", "ipv6_policy", "network_posture"} {
			r.Checks = append(r.Checks, warden.SafetyCheck{ID: id, State: warden.CheckPassed, Critical: true, Evidence: "fixture", CheckedAt: r.CreatedAt})
		}
		if err := gate.Grant(r); err != nil {
			t.Fatal(err)
		}
		if got := config.Outbound("tcp", dst); got != (mode == netguard.Monitor) {
			t.Fatalf("container mode=%s admission=%v", mode, got)
		}
		// DNS with an empty block allowlist must not invoke the upstream exchange.
		if mode == netguard.Block {
			reply, err := config.DNSExchange(context.Background(), new(dns.Msg).SetQuestion("unlisted.example.", dns.TypeA))
			if err != nil || reply.Rcode != dns.RcodeNameError {
				t.Fatalf("container DNS policy bypass: %+v %v", reply, err)
			}
		}
		gate.Close("test end")
		if config.Outbound("tcp", dst) {
			t.Fatal("revoked container gate was reopened")
		}
		if entries, err := log.Entries(); err != nil || len(entries) == 0 {
			t.Fatalf("container decisions missing: %+v %v", entries, err)
		}
	}
}
