package netguard

import (
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

// A deny line refuses an address the default policy would have reached.
func TestDenyRefusesWhatWouldOtherwiseBeReached(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "deny 1.1.1.1\ndeny 8.8.0.0/16\ndeny 9.9.9.9:443 # this port only\n")
	p := load(t, dir)
	for dst, want := range map[string]bool{
		"1.1.1.1:443": false,
		"1.0.0.1:443": true, // a neighbour is not denied
		"8.8.8.8:53":  false,
		"8.9.0.1:53":  true,
		"9.9.9.9:443": false,
		"9.9.9.9:80":  true, // the line named a port
		"2.2.2.2:443": true,
	} {
		if got := p.Allows("tcp", ap(dst)); got != want {
			t.Errorf("%s: %v, want %v", dst, got, want)
		}
	}
}

// The order in the file does not matter: a refusal outranks an allow however
// they are written, so a rule cannot be defeated by putting it first.
func TestDenyOutranksAllow(t *testing.T) {
	for _, body := range []string{
		"allow 10.0.0.0/8\ndeny 10.1.2.3\n",
		"deny 10.1.2.3\nallow 10.0.0.0/8\n",
	} {
		dir := t.TempDir()
		write(t, dir, body)
		p := load(t, dir)
		if p.Allows("tcp", ap("10.1.2.3:22")) {
			t.Errorf("%q: the denied address was reached", body)
		}
		// The rest of the allowed network is untouched.
		if !p.Allows("tcp", ap("10.1.2.4:22")) {
			t.Errorf("%q: the deny line took the whole allow line with it", body)
		}
	}
}

// Isolation being off is for debugging; a refusal is a rule the user wrote.
// An environment variable must not reopen it.
func TestDenyOutranksOpenNetwork(t *testing.T) {
	p := &Policy{Open: true, Deny: []Rule{{Net: netip.MustParsePrefix("169.254.169.254/32")}}}
	if p.Allows("tcp", ap("169.254.169.254:80")) {
		t.Error("AGENT_VM_UNSAFE_OPEN_NETWORK reopened a refused address")
	}
	// Open otherwise still means open.
	if !p.Allows("tcp", ap("127.0.0.1:5432")) {
		t.Error("open stopped meaning open")
	}
}

// A refusal also beats an address that a resolved domain made reachable,
// which is the case a name-based allowlist cannot cover by itself.
func TestDenyOutranksAResolvedDomain(t *testing.T) {
	p := &Policy{
		Domains: []string{"example.com"},
		Deny:    []Rule{{Net: netip.MustParsePrefix("93.184.216.34/32")}},
	}
	p.Answered("example.com", []net.IP{
		net.ParseIP("93.184.216.34"), net.ParseIP("93.184.216.35"),
	})
	if p.Allows("tcp", ap("93.184.216.34:443")) {
		t.Error("a refused address came back through a resolved domain")
	}
	if !p.Allows("tcp", ap("93.184.216.35:443")) {
		t.Error("the domain's other address should still be reachable")
	}
}

