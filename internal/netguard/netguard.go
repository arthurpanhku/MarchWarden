// Package netguard decides what a VM may reach on the network: the internet,
// never this machine, its local networks or the other VMs (through this
// machine's loopback, where their ports are forwarded), unless the user
// allows it in ~/.agent-vm/network. That file can also refuse: a deny line
// overrides every allow, so a destination can be ruled out without first
// enumerating everything that stays reachable. It runs in the hostagent,
// where every connection the guest opens is made (Lima's per-instance
// netstack).
package netguard

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FileName is the policy's file in agent-vm's state folder.
const FileName = "network"

// resolvedFor is how long an address answered for an allowed domain stays
// reachable: a connection pool may reuse it well after the lookup.
const resolvedFor = 30 * time.Minute

// Mode controls destination-policy enforcement; isolation remains separate.
type Mode string

const (
	Block   Mode = "block"
	Monitor Mode = "monitor"
)

// Decision describes admission, not a completed connection.
type Decision struct {
	Allowed    bool
	Rule       string
	WouldBlock bool
}

// Policy decides destination admission. Its zero value preserves standalone
// agent-vm semantics; managed MarchWarden policies default to Block.
type Policy struct {
	liveMode Mode
	source   string
	digest   [sha256.Size]byte
	present  bool
	// Empty preserves the standalone agent-vm policy. MarchWarden uses Block.
	Mode Mode
	// Observed receives the final combined gate/policy decision. An error
	// prevents admission, including in monitor mode.
	Observed func(network, destination string, decision Decision) error
	// Open turns isolation off (AGENT_VM_UNSAFE_OPEN_NETWORK=1).
	Open bool
	// Allow are reachable whatever else: an address or network, every port
	// when Port is 0.
	Allow []Rule
	// Domains, when any, are the only names of the internet the VMs may
	// reach, subdomains included: an address is reachable once agent-vm's
	// DNS gave it for one of them.
	Domains []string
	// Deny are refused whatever else says, including Open and an address an
	// allow line or a resolved domain would otherwise permit. Refusing is
	// never the unsafe answer, so nothing overrides it.
	Deny []Rule
	// DenyDomains are names the VMs may not resolve, subdomains included.
	// A name they cannot resolve they cannot reach by name; reaching the
	// same host by address is a separate question, for a Deny rule.
	DenyDomains []string
	// Refused, when set, is told about every destination this policy turns
	// away, with the rule that turned it away. The gate can then be shown to
	// have refused something rather than merely asserted to be closed. It is
	// called from the path that decides each connection, so it must not
	// block; the caller is expected to coalesce and bound what it keeps.
	Refused func(network, destination, rule string)
	// RecordDestinations turns on the record of where the environment went,
	// as opposed to where it was turned away. It is off unless the policy
	// file asks for it: refusals are the gate's own evidence and are few,
	// while the destinations reached are a list of everywhere the
	// environment has been, which is the operator's to ask for.
	RecordDestinations bool
	// Allowed, when set, is told about every destination this policy lets
	// through, with the rule that let it through. It runs on the path that
	// decides every connection the environment makes, not only the rare
	// refused ones, so the caller must keep its work small.
	Allowed func(network, destination, rule string)

	mu       sync.Mutex
	resolved map[netip.Addr]time.Time
}

// Rule is an allow or deny line: a network, and a port or 0 for every one.
type Rule struct {
	Net  netip.Prefix
	Port uint16
}

// Load reads the policy from the state folder's network file (none: the
// default), and AGENT_VM_UNSAFE_OPEN_NETWORK.
func Load(stateDir string) (*Policy, error) { return loadPolicy(stateDir, "") }

// LoadManaged defaults to a closed allowlist and ignores the legacy unsafe
// network environment switch. Only an explicit mode monitor permits deviations.
func LoadManaged(stateDir string) (*Policy, error) { return loadPolicy(stateDir, Block) }

