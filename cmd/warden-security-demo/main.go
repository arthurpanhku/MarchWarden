package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/arthurpanhku/Warden/internal/securitydemo"
)

func main() {
	output := flag.String("output", "_output/security-demo", "parent directory for a unique synthetic demo run")
	liveExpiry := flag.Bool("live-expiry", false, "wait for the real 90-second lease in both modes (about three minutes)")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: warden-security-demo [--output DIRECTORY] [--live-expiry]")
		os.Exit(2)
	}
	// Only this demo process is changed; no user profile or environment is loaded.
	_ = os.Unsetenv("AGENT_VM_GUARDED_WRITES")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	timeout := 30 * time.Second
	if *liveExpiry {
		timeout = 4 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	report, err := securitydemo.RunWithOptions(ctx, *output, securitydemo.Options{LiveLeaseExpiry: *liveExpiry})
	if encodeErr := json.NewEncoder(os.Stdout).Encode(report); encodeErr != nil {
		fmt.Fprintln(os.Stderr, encodeErr)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
