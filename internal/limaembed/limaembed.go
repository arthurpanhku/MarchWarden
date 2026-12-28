// Package limaembed runs what Lima's libraries expect of limactl: they start
// the current executable again for some commands (`hostagent`, from
// instance.Start), and look for the guest agent and the templates next to it.
package limaembed

import (
	"context"
	"github.com/containers/gvisor-tap-vsock/pkg/types"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"

	"github.com/docker/go-units"
	"github.com/lima-vm/lima/v2/pkg/debugutil"
	"github.com/lima-vm/lima/v2/pkg/driver"
	"github.com/lima-vm/lima/v2/pkg/driver/external/server"
	"github.com/lima-vm/lima/v2/pkg/envutil"
	"github.com/lima-vm/lima/v2/pkg/hostagent"
	"github.com/lima-vm/lima/v2/pkg/hostagent/dns"
	"github.com/lima-vm/lima/v2/pkg/limatype"
	"github.com/lima-vm/lima/v2/pkg/networks/usernet"
	"github.com/lima-vm/lima/v2/pkg/osutil"

	"github.com/arthurpanhku/Warden/internal/diagnostics"
	"github.com/arthurpanhku/Warden/internal/egresscontrol"
	"github.com/arthurpanhku/Warden/internal/egresslog"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/state"
	"github.com/arthurpanhku/Warden/internal/vmname"
	"github.com/arthurpanhku/Warden/internal/warden"
)

// Run runs args (os.Args[1:]) when they are a command Lima's libraries start
// this executable for, as limactl would, and reports whether they were. Such
// a command never returns: it exits.
func Run(args []string) bool {
	// Keep process exit outside the worker so its deferred record flushes and
	// diagnostic cleanup run before os.Exit.
	handled, err := runHostagent(args, newHostagentCommand)
	if !handled {
		return false
	}
	osutil.HandleExitError(err)
	if err != nil {
		os.Exit(1)
	}
	os.Exit(0)
	return true
}