func loadPolicy(stateDir string, mode Mode) (*Policy, error) {
	p := &Policy{Mode: mode, Open: mode == "" && os.Getenv("AGENT_VM_UNSAFE_OPEN_NETWORK") == "1"}
	p.source = stateDir + "/" + FileName
	f, err := os.Open(p.source)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	sc := bufio.NewScanner(io.TeeReader(f, h))
	modeSeen := false
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s/%s, line %d: want 'allow <address>', 'deny <address>', 'domain <name>', 'deny-domain <name>', 'record destinations' or 'mode block|monitor'", stateDir, FileName, n)
		}
		switch fields[0] {
		case "mode":
			if modeSeen || fields[1] != string(Block) && fields[1] != string(Monitor) {
				return nil, fmt.Errorf("%s/%s, line %d: mode must appear once as block or monitor", stateDir, FileName, n)
			}
			modeSeen = true
			p.Mode, p.Open = Mode(fields[1]), false
		case "allow", "deny":
			rules, err := parseAddress(fields[1])
			if err != nil {
				return nil, fmt.Errorf("%s/%s, line %d: %v", stateDir, FileName, n, err)
			}
			if fields[0] == "deny" {
				p.Deny = append(p.Deny, rules...)
			} else {
				p.Allow = append(p.Allow, rules...)
			}
		case "record":
			if fields[1] != "destinations" {
				return nil, fmt.Errorf("%s/%s, line %d: unknown %q (record destinations)", stateDir, FileName, n, fields[1])
			}
			p.RecordDestinations = true
		case "domain", "deny-domain":
			d := strings.ToLower(strings.TrimSuffix(strings.TrimPrefix(fields[1], "*."), "."))
			if d == "" || strings.ContainsAny(d, "/:*") {
				return nil, fmt.Errorf("%s/%s, line %d: %q is not a domain name", stateDir, FileName, n, fields[1])
			}
			if fields[0] == "deny-domain" {
				p.DenyDomains = append(p.DenyDomains, d)
			} else {
				p.Domains = append(p.Domains, d)
			}
		default:
			return nil, fmt.Errorf("%s/%s, line %d: unknown %q (allow, deny, domain, deny-domain, record)", stateDir, FileName, n, fields[0])
		}
	}
	p.present = true
	copy(p.digest[:], h.Sum(nil))
	return p, sc.Err()
}

// CurrentMode is the effective mode. Mode remains the immutable startup
// value used to distinguish managed policies from legacy standalone ones.
func (p *Policy) CurrentMode() Mode {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.liveMode != "" {
		return p.liveMode
	}
	return p.Mode
}

// ModeReplacement admits only a change between two managed modes. Missing
// files and other policy edits still require a fresh runtime.
func (p *Policy) ModeReplacement() *Policy {
	if p.Mode == "" {
		return nil
	}
	info, err := os.Stat(p.source)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	next, err := LoadManaged(filepath.Dir(p.source))
	if err != nil || !next.present || next.Mode == p.Mode || next.RecordDestinations != p.RecordDestinations ||
		!slices.Equal(next.Allow, p.Allow) || !slices.Equal(next.Deny, p.Deny) ||
		!slices.Equal(next.Domains, p.Domains) || !slices.Equal(next.DenyDomains, p.DenyDomains) {
		return nil
	}
	return next
}

// ApplyMode is called only after the old gate epoch has been revoked.
func (p *Policy) ApplyMode(mode Mode) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.liveMode = mode
	// The guest may retain DNS answers across a live switch. ModeReplacement
	// guarantees unchanged rules, and Answered only caches strict matches.
	// Keep their original deadlines without extending any address grant.
}

// SourceCurrent compares with the exact bytes parsed at startup, including
// the distinction between an absent file and an explicitly empty one.
func (p *Policy) SourceCurrent() bool {
	info, err := os.Stat(p.source)
	if err != nil {
		return !p.present && errors.Is(err, os.ErrNotExist)
	}
	if !p.present || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(p.source)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return false
	}
	return p.digest == [sha256.Size]byte(h.Sum(nil))
}

