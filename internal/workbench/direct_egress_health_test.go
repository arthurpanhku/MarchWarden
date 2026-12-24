package workbench

import (
	"context"
	"testing"

	"github.com/arthurpanhku/Warden/internal/managedproxy"
	"github.com/arthurpanhku/Warden/internal/warden"
)

// The proxy health monitor runs every few seconds and closes the gate when the
// bundled core is not ready. A direct environment runs no core and applies no
// node, so the monitor found it permanently unready and closed the gate of a
// healthy run — including the authorization a finished check had just granted,
// which is why a direct environment could complete every check and still end
// up with "内置代理未就绪；外网保持关闭".
func TestProxyHealthLeavesADirectEnvironmentAlone(t *testing.T) {
	s, gate := appliedProxyHealthServer(t)
	unhealthy := func(context.Context, string, managedproxy.Store) string { return "readiness.configs.timeout" }

	cfg, err := loadConfig(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	// Direct egress, and no node applied: what a first direct run has.
	cfg.EgressMode = "direct"
	cfg.ProxyRevision = ""
	if err := writePrivate(s.configPath, cfg); err != nil {
		t.Fatal(err)
	}
	if before := gate.Status(); before.Mode != warden.GateOpen {
		t.Fatalf("the fixture did not start from an open gate: %+v", before)
	}

	s.checkProxyHealthWith(unhealthy)

	if state := gate.Status(); state.Mode != warden.GateOpen {
		t.Fatalf("the proxy health monitor closed a direct environment's gate: %+v", state)
	}
	s.mu.Lock()
	monitorError := s.safety.monitorError
	s.mu.Unlock()
	if monitorError != "" {
		t.Fatalf("a direct environment was reported unhealthy: %q", monitorError)
	}
}

// Proxy egress is unchanged: an unready core still closes the gate.
func TestProxyHealthStillClosesTheGateOnTheProxy(t *testing.T) {
	s, gate := appliedProxyHealthServer(t)
	unhealthy := func(context.Context, string, managedproxy.Store) string { return "readiness.configs.timeout" }

	s.checkProxyHealthWith(unhealthy)

	if state := gate.Status(); state.Mode != warden.GateClosed || state.Reason != proxyNotReadyReason {
		t.Fatalf("an unready core left the gate as %+v", state)
	}
}
