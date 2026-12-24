package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var errNoClaudeAllocation = errors.New("暂无可分配的 Claude 账号。请在账号面板检查登录、参与状态和额度重置时间")
var errClaudeNeedsLogin = errors.New("所选 Claude 账号需要重新登录")

// A profile ID selects a guest CLI configuration directory. Only public status
// fields enter this registry; the official CLI owns authentication in the VM.
type claudeAccount struct {
	Rebind *claudeRebindHistory `json:"rebind,omitempty"`

	BrowserInstanceID string `json:"browser_instance_id,omitempty"`
	BrowserRemoved    bool   `json:"browser_removed,omitempty"`
	BrowserLabel      string `json:"browser_label,omitempty"`
	ArchivedCode      bool   `json:"archived_code,omitempty"`
	BrowserProfile    bool   `json:"browser_profile,omitempty"`
	DesktopRemoved    bool   `json:"desktop_removed,omitempty"`
	DesktopInstanceID string `json:"desktop_instance_id,omitempty"`
	DesktopStatus     string `json:"desktop_status,omitempty"`
	CodeUnlinked      bool   `json:"code_unlinked,omitempty"`
	// Legacy route settings are preserved on disk only. All clients inherit the environment network.
	ProxyNodeID             string       `json:"proxy_node_id,omitempty"`
	DesktopDedicatedNetwork bool         `json:"desktop_dedicated_network,omitempty"`
	Number                  uint32       `json:"number"`
	ID                      string       `json:"id"`
	Name                    string       `json:"name"`
	Label                   string       `json:"label"`
	Source                  string       `json:"source"`
	ProfileID               string       `json:"profile_id,omitempty"`
	Enabled                 bool         `json:"enabled"`
	Status                  string       `json:"status"`
	Email                   string       `json:"email,omitempty"`
	Organization            string       `json:"organization,omitempty"`
	Plan                    string       `json:"plan,omitempty"`
	UsageChecking           bool         `json:"usage_checking,omitempty"`
}



type claudeGuestSnapshot struct {
	UsageStatus    string       `json:"usage_status,omitempty"`
	UsageCheckedAt int64        `json:"usage_checked_at,omitempty"`
	LoggedIn       bool         `json:"logged_in"`
	Email          string       `json:"email"`
	Organization   string       `json:"organization"`
	Plan           string       `json:"plan"`
}

// The user explicitly restored this separate display for paired phones.
type restoredDefaultDesktop struct {
	AccountID string `json:"account_id,omitempty"`
}

type claudeAccountList struct {
	DefaultAccount        string                  `json:"default_account"`
	DefaultFromLogin      bool                    `json:"default_from_login,omitempty"`
	UnboundBrowser        string                  `json:"unbound_browser,omitempty"`
	RestoredDefault       *restoredDefaultDesktop `json:"restored_default,omitempty"`
	DefaultDesktopRemoved bool                    `json:"default_desktop_removed,omitempty"`
	PendingDesktop        string                  `json:"pending_desktop,omitempty"`
	DesktopRedirects      map[string]string       `json:"desktop_redirects,omitempty"`
	DesktopLabels         map[string]string       `json:"desktop_labels,omitempty"`
	DismissedDefaults     []string                `json:"dismissed_defaults,omitempty"`
	PendingProxyNode      string                  `json:"pending_proxy_node,omitempty"`
	LastNumber            uint32                  `json:"last_number,omitempty"`
	Accounts              []claudeAccount         `json:"accounts"`
	PendingLogin          string                  `json:"pending_login,omitempty"`
}




type claudeAccountManager struct {
	defaultGate     chan struct{}
	loginNotice     string
	loginAccount    string
	replacement     *claudeReplacement
	recoveredDraft  string
	recoveredOwner  string
	defaultChecked  time.Time
	defaultReading  claudeGuestSnapshot
	defaultError    error
	probe           func(context.Context, string) (claudeGuestSnapshot, error)
	rebindLogin     func(context.Context, string, string) (claudeGuestSnapshot, error)
	recoverLogin    func(context.Context, string, string, string) (claudeGuestSnapshot, error)
	discardProfile  func(context.Context, string) error
	mu              sync.Mutex
	lastPick        string
	recent          map[string]claudeProjectPick
	refreshing      map[string]*claudeRefresh
	attempted       map[string]time.Time
	noticeProbe     func(context.Context, []string) (map[string][]claudeAccountNotice, error)
	notices         map[string][]claudeAccountNotice
	noticesKey      string
	noticesAt       time.Time
	noticesFetching bool
}

