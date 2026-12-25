package egresslog

import (
	"net/netip"
	"testing"

	"github.com/arthurpanhku/Warden/internal/netguard"
)

// The gate and the record meet here: a policy that refuses something must
// leave that refusal readable, with the rule that caused it.
func TestAPolicyRefusalReachesTheRecord(t *testing.T) {
	profile := t.TempDir()
	log := New(profile)
	policy := &netguard.Policy{
		Deny:        []netguard.Rule{{Net: netip.MustParsePrefix("10.1.2.3/32")}},
		DenyDomains: []string{"ads.example.com"},
		Refused:     log.Observe,
	}
	if policy.Allows("tcp", netip.MustParseAddrPort("10.1.2.3:22")) {
		t.Fatal("the denied address was allowed")
	}
	if policy.Allows("tcp", netip.MustParseAddrPort("192.168.1.5:80")) {
		t.Fatal("the private address was allowed")
	}
	if policy.Name("ads.example.com") {
		t.Fatal("the denied name resolved")
	}
	got, err := log.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want three refusals on record, got %d: %+v", len(got), got)
	}
	want := map[string]string{
		"10.1.2.3:22":     "deny 10.1.2.3/32",
		"192.168.1.5:80":  "host or private network",
		"ads.example.com": "deny-domain ads.example.com",
	}
	for _, entry := range got {
		if rule, ok := want[entry.Destination]; !ok || entry.Rule != rule {
			t.Fatalf("unexpected record: %+v", entry)
		}
	}
}
