package exitpolicy

import "testing"

// Evidence is what the gate needs before any policy can be judged: a public
// IPv4 exit whose country information belongs to that same address. MarchWarden no
// longer ships an address list, so no address is denied for being itself —
// only a configured policy denies.
func TestExitEvidenceAcceptsAnyCountryAndRejectsUnusableObservations(t *testing.T) {
	for _, country := range []string{"US", "CN", "HK", "DE", "br"} {
		if state, message := CheckExitEvidence("8.8.8.8", &Location{IP: "8.8.8.8", CountryCode: country}); state != Passed {
			t.Errorf("country %s rejected as evidence: %s (%s)", country, state, message)
		}
	}
	for _, tc := range []struct {
		name     string
		ip       string
		location *Location
	}{
		{"no observation", "8.8.8.8", nil},
		{"no country", "8.8.8.8", &Location{IP: "8.8.8.8"}},
		{"country belongs to another address", "8.8.8.8", &Location{IP: "1.1.1.1", CountryCode: "US"}},
		{"placeholder country", "8.8.8.8", &Location{IP: "8.8.8.8", CountryCode: "ZZ"}},
		{"unparsable country", "8.8.8.8", &Location{IP: "8.8.8.8", CountryCode: "??"}},
		{"private address", "192.168.1.1", &Location{IP: "192.168.1.1", CountryCode: "US"}},
		{"not an address", "not-an-address", &Location{CountryCode: "US"}},
		{"IPv6", "2001:db8::1", &Location{IP: "2001:db8::1", CountryCode: "US"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Unusable evidence is Unknown, never Failed: MarchWarden cannot
			// confirm the environment, so the gate stays closed.
			if state, _ := CheckExitEvidence(tc.ip, tc.location); state != Unknown {
				t.Fatalf("got %s, want unknown", state)
			}
		})
	}
}

func TestExitWithoutUsableEvidenceCannotBecomeInitialAnchor(t *testing.T) {
	for _, policy := range []Policy{{Mode: "static"}, {Mode: "dynamic", Scope: "country"}} {
		// BindMissing judges one observation against itself, so a country
		// that belongs to another address cannot arise here.
		for _, location := range []Location{
			{IP: "8.8.8.8"},
			{IP: "8.8.8.8", CountryCode: "ZZ"},
			{IP: "8.8.8.8", CountryCode: "??"},
			{IP: "192.168.1.1", CountryCode: "US"},
			{CountryCode: "US"},
		} {
			if got := policy.BindMissing(location); got != policy.Normalized() {
				t.Fatalf("exit without usable evidence became an anchor: %+v", got)
			}
		}
	}
}

func TestAllModesRequireMatchingCountryEvidence(t *testing.T) {
	for _, policy := range []Policy{{Mode: "static", IP: "8.8.8.8"}, {Mode: "dynamic", Scope: "any"}} {
		for _, tc := range []struct {
			name     string
			location *Location
			want     State
		}{
			{"missing", nil, Unknown},
			{"missing country", &Location{IP: "8.8.8.8"}, Unknown},
			{"wrong address", &Location{IP: "1.1.1.1", CountryCode: "US"}, Unknown},
			{"invalid country", &Location{IP: "8.8.8.8", CountryCode: "??"}, Unknown},
			{"United States", &Location{IP: "8.8.8.8", CountryCode: "US"}, Passed},
			{"China", &Location{IP: "8.8.8.8", CountryCode: "CN"}, Passed},
			{"Germany", &Location{IP: "8.8.8.8", CountryCode: "DE"}, Passed},
		} {
			t.Run(policy.Mode+"/"+tc.name, func(t *testing.T) {
				if got, message := policy.Evaluate("8.8.8.8", tc.location); got != tc.want {
					t.Fatalf("got %s (%s), want %s", got, message, tc.want)
				}
			})
		}
	}
}
