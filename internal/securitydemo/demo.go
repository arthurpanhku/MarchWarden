// Package securitydemo exercises real admission, proxy and SFTP paths using
// synthetic policy evidence and an echo-only loopback CONNECT proxy. It never
// loads the user's profile, signs in an Agent or forwards to a remote target.
package securitydemo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/arthurpanhku/Warden/internal/egresscontrol"
	"github.com/arthurpanhku/Warden/internal/egresslog"
	"github.com/arthurpanhku/Warden/internal/guard"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/lima-vm/sshocker/pkg/reversesshfs"
	"github.com/pkg/sftp"
)

type Case struct {
	ID     string `json:"id"`
	Mode   string `json:"mode"`
	Passed bool   `json:"passed"`
	Error  string `json:"error,omitempty"`
}

type Options struct{ LiveLeaseExpiry bool }

type Report struct {
	LiveLeaseExpiry   bool      `json:"live_lease_expiry"`
	Schema            string    `json:"schema"`
	Scope             string    `json:"scope"`
	SyntheticEvidence bool      `json:"synthetic_evidence"`
	Directory         string    `json:"directory"`
	StartedAt         time.Time `json:"started_at"`
	CompletedAt       time.Time `json:"completed_at"`
	Passed            bool      `json:"passed"`
	Cases             []Case    `json:"cases"`
	Error             string    `json:"error,omitempty"`
}

// Run creates a unique private directory beneath output, leaving existing
// artifacts untouched. A report is preserved on scenario failure as well.
func Run(ctx context.Context, output string) (Report, error) {
	return RunWithOptions(ctx, output, Options{})
}

func RunWithOptions(ctx context.Context, output string, options Options) (report Report, runErr error) {
	report = Report{LiveLeaseExpiry: options.LiveLeaseExpiry, Schema: "warden-security-demo/1", Scope: "local-protocol-demo", SyntheticEvidence: true, StartedAt: time.Now(), Cases: []Case{}}
	if err := os.MkdirAll(output, 0700); err != nil {
		return report, err
	}
	directory, err := os.MkdirTemp(output, "run-")
	if err != nil {
		return report, err
	}
	report.Directory, err = filepath.Abs(directory)
	if err != nil {
		return report, err
	}
	defer func() {
		report.CompletedAt = time.Now()
		report.Passed = runErr == nil
		if runErr != nil {
			report.Error = runErr.Error()
		}
		data, err := json.MarshalIndent(report, "", "  ")
		if err == nil {
			err = os.WriteFile(filepath.Join(report.Directory, "report.json"), append(data, '\n'), 0600)
		}
		runErr = errors.Join(runErr, err)
		if runErr != nil {
			report.Passed = false
		}
	}()
	for _, mode := range []netguard.Mode{netguard.Block, netguard.Monitor} {
		if err := runMode(ctx, report.Directory, mode, options, &report); err != nil {
			return report, err
		}
	}
	return report, nil
}

func check(report *Report, mode netguard.Mode, id string, ok bool) error {
	result := Case{ID: id, Mode: string(mode), Passed: ok}
	if !ok {
		result.Error = "scenario assertion failed"
	}
	report.Cases = append(report.Cases, result)
	if !ok {
		return fmt.Errorf("%s/%s: %s", mode, id, result.Error)
	}
	return nil
}

