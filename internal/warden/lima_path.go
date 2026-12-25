package warden

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/arthurpanhku/Warden/internal/paths"
	"github.com/arthurpanhku/Warden/internal/storagepath"
	"github.com/arthurpanhku/Warden/internal/vmname"
	"github.com/arthurpanhku/Warden/shared/socketpath"
)

const (
	LimaSocketPathReason = "Lima 虚拟机套接字路径过长"
	LimaSocketPathHelp   = "请将 MarchWarden 配置放在路径更短的本地目录后重试。若手动链接了环境存储，请使用路径更短的本地存储目录。"
)

var ErrLimaSocketPathTooLong = errors.New(LimaSocketPathReason)

// ProfileLimaHome is the home MarchWarden passes to its embedded Lima. A managed
// move preserves the logical state link, anchored under the resolved profile.
// ProfileStateDir is the folder the environment's data lives in: the record
// the gate writes, the network policy, the VM's own disk. Commands learn it
// from AGENT_VM_STATE_DIR, which run() sets on its way to them — but `warden
// serve` returns before that line, so the workbench had no such variable and
// state.Default() sent it to ~/.agent-vm, a folder that does not exist. It
// then answered that the environment had been refused nothing, with the real
// record unread on the same disk. Both ends ask here instead, so neither can
// decide on its own where the folder is.
func ProfileStateDir(profile string, custom bool) (string, error) {
	if !custom {
		return filepath.Join(profile, "state"), nil
	}
	home, err := ProfileLimaHome(profile, true)
	if err != nil {
		return "", err
	}
	return filepath.Dir(home), nil
}

func ProfileLimaHome(profile string, custom bool) (string, error) {
	if custom {
		real, err := paths.Resolve(profile)
		if err != nil {
			return "", errors.New("无法解析 MarchWarden 配置目录，请检查配置目录及其链接。")
		}
		return filepath.Join(real, "state", "lima"), nil
	}
	// Resolve junctions and symlinks, including the existing prefix before
	// the first create, so Lima sees the same home before and after creation.
	real, err := storagepath.Physical(filepath.Join(profile, "state", "lima"))
	if err != nil {
		return "", errors.New("无法解析 Lima 存储目录，请检查环境存储及其链接。")
	}
	return real, nil
}

// ValidateLimaSocketPath takes an instance directory as seen by Lima. The
// trailing NUL must fit as well. Report lengths without exposing the path.
func ValidateLimaSocketPath(instanceDir string) error {
	n := len(filepath.Join(instanceDir, socketpath.LongestSock))
	if n < socketpath.UnixPathMax {
		return nil
	}
	return fmt.Errorf("%w（需要 %d 字节，最多 %d 字节）。%s", ErrLimaSocketPathTooLong, n, socketpath.UnixPathMax-1, LimaSocketPathHelp)
}

// ValidateProfileLimaSocketPaths checks all the instances this profile needs
// to create an environment. It reads the storage record without modifying it.
func ValidateProfileLimaSocketPaths(profile string) error {
	record, err := storagepath.ReadRecord(profile)
	if err != nil {
		return errors.New("无法读取 MarchWarden 环境存储配置，请在设置中检查环境存储。")
	}
	home, err := ProfileLimaHome(profile, record.Directory != "")
	if err != nil {
		return err
	}
	for _, name := range []string{vmname.Building, vmname.Template, InstanceName(profile, EnvironmentDir(profile))} {
		if err := ValidateLimaSocketPath(filepath.Join(home, name)); err != nil {
			return err
		}
	}
	return nil
}
