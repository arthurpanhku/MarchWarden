package main

import (
	"slices"
	"strings"
	"testing"
)

func TestClaudeArgumentRouting(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		named bool
	}{
		{[]string{"start"}, false},
		{[]string{"login"}, false},
		{[]string{"update", "--check"}, false},
		{[]string{"claude", "update"}, false},
		{[]string{"claude", "--", "login", ""}, false},
		{[]string{"claude", "stop", "abc"}, false},
		{[]string{"--debug", "hostagent", "--pidfile", "x"}, false},
		{[]string{"stop", "--keep-proxy", "base-building"}, false},
		{[]string{"agent", "call", "status"}, false},
		{[]string{"sarah", "-p", "stop", "--output-format", "json"}, true},
		{[]string{"工作", "mcp", "--help"}, true},
		{[]string{"sarah", "--", "-p", ""}, true},
		{[]string{"mcp", "--help"}, true}, // names are resolved by the authenticated controller
	} {
		got, named, err := wardenArgs(tc.args)
		if err != nil || named != tc.named || !slices.Equal(got, tc.args) {
			t.Errorf("%q -> %q, named=%v err=%v", tc.args, got, named, err)
		}
	}
}

func TestClaudeCloseOnDisconnectOption(t *testing.T) {
	for _, tc := range []struct {
		args, claude []string
		close        bool
	}{
		{nil, nil, false},
		{[]string{"-c"}, []string{"-c"}, false},
		{[]string{closeOnDisconnectFlag}, []string{}, true},
		{[]string{closeOnDisconnectFlag, "-r", "id", "--model", "sonnet"}, []string{"-r", "id", "--model", "sonnet"}, true},
		{[]string{closeOnDisconnectFlag, "--", "login", ""}, []string{"--", "login", ""}, true},
		// Only the first word is MarchWarden's. Later, and after "--", it is Claude's.
		{[]string{"-c", closeOnDisconnectFlag}, []string{"-c", closeOnDisconnectFlag}, false},
		{[]string{"--", closeOnDisconnectFlag}, []string{"--", closeOnDisconnectFlag}, false},
		{[]string{closeOnDisconnectFlag, closeOnDisconnectFlag}, []string{closeOnDisconnectFlag}, true},
		{[]string{closeOnDisconnectFlag + "=1"}, []string{closeOnDisconnectFlag + "=1"}, false},
	} {
		options, claude := claudeHostOptions(tc.args)
		if options.CloseOnDisconnect != tc.close || !slices.Equal(claude, tc.claude) {
			t.Errorf("%q -> %+v %q; want close=%v %q", tc.args, options, claude, tc.close, tc.claude)
		}
	}
	// The option names the claude command, so routing keeps it with its args.
	if got, named, err := wardenArgs([]string{"claude", closeOnDisconnectFlag, "-c"}); err != nil || named || len(got) != 3 {
		t.Fatalf("routing: %q %v %v", got, named, err)
	}
	if text, ok := subcommandHelp([]string{"claude", closeOnDisconnectFlag}); ok {
		t.Fatalf("option was answered as help: %q", text)
	}
	if !strings.Contains(help, closeOnDisconnectFlag) {
		t.Fatal("overview does not document the option")
	}
}

// A command reaches the user only if three places agree, and each of the
// three fails quietly in its own way: the inner CLI runs it, IsCommand reads
// the word as a command at all, and hostVMCommands passes it on. `warden
// egress` was registered in the inner CLI alone and answered "no such
// account"; adding IsCommand changed the answer to "unknown command". Both
// times the package's own tests were green. So check every layer, for the
// commands a user is told to type.
func TestDocumentedCommandsReachTheInnerCLI(t *testing.T) {
	for _, name := range []string{"egress", "codex", "shell", "run", "doctor"} {
		t.Run(name, func(t *testing.T) {
			args, named, err := wardenArgs([]string{name})
			if err != nil {
				t.Fatalf("wardenArgs: %v", err)
			}
			if named {
				t.Errorf("read as an account name instead of a command")
			}
			if len(args) == 0 || args[0] != name {
				t.Fatalf("args = %q", args)
			}
			if !hostVMCommands[name] {
				t.Errorf("not passed to the inner CLI, so it answers that the command is unknown")
			}
		})
	}
}

// An agent the app does not install is not in the guest, however ready the
// rest of the project is for it: the inner CLI's default set names Codex,
// OpenCode and Vibe, yet the environment was built with a line that asked
// only for Claude, so `warden codex` would have found nothing to run even
// once the three registration layers agreed.
func TestGuestIsBuiltWithTheAgentsTheHostOffers(t *testing.T) {
	for _, agent := range []string{"claude", "codex"} {
		if !hostVMCommands[agent] {
			t.Errorf("%s: the host does not pass it to the inner CLI", agent)
		}
		if !slices.Contains(guestAgents, agent) {
			t.Errorf("%s: the host offers the command but does not install it in the guest", agent)
		}
	}
}

// An agent command must land in the running environment, not ask the inner
// CLI to find a VM named after the current folder: the one the app started
// never matches that name, and the answer is to stop it as a legacy VM.
// `warden claude` avoids this by going through the workbench; the others go
// through `run`, which reaches the same environment.
func TestAgentCommandsAreRunInsideTheEnvironment(t *testing.T) {
	for agent := range guestAgentCommands {
		if agent == "claude" {
			t.Errorf("claude is handled before this point, in main.go")
		}
		if !hostVMCommands[agent] {
			t.Errorf("%s: not passed to the inner CLI at all", agent)
		}
		if !slices.Contains(guestAgents, agent) {
			t.Errorf("%s: offered as a command but not installed in the guest", agent)
		}
	}
	if !guestAgentCommands["codex"] {
		t.Error("codex is not routed into the environment, so it asks for a VM named after the folder")
	}
}
