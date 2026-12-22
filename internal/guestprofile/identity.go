package guestprofile

import "github.com/arthurpanhku/Warden/shared/guestidentity"

// IdentityInfo describes the current persisted hardware/machine identity of a
// Lima instance without starting it.
type IdentityInfo struct {
	VMType          string
	Identity        *guestidentity.Identity
	HasVZIdentifier bool
}