// A refused name does not resolve, with or without an allowed list, and
// subdomains go with it.
func TestDenyDomainStopsResolution(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "deny-domain tracker.example\n")
	p := load(t, dir)
	for name, want := range map[string]bool{
		"tracker.example":       false,
		"a.tracker.example":     false,
		"a.b.tracker.example":   false,
		"TRACKER.EXAMPLE":       false, // case is not a way around it
		"tracker.example.":      false, // nor is the root dot
		"nottracker.example":    true,  // a suffix is not a label boundary
		"tracker.example.co.uk": true,
		"example.com":           true,
	} {
		if got := p.Name(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// Both kinds of name line in one file: the allowed list narrows, the refused
// list then cuts into it.
func TestDenyDomainCutsIntoTheAllowedDomains(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "domain example.com\ndeny-domain ads.example.com\n")
	p := load(t, dir)
	for name, want := range map[string]bool{
		"example.com":       true,
		"api.example.com":   true,
		"ads.example.com":   false,
		"a.ads.example.com": false,
		"elsewhere.test":    false, // outside the allowed list
	} {
		if got := p.Name(name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

// A refused name beats Open too, and Answered must not record addresses for
// a name the policy refuses: that would be a way around the refusal.
func TestDenyDomainOutranksOpenAndIsNotRecorded(t *testing.T) {
	p := &Policy{Open: true, DenyDomains: []string{"tracker.example"}}
	if p.Name("tracker.example") {
		t.Error("AGENT_VM_UNSAFE_OPEN_NETWORK reopened a refused name")
	}
	q := &Policy{Domains: []string{"example.com"}, DenyDomains: []string{"ads.example.com"}}
	q.Answered("ads.example.com", []net.IP{net.ParseIP("203.0.113.9")})
	q.mu.Lock()
	recorded := len(q.resolved)
	q.mu.Unlock()
	if recorded != 0 {
		t.Errorf("a refused name had %d addresses recorded as reachable", recorded)
	}
}

// The gate is fail-closed, and a deny line must not become a way to open
// something: refusing is the only thing it can do.
func TestDenyNeverGrants(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "deny 1.1.1.1\ndeny-domain tracker.example\n")
	p := load(t, dir)
	// The defaults the policy refuses without any file stay refused.
	for _, dst := range []string{"127.0.0.1:5432", "192.168.1.1:80", "10.1.2.3:22", "169.254.169.254:80"} {
		if p.Allows("tcp", ap(dst)) {
			t.Errorf("%s became reachable because of a deny line", dst)
		}
	}
	// And a deny-only file does not turn into a name allowlist.
	if !p.Name("example.com") {
		t.Error("a deny-domain line narrowed the names to itself")
	}
}

// Addresses and names are separate questions. Refusing a name leaves its
// address reachable, which is exactly why both lines exist: a policy that
// means to rule a host out needs one of each.
func TestDenyDomainDoesNotRefuseTheAddress(t *testing.T) {
	p := &Policy{DenyDomains: []string{"one.one.one.one"}}
	if p.Name("one.one.one.one") {
		t.Fatal("the name should be refused")
	}
	if !p.Allows("tcp", ap("1.1.1.1:443")) {
		t.Error("a deny-domain line refused the address too, which it cannot know")
	}
	// Pairing the two is how the host is actually ruled out.
	q := &Policy{
		DenyDomains: []string{"one.one.one.one"},
		Deny:        []Rule{{Net: netip.MustParsePrefix("1.1.1.1/32")}},
	}
	if q.Name("one.one.one.one") || q.Allows("tcp", ap("1.1.1.1:443")) {
		t.Error("the pair should rule out both the name and the address")
	}
}

func write(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, dir string) *Policy {
	t.Helper()
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// The resolvers only get the policy's hooks when it decides on names. A
// policy that only refuses them counts: without the hooks its deny-domain
// lines would be read, accepted, and then never consulted.
func TestAPolicyThatOnlyRefusesNamesStillDecidesNames(t *testing.T) {
	for body, want := range map[string]bool{
		"":                              false,
		"allow 10.0.0.0/8\n":            false,
		"deny 10.0.0.0/8\n":             false,
		"domain example.com\n":          true,
		"deny-domain ads.example.com\n": true,
		"deny 1.1.1.1\ndeny-domain ads.example.com\n": true,
	} {
		dir := t.TempDir()
		write(t, dir, body)
		if got := load(t, dir).DecidesNames(); got != want {
			t.Errorf("%q: DecidesNames() = %v, want %v", body, got, want)
		}
	}
}

// Where the environment went is kept only when the policy file asks. The
// refusals are not gated: they are the gate's own evidence, they are few,
// and they are not a list of everywhere the environment has been.
func TestRecordingDestinationsIsOffUnlessAsked(t *testing.T) {
	for body, want := range map[string]bool{
		"":                      false,
		"allow 10.0.0.0/8\n":    false,
		"deny 10.1.2.3\n":       false,
		"record destinations\n": true,
		"allow 10.0.0.0/8\nrecord destinations\n": true,
	} {
		dir := t.TempDir()
		write(t, dir, body)
		if got := load(t, dir).RecordDestinations; got != want {
			t.Errorf("%q: RecordDestinations = %v, want %v", body, got, want)
		}
	}
}

// An unknown value after `record` is refused rather than read as one of the
// things it might have meant.
func TestRecordRefusesAnUnknownValue(t *testing.T) {
	for _, line := range []string{"record", "record everything", "record Destinations", "record destinations extra"} {
		dir := t.TempDir()
		write(t, dir, line+"\n")
		if _, err := Load(dir); err == nil {
			t.Errorf("%q was accepted", line)
		}
	}
}
