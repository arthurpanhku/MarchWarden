package warden

import "github.com/arthurpanhku/Warden/internal/managedproxy"

func (c Config) RequireManagedProxy(profile string) error {
	_, err := managedproxy.Applied(profile, c.ProxyURL, c.ProxyRevision)
	return err
}