type claudeRefresh struct {
	done chan struct{}
	err  error
}

const claudeQuotaFresh = 15 * time.Minute

func validClaudeID(id string) bool {
	_, err := hex.DecodeString(id)
	return len(id) == 24 && err == nil && strings.ToLower(id) == id
}

func validClaudeSubject(subject string) bool {
	return len(subject) == 64 && strings.Trim(subject, "0123456789abcdef") == ""
}

func (list *claudeAccountList) dismissDefault(subject string) {
	if !validClaudeSubject(subject) || slices.Contains(list.DismissedDefaults, subject) {
		return
	}
	list.DismissedDefaults = append(list.DismissedDefaults, subject)
}

func (list *claudeAccountList) undismissDefault(subject string) {
	if subject == "" || len(list.DismissedDefaults) == 0 {
		return
	}
	list.DismissedDefaults = slices.DeleteFunc(list.DismissedDefaults, func(item string) bool { return item == subject })
}

func (s *Server) loadClaudeAccounts() (claudeAccountList, error) {
	list := claudeAccountList{Accounts: []claudeAccount{}}
	data, err := os.ReadFile(filepath.Join(s.profile, "claude-accounts.json"))
	if os.IsNotExist(err) {
		return list, nil
	}
	// Distinguish an old registry from a new, intentionally empty default
	// after removal of the last account. Never re-import a stale host pin.
	stored := struct {
		*claudeAccountList
		Choice *string `json:"default_account"`
	}{claudeAccountList: &list}
	if err != nil || json.Unmarshal(data, &stored) != nil || list.Accounts == nil {
		return list, errors.New("Claude 账号文件无法读取，请检查配置目录或恢复备份")
	}
	ids := make(map[string]bool)
	profiles := make(map[string]bool)
	for i := range list.Accounts {
		a := &list.Accounts[i]
		if a.Source == "" {
			a.Source = "managed"
		}
		if !validClaudeID(a.ID) || ids[a.ID] || a.Source != "managed" && a.Source != "default" || a.Source == "default" && (a.Email == "" || a.ProfileID != "") || a.ProfileID != "" && !validClaudeID(a.ProfileID) {
			return list, errors.New("Claude 账号文件含无效或重复的记录，请从备份恢复")
		}
		// Existing browsers live in their numbered Desktop's HOME.
		if a.BrowserProfile && a.BrowserInstanceID == "" {
			a.BrowserInstanceID = a.DesktopInstanceID
		}
		if a.BrowserRemoved && !a.BrowserProfile ||
			a.BrowserLabel != "" && !validClaudeLabel(a.BrowserLabel) ||
			a.BrowserProfile != (a.BrowserInstanceID != "") ||
			a.BrowserProfile && (!validClaudeID(a.BrowserInstanceID) ||
				validClaudeID(a.DesktopInstanceID) && a.DesktopInstanceID != a.BrowserInstanceID) {
			return list, errors.New("浏览器配置无效，请从备份恢复")
		}
		// Older quota probes could mark a Desktop-only identity as changed.
		// Keep any historical readings, but discard the unbound probe status.
		if a.CodeUnlinked {
			a.Status = "signed_out"
		}
		ids[a.ID] = true
		if a.Source == "managed" {
			if profiles[a.guestID()] {
				return list, errors.New("多个账号引用了同一个独立登录目录，请从备份恢复")
			}
			profiles[a.guestID()] = true
		}
	}
	if list.PendingLogin != "" && (!validClaudeID(list.PendingLogin) || ids[list.PendingLogin] || profiles[list.PendingLogin]) {
		return list, errors.New("Claude 登录记录损坏，请恢复备份")
	}
	for _, subject := range list.DismissedDefaults {
		if !validClaudeSubject(subject) {
			return list, errors.New("Claude 账号文件含无效的已移除记录，请从备份恢复")
		}
	}
	if err := list.validateDesktopBindings(); err != nil {
		return list, err
	}
	// Older registries could discover the first identity before opening its browser.
	list.claimFirstBrowser()
	// Assign legacy records in their saved order before a caller can reorder them.
	if err = list.prepareCLIAccounts(); err != nil {
		return list, err
	}
	if stored.Choice == nil {
		if list.DefaultAccount, err = s.legacyCLIChoice(); err != nil {
			return list, err
		}
	} else {
		list.DefaultAccount = *stored.Choice
	}
	if list.DefaultAccount != "" && list.DefaultAccount != "auto" && !validClaudeID(list.DefaultAccount) {
		return list, errors.New("默认账号设置无效")
	}
	list.chooseFirstLogin()
	return list, nil
}

