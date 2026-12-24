package workbench

import (
	"context"
	"fmt"
	"testing"
)

// accountServer builds a server whose registry holds n ready managed accounts,
// each signed in under its own identity. It is plain multi-account setup: the
// accounts carry no quota and Marchwarden never picks between them.
func accountServer(t *testing.T, n int) (*Server, claudeAccountList) {
	t.Helper()
	s := testServer(t)
	s.ready = true
	t.Cleanup(func() { s.beginClose(); s.activities.Wait() })
	list := claudeAccountList{Accounts: []claudeAccount{}}
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("%024x", i)
		list.Accounts = append(list.Accounts, claudeAccount{ID: id, Source: "managed", Status: "ready", Email: id + "@example.org", Enabled: true})
	}
	if err := s.saveClaudeAccounts(list); err != nil {
		t.Fatal(err)
	}
	s.claudeAccounts.probe = func(_ context.Context, id string) (claudeGuestSnapshot, error) {
		if id == "default" {
			return claudeGuestSnapshot{}, nil
		}
		return claudeGuestSnapshot{LoggedIn: true, Email: id + "@example.org"}, nil
	}
	return s, list
}
