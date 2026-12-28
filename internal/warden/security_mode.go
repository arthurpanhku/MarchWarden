package warden

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/arthurpanhku/Warden/internal/netguard"
)

// SaveSecurityMode changes only the mode directive in the local host profile.
// The caller must close network access before publishing the change.
func SaveSecurityMode(profile string, mode netguard.Mode) error {
	if mode != netguard.Block && mode != netguard.Monitor {
		return errors.New("invalid security mode")
	}
	lock, loc, err := AcquireStorageUse(profile)
	if err != nil {
		return err
	}
	defer lock.Close()
	dir, err := ProfileStateDir(profile, loc.Custom)
	if err != nil {
		return err
	}
	policy, err := netguard.LoadManaged(dir)
	if err != nil {
		return err
	}
	if policy.Mode == mode {
		return nil
	}
	path := filepath.Join(dir, netguard.FileName)
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("network policy must be a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		body, _, _ := strings.Cut(line, "#")
		if fields := strings.Fields(body); len(fields) == 2 && fields[0] == "mode" {
			lines[i] = strings.Replace(line, fields[1], string(mode), 1)
			found = true
		}
	}
	out := strings.Join(lines, "\n")
	if !found {
		out = "mode " + string(mode) + "\n" + out
	}
	if !policy.SourceCurrent() {
		return errors.New("network policy changed concurrently")
	}
	return writeAtomicFile(path, []byte(out), 0600)
}