func (list *claudeAccountList) assignNumbers() error {
	seen := make(map[uint32]bool, len(list.Accounts))
	for _, account := range list.Accounts {
		if account.Number == 0 {
			continue
		}
		if seen[account.Number] {
			return errors.New("Claude 账号编号重复，请检查配置文件")
		}
		seen[account.Number] = true
		list.LastNumber = max(list.LastNumber, account.Number)
	}
	for i := range list.Accounts {
		if list.Accounts[i].Number == 0 {
			if list.LastNumber == math.MaxUint32 {
				return errors.New("Claude 账号编号已用尽")
			}
			list.LastNumber++
			list.Accounts[i].Number = list.LastNumber
		}
	}
	return nil
}

func (s *Server) saveClaudeAccounts(list claudeAccountList) error {
	if err := list.prepareCLIAccounts(); err != nil {
		return err
	}
	list.chooseFirstLogin()
	if err := writePrivate(filepath.Join(s.profile, "claude-accounts.json"), list); err != nil {
		return errors.New("Claude 账号设置未保存，请检查配置目录权限和磁盘空间")
	}
	s.desktopCatalogRevision.Add(1)
	return nil
}

// A removed browser keeps its profile reserved for this owner, but it is
// not an available instance until explicitly opened or authorized again.
func (a claudeAccount) hasBrowser() bool {
	return a.BrowserProfile && !a.BrowserRemoved
}

func (a claudeAccount) browserDraft() bool {
	return a.BrowserProfile && a.Email == ""
}

func (a claudeAccount) guestID() string {
	if a.Source == "default" {
		return "default"
	}
	if a.ProfileID != "" {
		return a.ProfileID
	}
	return a.ID
}

func (list claudeAccountList) find(id string) *claudeAccount {
	for i := range list.Accounts {
		if list.Accounts[i].ID == id {
			return &list.Accounts[i]
		}
	}
	return nil
}

func validClaudeLabel(label string) bool {
	return label != "" && utf8.RuneCountInString(label) <= 64 && strings.IndexFunc(label, unicode.IsControl) < 0
}

func validDesktopLabel(label string) bool {
	return label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= 100 && strings.IndexFunc(label, unicode.IsControl) < 0
}

func (list *claudeAccountList) change(input claudeAccountInput) error {
	label := strings.TrimSpace(input.Label)
	if input.Action != "update" {
		return errors.New("未知 Claude 账号操作")
	}
	a := list.find(input.ID)
	if a == nil {
		return errors.New("未找到 Claude 账号，请刷新面板")
	}
	next := *a
	if input.Label != "" {
		if !validClaudeLabel(label) && (label == "" || label != a.Email) {
			return errors.New("备注最多 64 个字符，不能含控制字符")
		}
		next.Label = label
	}
	if input.DesktopDedicatedNetwork != nil || input.ProxyNodeID != nil && *input.ProxyNodeID != "" {
		return errUnsupportedAccountNetwork
	}
	if input.Enabled != nil {
		next.Enabled = *input.Enabled
	}
	if input.Name != nil {
		if err := list.renameCLIAccount(input.ID, *input.Name); err != nil {
			return err
		}
		next.Name = a.Name
	}
	*a = next
	return nil
}

func (r claudeGuestSnapshot) email() string {
	email := strings.ToLower(strings.TrimSpace(r.Email))
	mailbox, err := mail.ParseAddress(email)
	if !r.LoggedIn || err != nil || mailbox.Address != email {
		return ""
	}
	return email
}

func (r claudeGuestSnapshot) subject() string {
	if email := r.email(); email != "" {
		return claudeIdentityHash(email, r.Organization)
	}
	return ""
}


// A missing reading cannot invalidate an existing reading, or make an old
// reading fresh. Never attach a previous identity's quota to a new identity.
func (list claudeAccountList) observe(id string, observed claudeGuestSnapshot, now time.Time) error {
	a := list.find(id)
	if a == nil {
		return errors.New("未找到 Claude 账号")
	}
	email := observed.email()
	if email == "" {
		a.Status = "signed_out"
		return nil
	}
	organization := strings.TrimSpace(observed.Organization)
	if a.Email != "" && (!strings.EqualFold(a.Email, email) || a.Organization != organization) {
		a.Status = "changed"
		return nil
	}
	for _, other := range list.Accounts {
		if other.ID != id && strings.EqualFold(other.Email, email) && other.Organization == organization {
			a.Status = "duplicate"
			return nil
		}
	}
	if a.browserDraft() && a.Label == pendingBrowserLabel {
		a.Label = email
		if !a.DesktopRemoved && a.hasBrowser() && a.DesktopInstanceID == "" {
			if _, err := list.createDesktop(a.ID); err != nil {
				return err
			}
		}
	}
	a.Status, a.Email, a.Organization, a.Plan = "ready", email, organization, observed.Plan
	return nil
}


