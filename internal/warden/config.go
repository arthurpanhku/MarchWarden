// Package warden supplies the configuration and network boundary of Marchwarden.
package warden

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/arthurpanhku/Warden/internal/guestprofile"
	"github.com/arthurpanhku/Warden/internal/host"
)

const ConfigEnv = host.ConfigEnv

var ErrContainerOnly = errors.New("此云端服务仅支持容器环境。请使用完整版管理已有虚拟机。")

type Config struct {
	GuestProfile    *guestprofile.Profile `json:"-"`
	ProxyURL        string                `json:"proxy_url"`
	ProxyRevision   string                `json:"proxy_revision,omitempty"`
	DNSURL          string                `json:"dns_url"`
	Timezone        string                `json:"timezone"`
	Locale          string                `json:"locale"`
	BrowserLanguage string                `json:"browser_language"`
	ExitPolicy      ExitPolicy            `json:"exit_policy"`
	// EgressMode is how the environment reaches the internet. Empty and
	// "proxy" both mean every connection goes through ProxyURL, which is what
	// profiles written before this field expect. "direct" sends connections
	// out the machine's own network instead, confined by the netguard
	// allowlist: no third-party proxy is needed to run Marchwarden at all.
	EgressMode string `json:"egress_mode,omitempty"`
	// DNS holds backup and bootstrap resolvers from dns.json beside this file.
	DNS DNSOptions `json:"-"`
}

// DirectEgress reports whether this environment leaves the machine directly.
// An unset mode stays on the proxy so an existing profile keeps its behaviour
// and its configuration fingerprint.
func (c Config) DirectEgress() bool { return c.EgressMode == "direct" }

// DefaultConfig is the baseline every code path starts from. Its egress mode
// is unset, which means the proxy: that is what a profile written before the
// mode existed expects, so loading one never changes how it behaves.
func DefaultConfig() Config {
	return Config{ProxyURL: "socks5://127.0.0.1:17896", DNSURL: "https://1.1.1.1/dns-query", Timezone: "Etc/UTC", Locale: "en_US.UTF-8", BrowserLanguage: "en-US"}
}

// InitialConfig is what a brand-new profile is created with. It differs from
// DefaultConfig in one way: egress is direct, so a first run works without
// anyone having to supply a proxy node. Existing profiles are untouched —
// they keep whatever their own file says, and an absent mode is the proxy.
func InitialConfig() Config {
	c := DefaultConfig()
	c.EgressMode = "direct"
	return c
}

func Load(path string) (Config, error) {
	var c Config
	f, err := os.Open(path)
	if err != nil {
		return c, fmt.Errorf("cannot read warden configuration: %w", err)
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 64<<10))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil {
		return c, errors.New("invalid warden JSON configuration")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return c, errors.New("warden configuration must contain one JSON object")
	}
	c.ExitPolicy = c.ExitPolicy.Normalized()
	if err = c.Validate(); err != nil {
		return c, err
	}
	if c.DNS, err = loadDNSOptions(filepath.Dir(path)); err != nil {
		return c, err
	}
	c.GuestProfile, err = guestprofile.Load(filepath.Dir(path))
	return c, err
}

func (c Config) Validate() error {
	if c.EgressMode != "" && c.EgressMode != "proxy" && c.EgressMode != "direct" {
		return errors.New("egress mode must be proxy or direct")
	}
	if err := c.validateEgressEndpoint(); err != nil {
		return err
	}
	if _, err := validDoH(c.DNSURL); err != nil {
		return err
	}
	if err := c.DNS.Validate(); err != nil {
		return err
	}
	if c.Timezone == "" || c.Timezone == "Local" {
		return errors.New("timezone must be an explicit IANA name, e.g. Etc/UTC")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return errors.New("unknown warden timezone")
	}
	return c.validateRest()
}

// A direct environment has no proxy endpoint to check. ProxyURL may still hold
// the last configured value; it is simply unused until the mode changes back.
func (c Config) validateEgressEndpoint() error {
	if c.DirectEgress() {
		return nil
	}
	u, err := url.Parse(c.ProxyURL)
	if err != nil || u == nil {
		return errors.New("invalid proxy URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" && u.Scheme != "socks5h" {
		return errors.New("proxy must use http, https or socks5")
	}
	// The proxy endpoint itself must not require the host DNS resolver.
	if net.ParseIP(u.Hostname()) == nil {
		return errors.New("proxy endpoint must be a numeric IP address; DNS bootstrap is not allowed")
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil || p < 1 || p > 65535 {
		return errors.New("proxy requires a valid explicit port")
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("proxy URL must not contain a path, query or fragment")
	}
	return nil
}

func (c Config) validateRest() error {
	if !regexp.MustCompile(`^[A-Za-z]{2,3}_[A-Za-z]{2,3}\.UTF-8$`).MatchString(c.Locale) {
		return errors.New("locale must have the form en_US.UTF-8")
	}
	if !regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`).MatchString(c.BrowserLanguage) {
		return errors.New("invalid browser language tag")
	}
	return c.ExitPolicy.Validate()
}
