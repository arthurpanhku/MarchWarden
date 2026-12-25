package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"al.essio.dev/pkg/shellescape"

	"github.com/arthurpanhku/Warden/internal/diagnostics"
)

// Sign-ins of the agent CLIs other than Claude Code. Each CLI signs in by
// itself and keeps one credential file set; the guest helper copies a set
// aside under a name and copies a saved one back. Nothing here reads a
// credential, so no token passes through the workbench or its logs.
const agentAccountHelper = "/usr/local/libexec/agent-account"

const agentAccountTimeout = 15 * time.Second

// run is the seam the tests replace, so they need no environment.
type agentAccountManager struct {
	run func(context.Context, ...string) ([]byte, error)
}

type agentAccountEntry struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	SavedAt int64  `json:"saved_at"`
	Active  bool   `json:"active"`
}

type agentAccountProvider struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	// Live says the CLI is signed in now; LiveSaved says that sign-in is one
	// of the saved ones, so the panel can offer to save it when it is not.
	Live      bool                `json:"live"`
	LiveSaved bool                `json:"live_saved"`
	Accounts  []agentAccountEntry `json:"accounts"`
}

type agentAccountPanel struct {
	Providers []agentAccountProvider `json:"providers"`
}

type agentAccountReply struct {
	agentAccountProvider
	Providers []agentAccountProvider `json:"providers"`
	Error     *agentAccountFailure   `json:"error"`
}

type agentAccountFailure struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// The helper reports a stable code; the message a person reads is written
// here, where the interface catalogs can translate it.
var agentAccountMessages = map[string]string{
	"no_live_sign_in": "当前没有可保存的登录。请先在该 Agent 自己的应用或终端里登录，再回来保存。",
	"unknown_account": "这个登录已不在列表中，请刷新后重试。",
	"empty_account":   "这份登录的凭据文件已丢失，请重新登录后再保存一次。",
	"empty_name":      "请填写登录名称。",
	"invalid_name":    "登录名称不能包含控制字符。",
	"long_name":       "登录名称最多 40 个字符。",
	"io_error":        "无法读取或写入登录文件，请确认环境已启动。",
}

func agentAccountError(failure *agentAccountFailure) error {
	if message := agentAccountMessages[failure.Code]; message != "" {
		return errors.New(message)
	}
	if failure.Code == "unknown_provider" {
		return errors.New("不支持这个 Agent。")
	}
	diagnostics.Log("warn", "accounts", fmt.Sprintf("agent account helper reported %q (%q)", failure.Code, failure.Detail))
	return errors.New("无法完成这次操作，请刷新后重试。")
}

func agentAccountCommand(arguments ...string) string {
	quoted := make([]string, 0, len(arguments)+1)
	quoted = append(quoted, "exec "+agentAccountHelper)
	for _, argument := range arguments {
		quoted = append(quoted, shellescape.Quote(argument))
	}
	return strings.Join(quoted, " ")
}

func (s *Server) runAgentAccount(parent context.Context, arguments ...string) (agentAccountReply, error) {
	var reply agentAccountReply
	epoch, unlocked := s.account.access()
	if !unlocked {
		return reply, errClaudeAccessLost
	}
	ctx, cancel := context.WithTimeout(parent, agentAccountTimeout)
	stop := context.AfterFunc(epoch, cancel)
	defer func() { stop(); cancel() }()
	run := s.agentAccounts.run
	if run == nil {
		run = func(ctx context.Context, arguments ...string) ([]byte, error) {
			data, _, err := s.guestControlWithStderr(ctx, agentAccountCommand(arguments...))
			return data, err
		}
	}
	data, err := run(ctx, arguments...)
	if err != nil {
		// A helper that reports a code exits non-zero, so read the output
		// before treating the exit status as an environment failure.
		if decodeErr := json.Unmarshal(data, &reply); decodeErr == nil && reply.Error != nil {
			return reply, agentAccountError(reply.Error)
		}
		diagnostics.Log("warn", "accounts", fmt.Sprintf("agent account helper failed: command=%q err=%v", arguments, err))
		return reply, errors.New("无法读取 Agent 登录，请确认环境已启动并同步环境组件。")
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		diagnostics.Log("warn", "accounts", fmt.Sprintf("agent account helper decode failed: command=%q err=%v", arguments, err))
		return reply, errors.New("无法读取 Agent 登录，请确认环境已启动并同步环境组件。")
	}
	if reply.Error != nil {
		return reply, agentAccountError(reply.Error)
	}
	return reply, nil
}

func (s *Server) agentAccountPanel(ctx context.Context) (agentAccountPanel, error) {
	reply, err := s.runAgentAccount(ctx, "all")
	if err != nil {
		return agentAccountPanel{}, err
	}
	return agentAccountPanel{Providers: reply.Providers}, nil
}

func (s *Server) listAgentAccounts(w http.ResponseWriter, r *http.Request) {
	panel, err := s.agentAccountPanel(r.Context())
	if err != nil {
		requestError(w, err)
		return
	}
	jsonReply(w, panel)
}

type agentAccountInput struct {
	Action   string `json:"action"`
	Provider string `json:"provider"`
	ID       string `json:"id"`
	Name     string `json:"name"`
}

func (s *Server) mutateAgentAccounts(w http.ResponseWriter, r *http.Request) {
	var input agentAccountInput
	if !readJSON(w, r, &input) {
		return
	}
	var arguments []string
	switch input.Action {
	case "save":
		arguments = []string{"save", input.Provider, input.Name}
		if input.ID != "" {
			arguments = append(arguments, input.ID)
		}
	case "use":
		arguments = []string{"use", input.Provider, input.ID}
	case "rename":
		arguments = []string{"rename", input.Provider, input.ID, input.Name}
	case "delete":
		arguments = []string{"delete", input.Provider, input.ID}
	default:
		http.Error(w, "不支持的操作", http.StatusBadRequest)
		return
	}
	if _, err := s.runAgentAccount(r.Context(), arguments...); err != nil {
		requestError(w, err)
		return
	}
	panel, err := s.agentAccountPanel(r.Context())
	if err != nil {
		requestError(w, err)
		return
	}
	jsonReply(w, panel)
}
