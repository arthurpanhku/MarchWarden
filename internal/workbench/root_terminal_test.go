package workbench

import (
	"os/exec"
	"strings"
	"testing"
)

// The root terminal is for looking at the environment itself: services,
// packages, logs. It is privileged inside the guest only, which is the
// sandbox, so it crosses no boundary the host relies on.
func TestRootTerminalRunsAsRootWithAWorkingTerminal(t *testing.T) {
	t.Parallel()
	script := terminalScript("/home/user/project", "root", "", "term-7")

	if !strings.HasPrefix(script, "cd /home/user/project && ") {
		t.Fatalf("the root terminal did not start in the workspace: %s", script)
	}
	if !strings.Contains(script, "exec sudo env ") {
		t.Fatalf("the root terminal did not become root: %s", script)
	}
	// The guest keeps sudo's default env_reset, which drops anything not in
	// env_keep. Inheriting these would leave a shell with no TERM, which
	// renders as a dumb terminal; they have to cross sudo explicitly.
	for _, variable := range []string{
		"TERM=xterm-256color", "COLORTERM=truecolor", "WORKBENCH_TERMINAL=1", "TERM_SESSION_ID=term-7",
	} {
		before, after, found := strings.Cut(script, variable)
		if !found {
			t.Fatalf("the root terminal lost %s: %s", variable, script)
		}
		if !strings.Contains(before, "sudo env ") || strings.Contains(after, "sudo env ") {
			t.Fatalf("%s is not passed through sudo: %s", variable, script)
		}
	}
	if !strings.HasSuffix(script, "bash -l") {
		t.Fatalf("the root terminal did not end in a login shell: %s", script)
	}
}

// An ordinary terminal stays unprivileged, and the two are told apart in the
// session list rather than looking alike.
func TestOrdinaryTerminalsStayUnprivileged(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"", "shell", "claude"} {
		script := terminalScript("/home/user/project", kind, "claude", "term-7")
		if strings.Contains(script, "sudo") {
			t.Fatalf("the %q terminal became privileged: %s", kind, script)
		}
	}
}

// A shell script is easy to get subtly wrong, so check the real one parses.
func TestRootTerminalScriptIsValidShell(t *testing.T) {
	t.Parallel()
	script := terminalScript("/home/user/a project", "root", "", "term-7")
	// -n parses without running: nothing here reaches a shell for execution.
	if out, err := exec.Command("bash", "-n", "-c", script).CombinedOutput(); err != nil {
		t.Fatalf("the root terminal script does not parse: %v: %s", err, out)
	}
	// A workspace with a space in it must not split into two arguments.
	if !strings.Contains(script, "'/home/user/a project'") {
		t.Fatalf("the workspace was not quoted: %s", script)
	}
}

// Only the kinds the workbench knows may start a terminal: an unknown kind
// must not fall through to some default shell.
func TestTerminalKindsAreChecked(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"", "shell", "root", "claude", "claude-login"} {
		if !validTerminalKind(kind) {
			t.Fatalf("the workbench stopped accepting its own terminal kind %q", kind)
		}
	}
	// Case and near-misses are not kinds: "root" is the only privileged one.
	for _, kind := range []string{"su", "ROOT", "Root", "root-shell", "root ", "sudo", "anything"} {
		if validTerminalKind(kind) {
			t.Fatalf("the workbench accepted the unknown terminal kind %q", kind)
		}
	}
}