func claudeIdentityHash(email, organization string) string {
	digest := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email)) + "\n" + strings.TrimSpace(organization)))
	return hex.EncodeToString(digest[:])
}


// A selection carries the identity verified for this launch. The caller
// must not replace Subject or GuestID by looking the record up again.
type claudeSelection struct{ ID, GuestID, Subject string }

func (list claudeAccountList) explicitCodeAccount(id string) (claudeSelection, error) {
	return list.find(id).codeSelection()
}

func (a *claudeAccount) codeSelection() (claudeSelection, error) {
	if a == nil || a.CodeUnlinked || a.Status != "ready" || !validClaudeID(a.ID) || !validClaudeGuestID(a.guestID()) {
		return claudeSelection{}, errClaudeNeedsLogin
	}
	subject := a.subject()
	if subject == "" {
		return claudeSelection{}, errClaudeNeedsLogin
	}
	// The official runner checks this subject again in the launch directory,
	// including defaults, so an explicit choice is not probed here.
	return claudeSelection{ID: a.ID, GuestID: a.guestID(), Subject: subject}, nil
}

func (s *Server) selectClaudeAccount(requestedID string, login bool, workspace string) (claudeSelection, error) {
	var empty claudeSelection
	m := &s.claudeAccounts
	m.mu.Lock()
	list, err := s.loadClaudeAccounts()
	if err == nil && list.PendingLogin != "" && requestedID == "" && !s.claudeLoginActive(list.PendingLogin) {
		m.mu.Unlock()
		// Restore a successful login from before a controller restart or lock
		// before a new login could write into the same guest directory.
		if epoch, ok := s.account.access(); ok {
			if probeErr := s.recoverClaudePending(epoch, list.PendingLogin, login); login && probeErr != nil {
				return empty, probeErr
			}
		}
		m.mu.Lock()
		list, err = s.loadClaudeAccounts()
	}
	if err == nil && login {
		if requestedID == "" {
			if list.PendingLogin == "" {
				list.PendingLogin = randomToken()[:24]
				err = s.saveClaudeAccounts(list)
			}
			requestedID = list.PendingLogin
		} else if a := list.find(requestedID); a == nil || a.Source != "managed" {
			err = errors.New("请在普通终端管理环境的默认登录")
		}
		if err == nil {
			m.loginNotice = ""
			m.loginAccount = requestedID
			m.replacement = nil
		}
	}
	m.mu.Unlock()
	if err != nil {
		return empty, err
	}
	if login {
		guestID := requestedID
		if a := list.find(requestedID); a != nil {
			guestID = a.guestID()
		}
		return claudeSelection{ID: requestedID, GuestID: guestID}, nil
	}
	if requestedID == "" {
		requestedID = list.DefaultAccount
	}
	if requestedID != "" && requestedID != "auto" {
		return list.explicitCodeAccount(requestedID)
	}
	if !slices.ContainsFunc(list.Accounts, func(a claudeAccount) bool { return !a.browserDraft() }) {
		return empty, nil
	}
	// Marchwarden no longer picks an account on its own. Spreading work across
	// accounts by remaining quota is what rotation is; an operator names the
	// account a session runs as.
	return empty, errClaudeNeedsLogin
}





type claudeProjectPick struct {
	id string
	at time.Time
}

const claudeProjectAffinity = 5 * time.Minute

func (s *Server) noteClaudeSelection(id, workspace string) {
	m := &s.claudeAccounts
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastPick = id
	if workspace == "" {
		return
	}
	if m.recent == nil {
		m.recent = make(map[string]claudeProjectPick)
	}
	now := time.Now()
	var oldest string
	for path, pick := range m.recent {
		if now.Sub(pick.at) >= claudeProjectAffinity {
			delete(m.recent, path)
		} else if oldest == "" || pick.at.Before(m.recent[oldest].at) {
			oldest = path
		}
	}
	m.recent[workspace] = claudeProjectPick{id: id, at: now}
	if len(m.recent) > 64 {
		delete(m.recent, oldest)
	}
}
