package warden

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"testing"
)

// A direct environment needs no proxy node at all: that requirement is what
// made a fresh install unusable until someone supplied one. The allowlist,
// not a third party, is what confines where the environment may connect.
func TestDirectEgressNeedsNoProxyAndKeepsExistingProfilesOnTheProxy(t *testing.T) {
	proxy := DefaultConfig()
	direct := DefaultConfig()
	direct.EgressMode = "direct"

	if proxy.DirectEgress() {
		t.Fatal("an unset mode must stay on the proxy")
	}
	if !direct.DirectEgress() {
		t.Fatal("direct mode was not recognised")
	}
	// An unset mode must serialise exactly as before, so an existing profile
	// keeps its configuration fingerprint and its current safety report.
	explicit := DefaultConfig()
	explicit.EgressMode = "proxy"
	if proxy.Fingerprint() == explicit.Fingerprint() {
		t.Fatal("an explicit proxy mode must be distinguishable from an unset one")
	}
	if proxy.Fingerprint() == direct.Fingerprint() {
		t.Fatal("changing the egress mode must change the fingerprint")
	}

	// A direct environment has nothing to apply, so the node requirement that
	// blocked a first run no longer applies to it.
	if err := direct.RequireManagedProxy(t.TempDir()); err != nil {
		t.Fatalf("direct egress still demanded a proxy node: %v", err)
	}
	if err := proxy.RequireManagedProxy(t.TempDir()); err == nil {
		t.Fatal("proxy egress must still require an applied node")
	}
}

func TestDirectEgressValidatesWithoutAUsableProxyEndpoint(t *testing.T) {
	c := DefaultConfig()
	c.EgressMode = "direct"
	c.ProxyURL = ""
	if err := c.Validate(); err != nil {
		t.Fatalf("direct egress required a proxy endpoint: %v", err)
	}
	// The rest of the configuration is still checked.
	bad := c
	bad.Timezone = "Local"
	if err := bad.Validate(); err == nil {
		t.Fatal("direct egress skipped the remaining configuration checks")
	}
	unknown := DefaultConfig()
	unknown.EgressMode = "whatever"
	if err := unknown.Validate(); err == nil {
		t.Fatal("an unknown egress mode was accepted")
	}
	// Proxy mode keeps its endpoint rules.
	stillProxy := DefaultConfig()
	stillProxy.ProxyURL = ""
	if err := stillProxy.Validate(); err == nil {
		t.Fatal("proxy egress accepted an empty endpoint")
	}
}

// The dial itself must reach the target, not an upstream. A proxy left in the
// configuration is simply unused.
func TestDirectEgressDialsTheTargetAndNotTheConfiguredProxy(t *testing.T) {
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		c, err := target.Accept()
		if err != nil {
			return
		}
		accepted <- struct{}{}
		_ = c.Close()
	}()

	c := DefaultConfig()
	c.EgressMode = "direct"
	// A proxy nobody listens on: a direct dial must never touch it.
	c.ProxyURL = "socks5://127.0.0.1:9"
	e, err := NewEgress(c)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := e.DialContext(context.Background(), "tcp", target.Addr().String())
	if err != nil {
		t.Fatalf("direct dial failed: %v", err)
	}
	defer conn.Close()
	<-accepted
	if got := conn.RemoteAddr().String(); got != target.Addr().String() {
		t.Fatalf("direct dial landed on %s, want %s", got, target.Addr())
	}
}

func TestDirectEgressFailureNamesTheMachineNetworkAndNoProxy(t *testing.T) {
	c := DefaultConfig()
	c.EgressMode = "direct"
	e, err := NewEgress(c)
	if err != nil {
		t.Fatal(err)
	}
	// Port 9 on loopback is admitted by the dialer and refused by the host.
	_, err = e.DialContext(context.Background(), "tcp", "127.0.0.1:9")
	if err == nil {
		t.Fatal("a refused direct dial reported success")
	}
	if strings.Contains(err.Error(), "代理") {
		t.Fatalf("a direct failure blamed a proxy: %v", err)
	}
	if !strings.Contains(err.Error(), "本机网络") {
		t.Fatalf("a direct failure did not name the machine's own network: %v", err)
	}
}

// Direct egress must not widen what the environment may reach: the gate still
// admits only public IPv4 TCP, and the netguard allowlist is applied beside it.
func TestDirectEgressStillRefusesPrivateAndNonTCPDestinations(t *testing.T) {
	c := DefaultConfig()
	c.EgressMode = "direct"
	e, err := NewEgress(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		network string
		addr    string
	}{
		{"tcp", "127.0.0.1:443"},
		{"tcp", "10.0.0.1:443"},
		{"tcp", "192.168.1.1:443"},
		{"udp", "1.1.1.1:443"},
		{"tcp", "[2001:db8::1]:443"},
	} {
		dst, err := netip.ParseAddrPort(tc.addr)
		if err != nil {
			t.Fatal(err)
		}
		if e.Allows(tc.network, dst) {
			t.Fatalf("direct egress admitted %s %s", tc.network, tc.addr)
		}
	}
	public, _ := netip.ParseAddrPort("1.1.1.1:443")
	if !e.Allows("tcp", public) {
		t.Fatal("direct egress refused an ordinary public destination")
	}
}

// A brand-new profile is created direct, so a first run works with nothing
// configured. DefaultConfig stays on the proxy because an existing profile
// that predates the mode expects exactly that, and because changing the
// in-code baseline would quietly move every proxy test onto the direct path.
func TestANewProfileIsCreatedDirectWhileTheBaselineStaysOnTheProxy(t *testing.T) {
	if !InitialConfig().DirectEgress() {
		t.Fatal("a new profile was not created with direct egress")
	}
	if DefaultConfig().DirectEgress() {
		t.Fatal("the baseline configuration moved off the proxy")
	}
	// The two differ in the mode and nothing else.
	baseline := DefaultConfig()
	baseline.EgressMode = "direct"
	if baseline != InitialConfig() {
		t.Fatalf("a new profile differs from the baseline by more than the mode:\n%+v\n%+v", InitialConfig(), baseline)
	}
	// What a new profile is created with must be a configuration that loads.
	if err := InitialConfig().Validate(); err != nil {
		t.Fatalf("a new profile is not valid: %v", err)
	}
	// And it needs no node, which is the point.
	if err := InitialConfig().RequireManagedProxy(t.TempDir()); err != nil {
		t.Fatalf("a new profile still demanded a proxy node: %v", err)
	}
}
