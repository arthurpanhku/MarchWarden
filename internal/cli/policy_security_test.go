package cli

import (
	"os"
	"testing"

	"github.com/arthurpanhku/Warden/internal/host"
	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/state"
)

func TestManagedPolicyFingerprintIncludesModeAndRecording(t *testing.T) {
	dir := state.Dir(t.TempDir())
	t.Setenv(host.ConfigEnv, dir.Path("config.json"))
	p, err := loadNetworkPolicy(string(dir))
	if err != nil || p.Mode != netguard.Block {
		t.Fatalf("CLI defaults differ from hostagent: %+v %v", p, err)
	}
	previous := policyFingerprint(dir)
	for _, body := range []string{"mode monitor\n", "mode monitor\nrecord destinations\n", "mode block\nrecord destinations\n"} {
		if err := os.WriteFile(dir.Path("network"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		next := policyFingerprint(dir)
		if next == previous {
			t.Fatalf("security mode/recording change not fingerprinted: %q", body)
		}
		previous = next
	}
}
