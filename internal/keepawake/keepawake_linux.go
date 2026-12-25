package keepawake

import (
	"context"

	"github.com/arthurpanhku/Warden/internal/host"
)

func hold(ctx context.Context, ready func()) error {
	return holdProcess(ctx, ready, host.SystemTool("/usr/bin/systemd-inhibit"), "--what=sleep", "--mode=block", "--who=MarchWarden", "--why=MarchWarden remote access", "--no-ask-password", host.SystemTool("/bin/sh"), "-c", waitForHost)
}
