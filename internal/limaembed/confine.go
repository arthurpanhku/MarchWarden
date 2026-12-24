package limaembed

import (
	"net/netip"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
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
		// The gate's diagnostic service is not a destination on anyone's
		// network: the gate answers it in process, and only while a check is
		// running. The allowlist decides where the environment may go, so it
		// has no say over this address, and letting it decide here left the
		// browser check unable to load its own page: no direct environment
		// could ever pass its checks.
		if dst.String() == warden.DiagnosticAddress {
			return gate(network, dst)
		}
		// Ask the gate even when the allowlist has already refused. Both still
		// have to admit a destination, but the gate's refusal counters are the
		// evidence the environment's isolation check reads, and &&'s short
		// circuit left them at zero for exactly the host, management and
		// private addresses that check is about: it could never confirm them.
		admitted := gate(network, dst)
		return policy.Allows(network, dst) && admitted
	}
}
