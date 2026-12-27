//go:build e2e

package securitydemo

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresscontrol"
	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/miekg/dns"
)

// TestProxyHTTPS uses a synthetic grant in an isolated gate but real proxied
// DNS and TLS. No environment authorization is read or issued.
func TestProxyHTTPS(t *testing.T) {
	endpoint := os.Getenv("WARDEN_TEST_PROXY_URL")
	if endpoint == "" {
		t.Skip("set WARDEN_TEST_PROXY_URL to a dedicated test proxy")
	}
	for _, mode := range []string{"monitor", "block"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "network"), []byte("mode "+mode+"\ndomain example.com\nrecord destinations\n"), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := netguard.LoadManaged(dir)
			if err != nil {
				t.Fatal(err)
			}
			cfg := warden.DefaultConfig()
			cfg.ProxyURL = endpoint
			g, err := warden.NewEgressGate(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer g.Close("test complete")
			if err := grantSynthetic(g); err != nil {
				t.Fatal(err)
			}
			log := egresslog.New(dir)
			defer func() {
				if err := log.Flush(); err != nil {
					t.Error(err)
				}
			}()
			p.Observed = func(n, dst string, d netguard.Decision) error {
				return egresscontrol.RecordDecision(log, p, n, dst, d)
			}
			upstream := 0
			exchange := egresscontrol.DNS(p, func(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
				upstream++
				return g.ExchangeDNS(ctx, q)
			}, log, g.AllowsDNS)
			dial := egresscontrol.Dial(p, g.Allows, g.DialContext, log)
			openTunnel := func(ctx context.Context, address string) net.Conn {
				t.Helper()
				c, err := dial(ctx, "tcp", address)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = c.Close() })
				secure := tls.Client(c, &tls.Config{ServerName: "example.com"})
				if err := secure.HandshakeContext(ctx); err != nil {
					t.Fatal(err)
				}
				return c
			}
			assertClosed := func(c net.Conn, address string) {
				t.Helper()
				if !errors.Is(c.SetDeadline(time.Time{}), net.ErrClosed) || g.Status().Mode != warden.GateClosed || g.AllowsDNS() {
					t.Fatal("gate did not revoke existing tunnel and DNS")
				}
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				if conn, err := dial(ctx, "tcp", address); conn != nil || !errors.Is(err, warden.ErrGateClosed) {
					t.Fatal("expected gate to reject new TCP connection")
				}
			}
			var active net.Conn
			var permitted string
			for _, host := range []string{"example.com", "example.org"} {
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				before := upstream
				r, err := exchange(ctx, new(dns.Msg).SetQuestion(dns.Fqdn(host), dns.TypeA))
				if err != nil {
					t.Fatal(err)
				}
				if host == "example.org" && mode == "block" {
					if r.Rcode != dns.RcodeNameError || upstream != before || !g.AllowsDNS() {
						t.Fatal("expected local rejection before proxy DNS")
					}
					t.Log(host, "denied before upstream DNS")
					continue
				}
				var address string
				for _, rr := range r.Answer {
					if a, ok := rr.(*dns.A); ok {
						address = net.JoinHostPort(a.A.String(), "443")
						break
					}
				}
				if address == "" || upstream != before+1 {
					t.Fatal("missing upstream A response", host)
				}
				tr := &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return dial(ctx, network, address)
				}}
				defer tr.CloseIdleConnections()
				req, err := http.NewRequestWithContext(ctx, "GET", "https://"+host+"/", nil)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := tr.RoundTrip(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != 200 {
					t.Fatalf("%s: %s", host, resp.Status)
				}
				t.Log(host, resp.Status)
				if host == "example.com" {
					active = openTunnel(ctx, address)
					permitted = address
				}
			}
			if err := active.SetDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			cfg.ProxyRevision = "changed"
			if err := g.SyncProxyRevision(cfg); err != nil {
				t.Fatal(err)
			}
			assertClosed(active, permitted)
			t.Log("proxy revision revoked tunnel and new admissions")
			if err := grantSynthetic(g); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), warden.GateLease+15*time.Second)
			defer cancel()
			tunnel := openTunnel(ctx, permitted)
			deadline := g.Status().Until
			// Check the local descriptor, not EOF, which can also come from an idle peer.
			if d := time.Until(deadline) - 2*time.Second; d > 0 {
				time.Sleep(d)
			}
			if err := tunnel.SetDeadline(time.Time{}); err != nil || !g.AllowsDNS() {
				t.Fatal("local tunnel or authorization closed before lease expiry")
			}
			time.Sleep(time.Until(deadline) + time.Second)
			assertClosed(tunnel, permitted)
			t.Log("lease expired, local socket closed and DNS/TCP denied")
		})
	}
}
