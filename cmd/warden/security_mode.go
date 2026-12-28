package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/arthurpanhku/Warden/internal/netguard"
	"github.com/arthurpanhku/Warden/internal/warden"
)

// Keep policy changes on the host CLI. Do not expose permission escalation
// through the guest or through a new remotely callable agent operation.
func switchSecurityMode(path string, args []string) error {
	if len(args) != 1 || (args[0] != "monitor" && args[0] != "block") {
		return errors.New("usage: warden egress mode block|monitor")
	}
	mode := netguard.Mode(args[0])
	type result struct {
		Data struct {
			Open   bool `json:"network_open"`
			Paused bool `json:"network_paused"`
			Safety struct {
				Gate warden.GateStatus `json:"gate"`
			} `json:"safety"`
		} `json:"data"`
	}
	call := func(op string) (result, error) {
		var out bytes.Buffer
		var r result
		code := runAgent([]string{"call", op, "--config", path, "--wait", "4m"}, strings.NewReader(""), &out)
		if code != 0 || json.Unmarshal(out.Bytes(), &r) != nil {
			return r, fmt.Errorf("%s failed; inspect warden agent call status", op)
		}
		return r, nil
	}
	before, err := call("status")
	if err != nil {
		return err
	}
	gate := before.Data.Safety.Gate
	if !before.Data.Open || before.Data.Paused || gate.SecurityMode == "" || gate.RunID == "" {
		return errors.New("请先启动支持模式切换的环境并完成联网检查，已暂停的环境不会自动恢复")
	}
	if _, err := call("network.pause"); err != nil {
		return err
	}
	if err := warden.SaveSecurityMode(filepath.Dir(path), mode); err != nil {
		return fmt.Errorf("联网已暂停，策略保存失败：%w", err)
	}
	if _, err := call("network.check"); err != nil {
		return err
	}
	after, err := call("status")
	if err != nil {
		return err
	}
	current := after.Data.Safety.Gate
	if !after.Data.Open || after.Data.Paused || current.Mode != warden.GateOpen || current.SecurityMode != mode || current.RunID != gate.RunID || current.Epoch <= gate.Epoch {
		return errors.New("未确认新模式生效，请检查工作台的联网状态")
	}
	fmt.Fprintf(os.Stdout, "security_mode=%s network=open epoch=%d\n", mode, current.Epoch)
	return nil
}