func runHostagent(args []string, command func() *cobra.Command) (handled bool, runErr error) {
	var stopGateControl func()
	var stopJobWatch func()
	i := 0
	for i < len(args) && args[i] == "--debug" {
		i++
	}
	if i == len(args) || args[i] != "hostagent" {
		return false, nil
	}
	cleanup := func() {
		if stopGateControl != nil {
			stopGateControl()
			stopGateControl = nil
		}
		if stopJobWatch != nil {
			stopJobWatch()
			stopJobWatch = nil
		}
	}
	defer cleanup()
	var diagnosticStream *diagnostics.Stream
	if path := os.Getenv(warden.ConfigEnv); path != "" {
		hostagent.ManageResources = func(ctx context.Context, dir string, cfg *limatype.LimaYAML, balloon driver.MemoryBalloon, read func(context.Context, string) ([]byte, error)) func() {
			maximum, err := units.RAMInBytes(*cfg.Memory)
			if err != nil || *cfg.OS != limatype.LINUX {
				return func() {}
			}
			return warden.StartResourceManager(ctx, dir, *cfg.VMType, uint64(maximum), *cfg.CPUs, read, balloon.SetMemoryTarget)
		}
		store := diagnostics.New(filepath.Dir(path))
		diagnosticStream = hostagentDiagnostics(store, os.Stderr)
		diagnostics.SetDefault(store)
		logrus.SetOutput(diagnosticStream)
		defer diagnosticStream.Close()
	}
	defer func() {
		if runErr != nil {
			logrus.Error(runErr)
		}
	}()
	if runtime.GOOS == "windows" {
		windowsPath()
	}
	// Lima's own port forwarder, the one patched to never take a port a
	// program of the host serves; not the ssh one.
	os.Unsetenv("LIMA_SSH_PORT_FORWARDER")
	// What the guest may reach (netguard): every connection it opens is made
	// here, by the instance's netstack. An unreadable policy stops the VM
	// rather than leave it open.
	st, err := state.Default()
	if err != nil {
		return true, err
	}
	loadPolicy := netguard.Load
	if os.Getenv(warden.ConfigEnv) != "" {
		loadPolicy = netguard.LoadManaged
	}
	policy, err := loadPolicy(string(st))
	if err != nil {
		return true, err
	}
	// What the gate turned away, kept where the operator can read it. This
	// is not the diagnostic bundle: that one redacts addresses because it is
	// made to be shared, and a refusal without its destination is no
	// evidence at all.
	// Refusals are always kept: they are the gate's own evidence, and a gate
	// that cannot show what it stopped is only asserting. Where the
	// environment did go is a list of everywhere it has been, so it is kept
	// only when the policy file asks with `record destinations`.
	record := egresslog.New(string(st))
	defer func() {
		if err := record.Flush(); err != nil {
			diagnostics.Log("error", "security-record", "network decision flush failed")
		}
	}()
	policy.Observed = func(network, destination string, d netguard.Decision) error {
		err := egresscontrol.RecordDecision(record, policy, network, destination, d)
		if err != nil {
			diagnostics.Log("error", "security-record", "network decision write failed; admission refused")
		}
		return err
	}
	var monitorWrites func() bool
	usernet.Outbound = policy.Allows
	if policy.DecidesNames() {
		// Both resolvers the guest can reach: the gateway's, which every
		// query gets whatever the guest's iptables say, and the hostagent's.
		usernet.Names, usernet.Answered = policy.Name, policy.Answered
		dns.Names, dns.Answered = policy.Name, policy.Answered
	}
	if path := os.Getenv(warden.ConfigEnv); path != "" {
		stopJobWatch, err = warden.WatchJobStop(filepath.Dir(path), os.Getenv(warden.JobEnv), notifyHostagentStop)
		if err != nil {
			return true, err
		}
		cfg, err := warden.Load(path)
		if err != nil {
			return true, err
		}
		if err = cfg.RequireManagedProxy(filepath.Dir(path)); err != nil {
			return true, err
		}
		confine := func(gate types.Outbound) types.Outbound { return egresscontrol.Outbound(policy, gate) }
		name := args[len(args)-1]
		if name == vmname.Template+"-building" {
			// The base builder installs trusted tooling before any project is
			// mounted. Project VMs always start with the external gate closed.
			bootstrap, err := netguard.Load(string(st))
			if err != nil {
				return true, err
			}
			// Only missing mode uses legacy bootstrap internet access. An explicit
			// operator mode/rule set still applies during template provisioning.
			bootstrap.Open = false
			bootstrap.Observed = func(network, destination string, d netguard.Decision) error {
				return egresscontrol.RecordDecision(record, bootstrap, network, destination, d)
			}
			egress, err := warden.NewEgress(cfg)
			if err != nil {
				return true, err
			}
			usernet.Outbound, usernet.GuestDial = egresscontrol.Outbound(bootstrap, egress.Allows), egresscontrol.Dial(bootstrap, egress.Allows, egress.DialContext, record)
			exchange := egresscontrol.DNS(bootstrap, egress.ExchangeDNS, record)
			usernet.DNSExchange, dns.Exchange = exchange, exchange
		} else {
			gate, err := warden.NewEgressGate(cfg)
			if err != nil {
				return true, err
			}
			stopPolicyWatch := gate.WatchPolicy(policy)
			monitorWrites = func() bool { return gate.Status().MonitorWrites() }
			defer stopPolicyWatch()
			if stopGateControl, err = warden.StartGateControl(path, filepath.Join(string(st), "lima", name), gate); err != nil {
				return true, err
			}
			usernet.Outbound, usernet.GuestDial = confine(gate.Allows), egresscontrol.Dial(policy, gate.Allows, gate.DialContext, record)
			exchange := egresscontrol.DNS(policy, gate.ExchangeDNS, record, gate.AllowsDNS)
			usernet.DNSExchange, dns.Exchange = exchange, exchange
		}
		if err := cfg.RecordRunning(string(st), args[len(args)-1]); err != nil {
			return true, err
		}
	}
	// The user is asked before the VM changes a file their machine runs on
	// its own (guard): the shares' SFTP server runs here.
	fileGuard, guardRecord, err := installFileGuard(string(st), args[len(args)-1], policy.Mode)
	if err != nil {
		return true, err
	}
	fileGuard.MonitorNow = monitorWrites
	defer func() {
		if err := guardRecord.Flush(); err != nil {
			diagnostics.Log("error", "security-record", "file decision flush failed")
		}
	}()
	root := &cobra.Command{
		Use:           "agent-vm",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			if debug, _ := cmd.Flags().GetBool("debug"); debug {
				logrus.SetLevel(logrus.DebugLevel)
				debugutil.Debug = true
			}
		},
	}
	root.PersistentFlags().Bool("debug", false, "debug mode")
	root.AddCommand(command())
	root.SetArgs(args)
	root.SetOut(hostagentEventOutput(os.Stdout, args[len(args)-1]))
	if diagnosticStream != nil {
		root.SetErr(diagnosticStream)
	}

	err = root.Execute()
	cleanup()
	server.Disconnect()
	return true, err
}

// Managed hostagents log to the profile store. Forward the allocation failure
// to this instance's ha.stderr.log as well, where its startup caller reads it.
func hostagentDiagnostics(store *diagnostics.Store, stderr io.Writer) *diagnostics.Stream {
	return diagnostics.NewStream(store, "vm-hostagent", "warn", func(line string) {
		if strings.Contains(line, warden.QEMUGuestMemoryFailure) && strings.Contains(line, "qemu[stderr]") {
			_, _ = io.WriteString(stderr, `{"level":"error","msg":"qemu[stderr]: `+warden.QEMUGuestMemoryFailure+`"}`+"\n")
		}
	})
}

// windowsPath puts QEMU's usual folders on PATH, as limactl's main does.
func windowsPath() {
	if extras, ok := os.LookupEnv("_LIMA_WINDOWS_EXTRA_PATH"); ok && strings.TrimSpace(extras) != "" {
		_ = os.Setenv("PATH", strings.TrimSpace(extras)+string(filepath.ListSeparator)+os.Getenv("PATH"))
	}
	p := os.Getenv("PATH")
	if np := envutil.AppendDirsToPath(p, envutil.PlatformCommonToolDirs); np != p {
		_ = os.Setenv("PATH", np)
	}
}