// parseAddress reads 10.0.0.5, 10.0.0.5:8080, [::1]:8080, 192.168.1.0/24,
// localhost:11434 (127.0.0.1 and ::1), for an allow or a deny line.
func parseAddress(s string) ([]Rule, error) {
	if pf, err := netip.ParsePrefix(s); err == nil {
		return []Rule{{Net: pf.Masked()}}, nil
	}
	host, port := s, uint16(0)
	if h, p, err := net.SplitHostPort(s); err == nil {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return nil, fmt.Errorf("bad port in %q", s)
		}
		host, port = h, uint16(n)
	}
	if host == "localhost" {
		return []Rule{
			{Net: netip.PrefixFrom(netip.MustParseAddr("127.0.0.1"), 32), Port: port},
			{Net: netip.PrefixFrom(netip.IPv6Loopback(), 128), Port: port},
		}, nil
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return nil, fmt.Errorf("%q is not an address, an address:port or a network", s)
	}
	a = a.Unmap()
	return []Rule{{Net: netip.PrefixFrom(a, a.BitLen()), Port: port}}, nil
}

// reserved are the ranges the standard library does not call private, that
// never lead to the internet: carrier-grade NAT (VPNs like Tailscale), IETF
// protocol assignments, documentation, benchmarking (proxies use it for fake
// addresses), and the reserved class E with the broadcast address.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),          // IPv4-compatible, deprecated
	netip.MustParsePrefix("100::/64"),       // discard
	netip.MustParsePrefix("2001:db8::/32"),  // documentation
	netip.MustParsePrefix("fec0::/10"),      // site-local, deprecated
	netip.MustParsePrefix("64:ff9b:1::/48"), // local-use NAT64
}

var (
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	sixToFour = netip.MustParsePrefix("2002::/16")
	teredo    = netip.MustParsePrefix("2001::/32")
)

// internal reports whether a is of this machine or its local networks, or
// not routed: an IPv6 address that embeds such an IPv4 one (NAT64, 6to4,
// Teredo) is too, as a router of the host's network may translate it.
func internal(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsInterfaceLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, r := range reserved {
		if r.Contains(a) {
			return true
		}
	}
	b := a.As16()
	switch {
	case a.Is4():
		return false
	case nat64.Contains(a):
		return internal(netip.AddrFrom4([4]byte(b[12:])))
	case sixToFour.Contains(a):
		return internal(netip.AddrFrom4([4]byte(b[2:6])))
	case teredo.Contains(a):
		// The server's address, and the client's with its bits flipped.
		client := [4]byte{^b[12], ^b[13], ^b[14], ^b[15]}
		return internal(netip.AddrFrom4([4]byte(b[4:8]))) || internal(netip.AddrFrom4(client))
	}
	return false
}

func (p *Policy) report(network, destination, rule string) bool {
	if p.Refused != nil {
		p.Refused(network, destination, rule)
	}
	return false
}

func (p *Policy) permit(network, destination, rule string) bool {
	if p.Allowed != nil {
		p.Allowed(network, destination, rule)
	}
	return true
}

// Allows reports whether the guest may reach dst over network ("tcp" or
// "udp": nothing else is allowed).
func (p *Policy) Allows(network string, dst netip.AddrPort) bool {
	return p.allows(network, dst, net.InterfaceAddrs)
}

func (p *Policy) allows(network string, dst netip.AddrPort, interfaceAddrs func() ([]net.Addr, error)) bool {
	d := p.evaluate(network, dst, interfaceAddrs)
	return p.RecordDecision(network, dst.String(), d) == nil && d.Allowed
}

// Evaluate has no observation side effects, so the host can combine it with
// the lease gate before publishing one final admission decision.
func (p *Policy) Evaluate(network string, dst netip.AddrPort) Decision {
	return p.evaluate(network, dst, net.InterfaceAddrs)
}

func (p *Policy) evaluate(network string, dst netip.AddrPort, interfaces func() ([]net.Addr, error)) Decision {
	d := p.strictAddress(network, dst, interfaces)
	// Monitoring relaxes destination policy, never host/private isolation,
	// malformed destinations or unsupported transports. The lease gate is
	// composed by the host and is never relaxed here.
	if !d.Allowed && p.CurrentMode() == Monitor && dst.IsValid() && (network == "tcp" || network == "udp") &&
		!internal(dst.Addr()) && offHost(dst.Addr().Unmap(), interfaces) {
		d.Allowed, d.WouldBlock = true, true
	}
	return d
}

