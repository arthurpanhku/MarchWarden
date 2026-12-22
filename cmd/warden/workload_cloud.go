//go:build warden_cloud

package main

import (
	"github.com/arthurpanhku/Warden/internal/warden"
)

func verifyDriverAssets() error { return warden.ErrContainerOnly }

func runVMCommand(string, string, []string, []string, warden.Config, bool, bool) int {
	return fail(warden.ErrContainerOnly)
}
