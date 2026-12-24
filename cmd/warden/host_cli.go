package main

import (
	"errors"

	"github.com/arthurpanhku/Warden/internal/wardencmd"
	"github.com/arthurpanhku/Warden/internal/workbench"
)

const closeOnDisconnectFlag = "--warden-close-on-disconnect"

// claudeHostOptions takes Marchwarden's own option only as the first word after
// `warden claude`. Every other word, including a literal "--" and anything
// after it, is a Claude argument and reaches the guest unchanged.
func claudeHostOptions(args []string) (workbench.HostCLIOptions, []string) {
	if len(args) > 0 && args[0] == closeOnDisconnectFlag {
		return workbench.HostCLIOptions{CloseOnDisconnect: true}, args[1:]
	}
	return workbench.HostCLIOptions{}, args
}

// Only explicit Claude and named-account invocations may forward arguments
// to the guest. The account name stays separate from its Claude arguments.
func wardenArgs(args []string) (command []string, named bool, err error) {
	if len(args) == 0 {
		return []string{"help"}, false, nil
	}
	if wardencmd.IsCommand(args[0]) {
		return args, false, nil
	}
	if args[0] == "--debug" {
		for _, word := range args {
			if word != "--debug" {
				if word == "hostagent" {
					return args, false, nil
				}
				break
			}
		}
	}
	if !wardencmd.ValidAccountName(args[0]) {
		return nil, false, errors.New("使用默认账号请运行 warden claude [参数]，指定账号请运行 warden <名称> [参数]。运行 warden 查看帮助。")
	}
	return args, true, nil
}
