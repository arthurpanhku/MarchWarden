package limaembed

import (
	"net/netip"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/containers/gvisor-tap-vsock/pkg/types"
)

// confineEgress decides what the guest may reach.
//
// With a proxy, the node is the only way out and decides what it will carry,
// so the gate's own admission is the whole answer. A direct environment has no
// node: it leaves on this machine's network, and the netguard allowlist is
// what keeps it off the host, off the local network, and — when the policy
// names domains — off everything else. Both answers are required, so neither a
// stale allowlist nor an open gate can let a connection through alone.
func confineEgress(direct bool, policy *netguard.Policy, gate types.Outbound) types.Outbound {
	if !direct || policy == nil {
		return gate
	}
	return func(network string, dst netip.AddrPort) bool {
		return policy.Allows(network, dst) && gate(network, dst)
	}
}
