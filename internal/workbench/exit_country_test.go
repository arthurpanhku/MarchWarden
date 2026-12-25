package workbench

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/arthurpanhku/Warden/internal/warden"
)

// An observation that leaves the operator's declared range, or that cannot be
// read at all, revokes the grant. Which range is declared is configuration;
// what matters here is that a violation closes the gate and that stale country
// evidence does not survive the rejection.
func TestLocationObservationRevokesUnsafeExitAndIgnoresPreviousRoute(t *testing.T) {
	// A policy violation closes the gate too; that path is covered against a
	// bound country in TestMonitorLocationFailureSchedulesRecoveryButViolationDoesNot,
	// which can set the policy before the configuration is fingerprinted.
	for _, condition := range []string{"unknown", "previous route"} {
		t.Run(condition, func(t *testing.T) {
			s, gate := grantedToolUpdateServer(t)
			cfg, _ := loadConfig(s.configPath)
			loc := Location{IP: "8.8.8.8", CountryCode: "DE", CheckedAt: time.Now()}
			s.locations = map[string]Location{"8.8.8.8": {IP: "8.8.8.8", CountryCode: "US", CheckedAt: time.Now()}}
			var probeErr error
			switch condition {
			case "unknown":
				loc.CountryCode, probeErr = "", errors.New("location unavailable")
			case "previous route":
				cfg.ProxyRevision = "previous-route"
			}
			before := gate.Status()
			if err := s.finishLocationProbe(t.Context(), &before, cfg, loc, probeErr); err != nil {
				t.Fatal(err)
			}
			want := warden.GateClosed
			if condition == "previous route" {
				want = warden.GateOpen
			}
			if gate.Status().Mode != want {
				t.Fatalf("gate mode=%s want=%s", gate.Status().Mode, want)
			}
			if condition == "unknown" {
				if _, exists := s.locations["8.8.8.8"]; exists {
					t.Fatal("stale country evidence survived a new rejection")
				}
			}
		})
	}
}

// Static and unrestricted modes still need country evidence: they relax which
// exit is acceptable, never whether MarchWarden can confirm where the exit is.
func TestExitEvidenceCannotBeSkippedByStaticOrUnrestrictedMode(t *testing.T) {
	for _, policy := range []warden.ExitPolicy{{Mode: "static", IP: "8.8.8.8"}, {Mode: "dynamic", Scope: "any"}} {
		t.Run(policy.Mode, func(t *testing.T) {
			s := testServer(t)
			var calls atomic.Int32
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			defer proxy.Close()
			cfg := warden.DefaultConfig()
			cfg.ProxyURL, cfg.ExitPolicy = proxy.URL, policy
			if state, _ := s.checkExitPolicy(context.Background(), cfg, "8.8.8.8"); state != warden.CheckUnknown || calls.Load() == 0 {
				t.Fatal("unavailable country lookup did not block or bypassed proxy")
			}
			s.locations = map[string]Location{"8.8.8.8": {IP: "8.8.8.8", CountryCode: "ZZ", CheckedAt: time.Now()}}
			if state, _ := s.checkExitPolicy(context.Background(), cfg, "8.8.8.8"); state != warden.CheckUnknown {
				t.Fatal("placeholder country accepted as evidence")
			}
			s.locations["8.8.8.8"] = Location{IP: "8.8.8.8", CountryCode: "US", CheckedAt: time.Now()}
			if state, _ := s.checkExitPolicy(context.Background(), cfg, "8.8.8.8"); state != warden.CheckPassed {
				t.Fatal("verified exit rejected")
			}
		})
	}
}

func TestSettingsExitTimeoutKeepsGrantedNetwork(t *testing.T) {
	s, gate := grantedToolUpdateServer(t)
	s.setJobForTest(Job{})
	cfg, _ := loadConfig(s.configPath)
	before := gate.Status()
	err := errors.Join(warden.ErrExitProbeTimeout, context.DeadlineExceeded)
	if e := s.finishLocationProbe(t.Context(), &before, cfg, Location{}, err); e != nil {
		t.Fatal(e)
	}
	after := gate.Status()
	if after.Mode != warden.GateOpen || !after.Until.Equal(before.Until) || before.Epoch != after.Epoch {
		t.Fatal("sampling timeout revoked or renewed an existing grant")
	}
}

func TestLateSettingsProbeCannotRevokeNextGrant(t *testing.T) {
	s, g := grantedToolUpdateServer(t)
	cfg, _ := loadConfig(s.configPath)
	before, err := s.locationProbeGate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err = g.BeginCheck(); err != nil {
		t.Fatal(err)
	}
	grantTestGate(t, g)
	newer := g.Status()
	if err = s.finishLocationProbe(t.Context(), before, cfg, Location{IP: "8.8.8.8", CountryCode: "CN"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := g.Status(); got.Mode != warden.GateOpen || got.Epoch != newer.Epoch || !got.Until.Equal(newer.Until) {
		t.Fatal("old observation revoked newer grant")
	}
}
func TestUnclassifiedDeadlineCannotDeferSettingsFailure(t *testing.T) {
	s, g := grantedToolUpdateServer(t)
	cfg, _ := loadConfig(s.configPath)
	before := g.Status()
	if e := s.finishLocationProbe(t.Context(), &before, cfg, Location{}, context.DeadlineExceeded); e != nil {
		t.Fatal(e)
	}
	if g.Status().Mode != warden.GateClosed {
		t.Fatal("only classified sampling timeouts may keep an existing grant")
	}
}

func TestStaticAddressViolationPrecedesUnavailableLocation(t *testing.T) {
	s := testServer(t)
	cfg := warden.DefaultConfig()
	cfg.ExitPolicy = warden.ExitPolicy{Mode: "static", IP: "8.8.4.4"}
	if state, _ := s.checkExitPolicy(t.Context(), cfg, "8.8.8.8"); state != warden.CheckFailed {
		t.Fatal("different static address must be rejected before geolocation")
	}
}

func TestRenewalReadsCurrentConfigBeforeExtendingGrant(t *testing.T) {
	s, gate := grantedToolUpdateServer(t)
	before := gate.Status()
	cfg, err := loadConfig(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Timezone = "Europe/London"
	if cfg.Fingerprint() == before.Configuration {
		cfg.Timezone = "Europe/Paris"
	}
	if err = writePrivate(s.configPath, cfg); err != nil {
		t.Fatal(err)
	}
	client, err := s.gateClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Renew(t.Context(), before.Report.ID); err == nil || gate.Status().Mode != warden.GateClosed {
		t.Fatal("renewal outlived the persisted configuration", err)
	}
}
