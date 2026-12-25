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

// A subcommand lives in two places: the inner CLI dispatches it, and
// wardencmd.IsCommand decides that the word is a command at all. Registering
// only the first leaves the command in the binary and its usage line in the
// help, yet `warden egress` is read as an account name and answers that the
// account cannot be found. The inner registration and its tests all passed
// while the command was unreachable, so pin the reachable end here.
func TestDiagnosticCommandsAreNotReadAsAccountNames(t *testing.T) {
	for _, name := range []string{"egress"} {
		args, named, err := wardenArgs([]string{name})
		if err != nil {
			t.Errorf("warden %s: %v", name, err)
			continue
		}
		if named {
			t.Errorf("warden %s was read as an account name", name)
		}
		if len(args) == 0 || args[0] != name {
			t.Errorf("warden %s: got args %q", name, args)
		}
	}
}
