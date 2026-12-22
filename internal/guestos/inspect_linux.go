//go:build !warden_cloud

package guestos

import (
	"context"
	"runtime"

	"github.com/arthurpanhku/Warden/internal/host"
	"github.com/arthurpanhku/Warden/internal/vm"
)

func Inspect(_ context.Context) Inspection {
	return linuxInspection(runtime.GOARCH, host.LinuxPrereqs, vm.UEFIFirmware)
}
