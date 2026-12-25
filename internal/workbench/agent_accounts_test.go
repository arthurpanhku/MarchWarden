package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"al.essio.dev/pkg/shellescape"
)

// A stand-in for the guest helper: it records the arguments it was called
// with and replies with whatever the test wants it to.
type agentAccountStub struct {
	calls   [][]string
	replies map[string]string
	fail    map[string]bool
}

func (stub *agentAccountStub) install(s *Server) {
	s.agentAccounts.run = func(_ context.Context, arguments ...string) ([]byte, error) {
		stub.calls = append(stub.calls, arguments)
		key := strings.Join(arguments, " ")
		body, ok := stub.replies[key]
		if !ok {
			body = stub.replies[arguments[0]]
		}
		if stub.fail[key] || stub.fail[arguments[0]] {
			return []byte(body), errors.New("exit status 2")
		}
		return []byte(body), nil
	}
}

const agentAccountListing = `{"providers":[
	{"provider":"codex","label":"Codex","live":true,"live_saved":true,
	 "accounts":[{"id":"aa11","name":"工作","saved_at":17,"active":true}]},
	{"provider":"gemini","label":"Gemini","live":false,"live_saved":false,"accounts":[]}]}`

func agentAccountServer(t *testing.T, stub *agentAccountStub) *Server {
	t.Helper()
	s := testServer(t)
	if stub.replies == nil {
		stub.replies = map[string]string{}
	}
	if _, ok := stub.replies["all"]; !ok {
		stub.replies["all"] = agentAccountListing
	}
	stub.install(s)
	return s
}

func decodePanel(t *testing.T, body string) agentAccountPanel {
	t.Helper()
	var panel agentAccountPanel
	if err := json.Unmarshal([]byte(body), &panel); err != nil {
		t.Fatalf("decode panel: %v: %s", err, body)
	}
	return panel
}

func TestAgentAccountPanelListsEveryProviderInOneCall(t *testing.T) {
	stub := &agentAccountStub{}
	s := agentAccountServer(t, stub)
	w := request(s, "GET", "/api/agent-accounts", s.origin, "", true)
	if w.Code != 200 {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	panel := decodePanel(t, w.Body.String())
	if len(panel.Providers) != 2 {
		t.Fatalf("providers: %+v", panel.Providers)
	}
	codex := panel.Providers[0]
	if codex.Provider != "codex" || codex.Label != "Codex" || !codex.Live || !codex.LiveSaved {
		t.Fatalf("codex: %+v", codex)
	}
	if len(codex.Accounts) != 1 || codex.Accounts[0].Name != "工作" || !codex.Accounts[0].Active {
		t.Fatalf("codex accounts: %+v", codex.Accounts)
	}
	if gemini := panel.Providers[1]; gemini.Live || len(gemini.Accounts) != 0 {
		t.Fatalf("gemini: %+v", gemini)
	}
	if len(stub.calls) != 1 || stub.calls[0][0] != "all" {
		t.Fatalf("calls: %v", stub.calls)
	}
}

func TestAgentAccountActionsReachTheHelperAndReturnThePanel(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want []string
	}{
		{"save", `{"action":"save","provider":"codex","name":"工作"}`, []string{"save", "codex", "工作"}},
		{"save over an entry", `{"action":"save","provider":"codex","name":"工作","id":"aa11"}`, []string{"save", "codex", "工作", "aa11"}},
		{"use", `{"action":"use","provider":"codex","id":"aa11"}`, []string{"use", "codex", "aa11"}},
		{"rename", `{"action":"rename","provider":"gemini","id":"bb22","name":"个人"}`, []string{"rename", "gemini", "bb22", "个人"}},
		{"delete", `{"action":"delete","provider":"gemini","id":"bb22"}`, []string{"delete", "gemini", "bb22"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &agentAccountStub{replies: map[string]string{strings.Join(tc.want, " "): `{"provider":"codex"}`}}
			s := agentAccountServer(t, stub)
			w := request(s, "POST", "/api/agent-accounts", s.origin, tc.body, true)
			if w.Code != 200 {
				t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
			}
			if len(stub.calls) != 2 {
				t.Fatalf("expected the action and a fresh listing: %v", stub.calls)
			}
			if strings.Join(stub.calls[0], " ") != strings.Join(tc.want, " ") {
				t.Fatalf("arguments: %v, want %v", stub.calls[0], tc.want)
			}
			if stub.calls[1][0] != "all" {
				t.Fatalf("the reply must carry the refreshed panel: %v", stub.calls[1])
			}
			if len(decodePanel(t, w.Body.String()).Providers) != 2 {
				t.Fatalf("panel: %s", w.Body.String())
			}
		})
	}
}