func runMode(ctx context.Context, root string, mode netguard.Mode, options Options, report *Report) (runErr error) {
	directory := filepath.Join(root, string(mode))
	if err := os.Mkdir(directory, 0700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "network"), []byte("mode "+string(mode)+"\nallow 1.1.1.1:443\nrecord destinations\n"), 0600); err != nil {
		return err
	}
	policy, err := netguard.LoadManaged(directory)
	if err != nil {
		return err
	}
	record := egresslog.New(directory)
	defer func() { runErr = errors.Join(runErr, record.Flush()) }()
	policy.Observed = func(network, destination string, d netguard.Decision) error {
		return egresscontrol.RecordDecision(record, policy, network, destination, d)
	}
	proxy, err := newEchoProxy()
	if err != nil {
		return err
	}
	defer proxy.Close()
	cfg := warden.DefaultConfig()
	cfg.ProxyURL = proxy.URL()
	gate, err := warden.NewEgressGate(cfg)
	if err != nil {
		return err
	}
	defer gate.Close("demo complete")
	admission := egresscontrol.Outbound(policy, gate.Allows)
	dial := egresscontrol.Dial(policy, gate.Allows, gate.DialContext, record)
	allowed := netip.MustParseAddrPort("1.1.1.1:443")
	unlisted := netip.MustParseAddrPort("9.9.9.9:443")
	if err := check(report, mode, "initially_closed", !admission("tcp", allowed) && proxy.hits.Load() == 0); err != nil {
		return err
	}
	if err := grantSynthetic(gate); err != nil {
		return err
	}
	if err := check(report, mode, "host_network_isolated", !admission("tcp", netip.MustParseAddrPort("127.0.0.1:80"))); err != nil {
		return err
	}
	if err := check(report, mode, "udp_isolated", !admission("udp", allowed)); err != nil {
		return err
	}
	if err := check(report, mode, "ipv6_isolated", !admission("tcp", netip.MustParseAddrPort("[2606:4700::1111]:443"))); err != nil {
		return err
	}
	if !admission("tcp", allowed) {
		return errors.New("allowlisted fixture was refused")
	}
	connection, err := dial(ctx, "tcp", allowed.String())
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := echo(connection); err != nil {
		return err
	}
	if err := check(report, mode, "allowlisted_proxy_transport", proxy.hits.Load() == 1); err != nil {
		return err
	}
	before := proxy.hits.Load()
	admitted := admission("tcp", unlisted)
	if err := check(report, mode, "destination_policy", admitted == (mode == netguard.Monitor)); err != nil {
		return err
	}
	if admitted {
		c, err := dial(ctx, "tcp", unlisted.String())
		if err != nil {
			return err
		}
		err = echo(c)
		_ = c.Close()
		if err != nil {
			return err
		}
	}
	expected := before
	if mode == netguard.Monitor {
		expected++
	}
	if err := check(report, mode, "blocked_destinations_do_not_dial", proxy.hits.Load() == expected); err != nil {
		return err
	}
	if err := exerciseFiles(directory, mode, report); err != nil {
		return err
	}
	changed := cfg
	changed.ProxyRevision = "synthetic-demo-revision"
	if err := gate.SyncProxyRevision(changed); err != nil {
		return err
	}
	if err := check(report, mode, "configuration_revokes_authorization", !admission("tcp", allowed) && closed(connection)); err != nil {
		return err
	}
	if options.LiveLeaseExpiry {
		if err := grantSynthetic(gate); err != nil {
			return err
		}
		c, err := dial(ctx, "tcp", allowed.String())
		if err != nil {
			return err
		}
		defer c.Close()
		if err := echo(c); err != nil {
			return err
		}
		if err := waitClosed(ctx, c, warden.GateLease+10*time.Second); err != nil {
			return err
		}
		if err := check(report, mode, "expiry_revokes_existing_and_new_connections", gate.Status().Mode == warden.GateClosed && !admission("tcp", allowed)); err != nil {
			return err
		}
	} else {
		if err := gate.BeginCheck(); err != nil {
			return err
		}
		expired := syntheticReport(gate)
		expired.CreatedAt = time.Now().Add(-warden.SafetyReportLifetime - time.Minute)
		validation := expired.Authorizes(expired.RunID, expired.Configuration, time.Now())
		if err := check(report, mode, "expired_evidence_rejected", errors.Is(validation, warden.ErrReportExpired) && gate.Grant(expired) != nil && !admission("tcp", allowed)); err != nil {
			return err
		}
	}
	if err := grantSynthetic(gate); err != nil {
		return err
	}
	proxy.Close()
	probeCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	c, err := dial(probeCtx, "tcp", allowed.String())
	if c != nil {
		_ = c.Close()
	}
	if err := check(report, mode, "proxy_failure_has_no_direct_fallback", err != nil && c == nil); err != nil {
		return err
	}
	return nil
}

// This is explicitly synthetic fixture evidence, not the actual 11-check
// environmental attestation. It is generated only for this private demo Gate.
func grantSynthetic(gate *warden.EgressGate) error {
	if err := gate.BeginCheck(); err != nil {
		return err
	}
	return gate.Grant(syntheticReport(gate))
}

