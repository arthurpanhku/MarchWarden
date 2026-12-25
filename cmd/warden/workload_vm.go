//go:build !warden_cloud

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/arthurpanhku/Warden/internal/cli"
	"github.com/arthurpanhku/Warden/internal/guestprofile"
	"github.com/arthurpanhku/Warden/internal/limaembed"
	"github.com/arthurpanhku/Warden/internal/managedproxy"
	"github.com/arthurpanhku/Warden/internal/warden"
	"github.com/arthurpanhku/Warden/internal/workbench"
	"strings"
)

// The commands `warden <name>` passes to the inner CLI on a VM workload. A
// command reaches the user only if three places agree: the inner CLI runs it,
// wardencmd.IsCommand reads the word as a command at all, and this map lets
// it through. Registering two of the three leaves the command in the binary
// and in the help while the answer is that no such command exists — which is
// how `warden egress` shipped unreachable twice over.
// What the environment is built with. The base image can install several
// agents, and the inner CLI's own default set names them, but this line is
// what the app actually asks for: a name missing here is simply not in the
// guest, however ready the rest of the project is for it.
var guestAgents = []string{"node", "python", "firefox", "gh", "code-server", "claude", "codex"}

// The agents the host offers as commands of their own, each run inside the
// environment. Claude is not here: main.go hands it to the workbench before
// this point.
var guestAgentCommands = map[string]bool{"codex": true}

var hostVMCommands = map[string]bool{
	"setup": true, "run": true, "shell": true, "claude": true, "stop": true,
	"list": true, "doctor": true, "info": true, "name": true, "egress": true,
	"codex": true,
}

func verifyDriverAssets() error {
	return verifyVMAssets(os.MkdirTemp, func(dir string) error {
		_, err := limaembed.WriteShare(dir)
		return err
	})
}

func runVMCommand(path, state string, args, startArgs []string, cfg warden.Config, management, keepProxy bool) int {
	if limaembed.Run(args) {
		return 0
	}
	var err error
	// Every MarchWarden operation targets this profile's one persistent environment.
	var runVMDir string
	// `warden claude` reaches the environment through the workbench, which
	// knows which one is running. An agent routed straight at the inner CLI
	// instead asks it to pick a VM by this folder's name, and the one the app
	// started never matches: it is reported as a legacy VM to stop first.
	// `run` does reach it, so the agents go that way.
	if guestAgentCommands[args[0]] {
		args = append([]string{"run", args[0]}, args[1:]...)
	}
	switch args[0] {
	case "up", "login", "shell", "run", "claude", "stop", "doctor", "access", "name":
		directory := warden.EnvironmentDir(filepath.Dir(path))
		if err := os.MkdirAll(directory, 0700); err != nil {
			return fail(err)
		}
		if args[0] == "run" {
			runVMDir, err = runEnvironmentDir(directory)
			if err != nil {
				return fail(err)
			}
		} else if err := os.Chdir(directory); err != nil {
			return fail(err)
		}
	}
	if management {
		code := cli.Main(args, cli.Stdio())
		if code == 0 && args[0] == "stop" && !keepProxy {
			if err := managedproxy.Stop(filepath.Dir(path)); err != nil {
				return fail(err)
			}
		}
		return code
	}
	if err := checkWorkloadNetwork(path, state, cfg); err != nil {
		return fail(err)
	}
	if args[0] == "setup" {
		if cfg.GuestProfile == nil {
			loc, e := warden.GetStorageLocation(filepath.Dir(path))
			if e != nil {
				return fail(e)
			}
			if !loc.HasEnvironment {
				cfg.GuestProfile, e = guestprofile.Create(filepath.Dir(path), guestprofile.Options{})
				if e != nil {
					return fail(e)
				}
			}
		}
		if err = os.MkdirAll(state, 0700); err != nil {
			return fail(err)
		}
		if err = os.WriteFile(filepath.Join(state, "setup.sh"), []byte(cfg.SetupScript()), 0600); err != nil {
			return fail(err)
		}
		memory, cpus, resourceErr := warden.ConfiguredResourceLimits(path)
		if resourceErr != nil {
			return fail(resourceErr)
		}
		disk, diskErr := warden.ConfiguredDiskLimit(path)
		if diskErr != nil {
			return fail(diskErr)
		}
		args = append([]string{"setup", "--memory", fmt.Sprint(memory), "--cpus", fmt.Sprint(cpus), "--disk", fmt.Sprint(disk), "--preinstall=" + strings.Join(guestAgents, ",")}, requireWorkbenchTools(args[1:])...)
	}
	if args[0] == "up" {
		return startEnvironment(startArgs, cli.Stdio(), cli.Main, func() error {
			return workbench.StartGuestServices(context.Background(), path, os.Stdout, os.Stderr)
		})
	}
	if args[0] == "update-tools" {
		// Same boot as vm-start. The update writes through the project share;
		// an unmounted share would land those writes on the VM's own disk.
		// The user asked to change the environment, so remounting by restart
		// is part of that update. A normal update, with the share still
		// mounted, does not restart.
		probe, err := cli.StartArgs(nil)
		if err != nil {
			return fail(err)
		}
		if result := cli.Main(probe, cli.Stdio()); result != 0 {
			return result
		}
		if err := workbench.RunMaintenanceScript(context.Background(), path, warden.ToolsUpdateScriptFor(os.Getenv(warden.InstallTLS12Env) == "1"), os.Stdout, os.Stderr); err != nil {
			return fail(err)
		}
		return 0
	}
	if args[0] == "access" {
		args = []string{"run", "bash", "-c", `d="$HOME/.config/workbench"; test -d "$d" || d="$HOME/.config/warden"; printf 'Editor password: '; sed -n 's/^password: //p' "$d/code-server.yaml"; printf 'Browser password: '; cat "$d/browser-password"; printf '\n'`}
	}
	if !hostVMCommands[args[0]] {
		return fail(fmt.Errorf("unknown warden command %q; see warden help", args[0]))
	}
	if args[0] == "run" || args[0] == "shell" || args[0] == "claude" || args[0] == "codex" {
		warnClosedNetwork(path, os.Stderr)
	}
	return cli.MainInVMDir(args, cli.Stdio(), runVMDir)
}