func (p *Policy) strictAddress(network string, dst netip.AddrPort, interfaces func() ([]net.Addr, error)) Decision {
	a := dst.Addr().Unmap().WithZone("")
	for _, r := range p.Deny {
		if r.Net.Contains(a) && (r.Port == 0 || r.Port == dst.Port()) {
			return Decision{Rule: "deny " + r.Net.String()}
		}
	}
	if p.Mode == "" && p.Open {
		return Decision{Allowed: true, Rule: "isolation off"}
	}
	if !dst.IsValid() || network != "tcp" && network != "udp" {
		return Decision{Rule: "network kind"}
	}
	for _, r := range p.Allow {
		if r.Net.Contains(a) && (r.Port == 0 || r.Port == dst.Port()) {
			return Decision{Allowed: true, Rule: "allow " + r.Net.String()}
		}
	}
	if internal(a) || !offHost(a, interfaces) {
		return Decision{Rule: "host or private network"}
	}
	if len(p.Domains) == 0 && p.Mode == "" {
		return Decision{Allowed: true, Rule: "public internet"}
	}
	p.mu.Lock()
	until, ok := p.resolved[a]
	p.mu.Unlock()
	if ok && time.Now().Before(until) {
		return Decision{Allowed: true, Rule: "resolved for an allowed domain"}
	}
	if p.Mode == "" {
		return Decision{Rule: "not resolved for an allowed domain"}
	}
	return Decision{Rule: "not in destination allowlist"}
}

// RecordDecision publishes only the caller's final decision. Older callbacks
// are retained for the standalone CLI and existing integrations.
func (p *Policy) RecordDecision(network, destination string, d Decision) error {
	if p.Observed != nil {
		return p.Observed(network, destination, d)
	}
	if d.Allowed {
		p.permit(network, destination, d.Rule)
	} else {
		p.report(network, destination, d.Rule)
	}
	return nil
}

// Each new flow needs a current interface list. A public address can become
// local between connections, and a failed lookup cannot establish isolation.
func offHost(a netip.Addr, interfaceAddrs func() ([]net.Addr, error)) bool {
	addrs, err := interfaceAddrs()
	if err != nil || len(addrs) == 0 {
		return false
	}
	for _, addr := range addrs {
		n, ok := addr.(*net.IPNet)
		if !ok || n == nil {
			return false
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if !ok || ip.Unmap() == a {
			return false
		}
	}
	return true
}

// Name reports whether the guest may resolve name: with Domains, those and
// their subdomains only. That includes host.lima.internal and the VM's own
// name, which then get NXDOMAIN from the resolver.
func (p *Policy) Name(name string) bool {
	d := p.NameDecision(name)
	return p.RecordDecision("dns", name, d) == nil && d.Allowed
}

func (p *Policy) NameDecision(name string) Decision {
	d := p.strictName(name)
	if !d.Allowed && p.CurrentMode() == Monitor {
		d.Allowed, d.WouldBlock = true, true
	}
	return d
}

func (p *Policy) strictName(name string) Decision {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	for _, d := range p.DenyDomains {
		if name == d || strings.HasSuffix(name, "."+d) {
			return Decision{Rule: "deny-domain " + d}
		}
	}
	if p.Mode == "" && (p.Open || len(p.Domains) == 0) {
		return Decision{Allowed: true, Rule: "no allowed-domain list"}
	}
	for _, d := range p.Domains {
		if name == d || strings.HasSuffix(name, "."+d) {
			return Decision{Allowed: true, Rule: "domain " + d}
		}
	}
	return Decision{Rule: "not an allowed domain"}
}

// DecidesNames reports whether the policy has anything to say about names,
// and so whether the resolvers need its hooks. Either list counts: a policy
// that only refuses names still has to see them, or its deny-domain lines
// quietly do nothing.
func (p *Policy) DecidesNames() bool {
	return p.Mode != "" || len(p.Domains) > 0 || len(p.DenyDomains) > 0
}

// Answered records the addresses given for an allowed name: reachable for
// resolvedFor.
func (p *Policy) Answered(name string, ips []net.IP) {
	if !p.strictName(name).Allowed {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.resolved == nil {
		p.resolved = map[netip.Addr]time.Time{}
	}
	now := time.Now()
	for a, until := range p.resolved {
		if !now.Before(until) {
			delete(p.resolved, a)
		}
	}
	until := now.Add(resolvedFor)
	for _, ip := range ips {
		if a, ok := netip.AddrFromSlice(ip); ok {
			p.resolved[a.Unmap()] = until
		}
	}
}
