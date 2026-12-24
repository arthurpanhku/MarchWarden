package warden

import "github.com/arthurpanhku/Warden/internal/managedproxy"

// RequireManagedProxy reports whether the bundled core has a node applied for
// this configuration. A direct environment has no node to apply: it leaves the
// machine on its own network, confined by the netguard allowlist, so Marchwarden
// runs without anyone having to supply a proxy at all.
func (c Config) RequireManagedProxy(profile string) error {
	if c.DirectEgress() {
		return nil
	}
	_, err := managedproxy.Applied(profile, c.ProxyURL, c.ProxyRevision)
	return err
}
