package egresscontrol

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"

	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/containers/gvisor-tap-vsock/pkg/types"
	mdns "github.com/miekg/dns"
)

// Both exit transports use the same local policy and lease gate. The fixed
// in-process diagnostic service is the only exception to destination policy.
func Outbound(policy *netguard.Policy, gate types.Outbound) types.Outbound {
	return func(network string, dst netip.AddrPort) bool {
		if policy == nil || gate == nil {
			return false
		}
		if dst.String() == warden.DiagnosticAddress {
			return gate(network, dst)
		}
		// Always consult the gate: its isolation counters are check evidence.
		admitted := gate(network, dst)
		d := policy.Evaluate(network, dst)
		if !admitted {
			d = netguard.Decision{Rule: "egress gate closed or isolated destination"}
		}
		return policy.RecordDecision(network, dst.String(), d) == nil && d.Allowed
	}
}

func RecordDecision(log *egresslog.Log, policy *netguard.Policy, network, destination string, d netguard.Decision) error {
	outcome := "blocked"
	if d.Allowed {
		outcome = "allowed"
	}
	if d.WouldBlock {
		outcome = "would_block"
	}
	if d.Allowed && !d.WouldBlock && !policy.RecordDestinations {
		return nil
	}
	return log.Record(egresslog.Entry{Network: network, Destination: destination, Rule: d.Rule,
		Allowed: d.Allowed, PolicyViolation: d.WouldBlock, Stage: "admission", Outcome: outcome, Mode: string(policy.CurrentMode())})
}

// Recheck immediately before dialing as well as at netstack admission. A
// successful dial is a connected transport, not proof of application traffic.
func Dial(policy *netguard.Policy, gate types.Outbound, dial types.DialContext, log *egresslog.Log) types.DialContext {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		dst, err := netip.ParseAddrPort(address)
		if err != nil || network != "tcp" && network != "tcp4" && network != "tcp6" {
			return nil, warden.ErrGateClosed
		}
		if policy == nil || gate == nil || dial == nil {
			return nil, warden.ErrGateClosed
		}
		if address == warden.DiagnosticAddress {
			return dial(ctx, network, address)
		}
		d := policy.Evaluate("tcp", dst)
		if !gate("tcp", dst) {
			d = netguard.Decision{Rule: "egress gate closed or isolated destination"}
		}
		if !d.Allowed {
			_ = policy.RecordDecision("tcp", address, d)
			return nil, warden.ErrGateClosed
		}
		c, err := dial(ctx, network, address)
		if err == nil && c == nil {
			err = errors.New("egress transport returned no connection")
		}
		outcome := "connected"
		if err != nil {
			if c != nil {
				_ = c.Close()
				c = nil
			}
			outcome = "failed"
		}
		if log != nil && (err != nil || policy.RecordDestinations || d.WouldBlock) {
			recordErr := log.Record(egresslog.Entry{Network: "tcp", Destination: address,
				Rule: "transport", Allowed: err == nil, PolicyViolation: d.WouldBlock, Stage: "connect", Outcome: outcome, Mode: string(policy.CurrentMode())})
			if recordErr != nil {
				if c != nil {
					_ = c.Close()
				}
				return nil, errors.Join(err, recordErr)
			}
		}
		return c, err
	}
}

type dnsExchange func(context.Context, *mdns.Msg) (*mdns.Msg, error)

// Custom resolver exchanges bypass Lima's Names/Answered hooks. Apply policy
// here, before either direct or proxied upstream resolution, then register only
// the A answers belonging to the requested name and its CNAME chain.
func DNS(policy *netguard.Policy, exchange dnsExchange, log *egresslog.Log, permits ...func() bool) dnsExchange {
	return func(ctx context.Context, q *mdns.Msg) (*mdns.Msg, error) {
		if policy == nil || exchange == nil || q == nil {
			return nil, warden.ErrGateClosed
		}
		if len(q.Question) != 1 {
			return new(mdns.Msg).SetRcode(q, mdns.RcodeFormatError), nil
		}
		question := q.Question[0]
		if _, valid := mdns.IsDomainName(question.Name); !valid || question.Qclass != mdns.ClassINET {
			return new(mdns.Msg).SetRcode(q, mdns.RcodeFormatError), nil
		}
		name := strings.TrimSuffix(question.Name, ".")
		if len(permits) > 0 && !permits[0]() {
			_ = policy.RecordDecision("dns", name, netguard.Decision{Rule: "egress gate closed"})
			return nil, warden.ErrGateClosed
		}
		d := policy.NameDecision(name)
		if !d.Allowed {
			if err := policy.RecordDecision("dns", name, d); err != nil {
				return nil, err
			}
			return new(mdns.Msg).SetRcode(q, mdns.RcodeNameError), nil
		}
		reply, err := exchange(ctx, q)
		if err == nil && reply == nil {
			err = errors.New("DNS transport returned no reply")
		}
		succeeded := err == nil && reply.Rcode == mdns.RcodeSuccess && !reply.Truncated
		if succeeded {
			if err := policy.RecordDecision("dns", name, d); err != nil {
				return nil, err
			}
		}
		if log != nil && (!succeeded || policy.RecordDestinations || d.WouldBlock) {
			outcome := "resolved"
			if !succeeded {
				outcome = "failed"
			}
			if recordErr := log.Record(egresslog.Entry{Network: "dns", Destination: name, Rule: "DNS transport",
				Allowed: succeeded, PolicyViolation: d.WouldBlock, Stage: "dns_result", Outcome: outcome, Mode: string(policy.CurrentMode())}); recordErr != nil {
				return nil, errors.Join(err, recordErr)
			}
		}
		if succeeded && question.Qtype == mdns.TypeA {
			names := map[string]bool{strings.ToLower(mdns.Fqdn(question.Name)): true}
			for range len(reply.Answer) {
				for _, rr := range reply.Answer {
					if c, ok := rr.(*mdns.CNAME); ok && c.Hdr.Class == mdns.ClassINET && names[strings.ToLower(c.Hdr.Name)] {
						names[strings.ToLower(c.Target)] = true
					}
				}
			}
			var ips []net.IP
			for _, rr := range reply.Answer {
				if a, ok := rr.(*mdns.A); ok && a.Hdr.Class == mdns.ClassINET && names[strings.ToLower(a.Hdr.Name)] {
					ips = append(ips, a.A)
				}
			}
			policy.Answered(name, ips)
		}
		return reply, err
	}
}
