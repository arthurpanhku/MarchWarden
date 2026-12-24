package workbench

import (
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/arthurpanhku/Warden/internal/managedproxy"
)

// config.json owns the active policy; the node manager stores inactive policies
// for restoration on selection. Always snapshot the latest active settings.
func selectProxyExitPolicy(next *managedproxy.Store, previous managedproxy.Store, active warden.ExitPolicy, explicit bool) warden.ExitPolicy {
	policies := make(map[string]warden.ExitPolicy, len(next.ExitPolicies)+1)
	for id, policy := range next.ExitPolicies {
		policies[id] = policy
	}
	next.ExitPolicies = policies
	_, owned := previous.ExitPolicies[previous.Selected]
	if owned {
		policies[previous.Selected] = active
	}
	if !explicit {
		return active
	}
	if previous.Selected == next.Selected && owned {
		return active
	}
	policy, exists := policies[next.Selected]
	if !exists {
		// Legacy global anchors cannot be assigned to a node whose identity was
		// never recorded. Keep the selected mode and scope for its first binding.
		policy = warden.ExitPolicy{Mode: active.Mode, Scope: active.Scope}.Normalized()
	}
	policies[next.Selected] = policy
	return policy
}

// Save a user-confirmed or first-use binding with the applied final exit. If the
// node store cannot be saved, restore the active configuration as well.
func (s *Server) saveExitPolicyConfig(cfg warden.Config) error {
	old, err := loadConfig(s.configPath)
	if err != nil {
		return err
	}
	// A direct environment has no node, so there is no per-node policy for the
	// binding to anchor to: config.json alone owns it. Demanding an applied
	// node here failed the first start of every direct environment, right
	// after its exit had been probed successfully.
	if cfg.DirectEgress() {
		return writePrivate(s.configPath, cfg)
	}
	p, err := managedproxy.Applied(s.profile, cfg.ProxyURL, cfg.ProxyRevision)
	if err != nil {
		return err
	}
	if p.ExitPolicies == nil {
		p.ExitPolicies = map[string]warden.ExitPolicy{}
	}
	p.ExitPolicies[p.Selected] = cfg.ExitPolicy
	if err := writePrivate(s.configPath, cfg); err != nil {
		return err
	}
	if err := p.Save(s.profile); err != nil {
		_ = writePrivate(s.configPath, old)
		return err
	}
	return nil
}
