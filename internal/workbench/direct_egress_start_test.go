package workbench

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/arthurpanhku/Warden/internal/managedproxy"
	"github.com/arthurpanhku/Warden/internal/warden"
)

// directProfileServer is a profile with no proxy store at all, configured for
// direct egress: the state a first run reaches when nobody supplies a node.
func directProfileServer(t *testing.T) (*Server, warden.Config) {
	t.Helper()
	profile := settledTempDir(t)
	path := filepath.Join(profile, "config.json")
	c := warden.DefaultConfig()
	c.EgressMode = "direct"
	if err := writePrivate(path, c); err != nil {
		t.Fatal(err)
	}
	return &Server{profile: profile, configPath: path}, c
}

// Starting a direct environment must not demand the node it does not use. Two
// places on the start path called for an applied node unconditionally, and
// together they failed every first start of a direct profile: the egress
// preparation that precedes the boot, and the exit rule saved once the exit
// has been probed. The error reached the user as "启动环境失败 — 尚未选择代理节点",
// which is the very requirement direct egress exists to remove.
func TestDirectEgressStartsWithNoAppliedNode(t *testing.T) {
	t.Parallel()
	s, cfg := directProfileServer(t)

	// The profile really has no node, so the proxy path would refuse it.
	if _, err := managedproxy.Applied(s.profile, cfg.ProxyURL, cfg.ProxyRevision); !errors.Is(err, managedproxy.ErrNoNodeSelected) {
		t.Fatalf("the fixture is not a nodeless profile: %v", err)
	}

	prepared, err := s.prepareEnvironmentProxy(false)
	if err != nil {
		t.Fatalf("a direct environment could not prepare its egress: %v", err)
	}
	if !prepared.DirectEgress() {
		t.Fatalf("egress preparation returned a non-direct configuration: %+v", prepared)
	}

	// The exit rule is bound from the probed exit and saved. It is stored per
	// node on the proxy; a direct profile keeps it in config.json alone.
	bound := cfg
	bound.ExitPolicy = warden.ExitPolicy{Mode: "dynamic", Scope: "country", CountryCode: "US"}
	if err := s.saveExitPolicyConfig(bound); err != nil {
		t.Fatalf("a direct environment could not save its exit rule: %v", err)
	}
	saved, err := loadConfig(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.DirectEgress() {
		t.Fatalf("saving the exit rule lost the egress mode: %+v", saved)
	}
	if saved.ExitPolicy != bound.ExitPolicy {
		t.Fatalf("the exit rule was not persisted: got %+v, want %+v", saved.ExitPolicy, bound.ExitPolicy)
	}
}

// The proxy path is unchanged: without an applied node it still refuses, so
// nothing reaches the network behind a half-configured proxy.
func TestProxyEgressStillNeedsAnAppliedNodeToStart(t *testing.T) {
	t.Parallel()
	s, cfg := directProfileServer(t)
	cfg.EgressMode = ""
	if err := writePrivate(s.configPath, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := s.prepareEnvironmentProxy(false); !errors.Is(err, managedproxy.ErrNoNodeSelected) {
		t.Fatalf("proxy egress prepared without a node: %v", err)
	}
	if err := s.saveExitPolicyConfig(cfg); !errors.Is(err, managedproxy.ErrNoNodeSelected) {
		t.Fatalf("proxy egress saved an exit rule without a node: %v", err)
	}
}