func syntheticReport(gate *warden.EgressGate) warden.SafetyReport {
	state := gate.Status()
	now := time.Now()
	report := warden.SafetyReport{Policy: warden.SafetyPolicyVersion, ID: "synthetic-demo-evidence", RunID: state.RunID, CheckID: state.CheckID, Configuration: state.Configuration, CreatedAt: now}
	for _, id := range []string{"egress_policy", "egress_transport", "dns_transport", "guest_settings", "browser_settings", "filesystem_boundary", "management_boundary", "fail_closed", "udp_policy", "ipv6_policy", "network_posture"} {
		report.Checks = append(report.Checks, warden.SafetyCheck{ID: id, State: warden.CheckPassed, Critical: true, Evidence: "SYNTHETIC LOCAL DEMO FIXTURE; NOT AN ENVIRONMENT ATTESTATION", CheckedAt: now})
	}
	return report
}

func echo(c net.Conn) error {
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	defer c.SetDeadline(time.Time{})
	const payload = "synthetic-local-demo\n"
	if _, err := io.WriteString(c, payload); err != nil {
		return err
	}
	data := make([]byte, len(payload))
	if _, err := io.ReadFull(c, data); err != nil {
		return err
	}
	if string(data) != payload {
		return errors.New("fixture echo mismatch")
	}
	return nil
}
func closed(c net.Conn) bool {
	_ = c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	var b [1]byte
	_, err := c.Read(b[:])
	return err != nil && !isTimeout(err)
}
func isTimeout(err error) bool { var e net.Error; return errors.As(err, &e) && e.Timeout() }
func waitClosed(ctx context.Context, c net.Conn, timeout time.Duration) error {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetReadDeadline(time.Now().Add(timeout))
	var b [1]byte
	_, err := c.Read(b[:])
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil || isTimeout(err) {
		return errors.New("fixture connection survived authorization expiry")
	}
	return nil
}

func exerciseFiles(directory string, mode netguard.Mode, report *Report) (runErr error) {
	project := filepath.Join(directory, "project")
	if err := os.Mkdir(project, 0700); err != nil {
		return err
	}
	path := filepath.Join(project, ".envrc")
	if err := os.WriteFile(path, []byte("synthetic-original\n"), 0600); err != nil {
		return err
	}
	g, record, err := guard.LoadRecorded(directory, "security-demo", mode)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, record.Flush()) }()
	g.Ask = func(context.Context, string, string) (bool, bool) { return false, true }
	g.Tell = nil
	server, endpoint := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = reversesshfs.ServeConfinedGuarded(server, project, nil, false, nil, g.Allow)
		_ = server.Close()
	}()
	defer func() { _ = endpoint.Close(); _ = server.Close(); <-done }()
	client, err := sftp.NewClientPipe(endpoint, endpoint)
	if err != nil {
		return err
	}
	defer client.Close()
	f, err := client.OpenFile(path, os.O_WRONLY|os.O_TRUNC)
	if err == nil {
		_, err = f.Write([]byte("synthetic-changed\n"))
		err = errors.Join(err, f.Close())
	}
	content, readErr := os.ReadFile(path)
	if readErr != nil {
		return readErr
	}
	expected := mode == netguard.Monitor
	ok := (err == nil) == expected && (string(content) == "synthetic-changed\n") == expected
	return check(report, mode, "guarded_sftp_write", ok)
}

type echoProxy struct {
	listener    net.Listener
	server      *http.Server
	connections sync.Map
	hits        atomic.Int64
	once        sync.Once
	closing     atomic.Bool
}

func newEchoProxy() (*echoProxy, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &echoProxy{listener: listener}
	p.server = &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || (r.Host != "1.1.1.1:443" && r.Host != "9.9.9.9:443") {
			http.Error(w, "fixture targets only", 403)
			return
		}
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		p.connections.Store(c, struct{}{})
		if p.closing.Load() {
			_ = c.Close()
			p.connections.Delete(c)
			return
		}
		defer p.connections.Delete(c)
		defer c.Close()
		p.hits.Add(1)
		_, err = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if err != nil {
			return
		}
		if rw.Flush() != nil {
			return
		}
		// Echo to this same loopback stream. Never dial the CONNECT target.
		_, _ = io.Copy(c, rw)
	})}
	go func() { _ = p.server.Serve(listener) }()
	return p, nil
}
func (p *echoProxy) URL() string { return "http://" + p.listener.Addr().String() }
func (p *echoProxy) Close() {
	p.once.Do(func() {
		p.closing.Store(true)
		_ = p.server.Close()
		_ = p.listener.Close()
		p.connections.Range(func(key, value any) bool { _ = key.(net.Conn).Close(); return true })
	})
}