func TestAgentAccountHelperCodesBecomeReadableMessages(t *testing.T) {
	for _, tc := range []struct{ code, want string }{
		{"no_live_sign_in", "请先在该 Agent 自己的应用或终端里登录"},
		{"unknown_account", "已不在列表中"},
		{"empty_account", "凭据文件已丢失"},
		{"long_name", "最多 40 个字符"},
		{"unknown_provider", "不支持这个 Agent"},
		{"surprising_code", "请刷新后重试"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			stub := &agentAccountStub{
				replies: map[string]string{"save codex 工作": `{"error":{"code":"` + tc.code + `","detail":""}}`},
				fail:    map[string]bool{"save codex 工作": true},
			}
			s := agentAccountServer(t, stub)
			w := request(s, "POST", "/api/agent-accounts", s.origin, `{"action":"save","provider":"codex","name":"工作"}`, true)
			if w.Code == 200 {
				t.Fatalf("%s should fail: %s", tc.code, w.Body.String())
			}
			if !strings.Contains(w.Body.String(), tc.want) {
				t.Fatalf("%s: %q does not mention %q", tc.code, w.Body.String(), tc.want)
			}
		})
	}
}

func TestAgentAccountUnreachableHelperReportsTheEnvironment(t *testing.T) {
	stub := &agentAccountStub{replies: map[string]string{"all": "bash: agent-account: No such file"}, fail: map[string]bool{"all": true}}
	s := agentAccountServer(t, stub)
	w := request(s, "GET", "/api/agent-accounts", s.origin, "", true)
	if w.Code == 200 {
		t.Fatalf("a missing helper must not read as an empty panel: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "请确认环境已启动") {
		t.Fatalf("message: %s", w.Body.String())
	}
}

func TestAgentAccountRejectsUnknownAction(t *testing.T) {
	stub := &agentAccountStub{}
	s := agentAccountServer(t, stub)
	w := request(s, "POST", "/api/agent-accounts", s.origin, `{"action":"drop","provider":"codex"}`, true)
	if w.Code != 400 {
		t.Fatalf("code: %d %s", w.Code, w.Body.String())
	}
	if len(stub.calls) != 0 {
		t.Fatalf("nothing should reach the helper: %v", stub.calls)
	}
}

func TestAgentAccountNeedsTheWorkbenchUnlocked(t *testing.T) {
	stub := &agentAccountStub{}
	s := agentAccountServer(t, stub)
	s.account.lock()
	if _, err := s.agentAccountPanel(context.Background()); err == nil {
		t.Fatal("a locked workbench must not reach the guest")
	}
	if len(stub.calls) != 0 {
		t.Fatalf("nothing should reach the helper: %v", stub.calls)
	}
}

func TestAgentAccountCommandQuotesItsArguments(t *testing.T) {
	name := "名称 'x'; rm -rf /"
	command := agentAccountCommand("rename", "codex", "aa11", name)
	if !strings.HasPrefix(command, "exec /usr/local/libexec/agent-account rename codex aa11 ") {
		t.Fatalf("command: %s", command)
	}
	if !strings.HasSuffix(command, shellescape.Quote(name)) {
		t.Fatalf("the name must reach the guest as one quoted word: %s", command)
	}
	if strings.HasSuffix(command, " "+name) {
		t.Fatalf("the name is passed unquoted, so the shell would read its semicolon: %s", command)
	}
}
