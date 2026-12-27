# 可复现安全控制演示

在仓库根目录运行：

```sh
make security-demo
```

也可以指定证据文件的父目录：

```sh
go run ./cmd/warden-security-demo --output _output/security-demo
```

需要仓库要求的 Go 工具链。演示不需要安装桌面应用、启动 VM/容器、登录 Agent、准备真实代理或修改当前 profile。程序为每次运行创建独立的私有目录，不覆盖已有报告。

## 两种运行方式

默认快速演示运行阻断、监控两种模式，共 22 个场景：初始关闭、宿主网络隔离、UDP/IPv6 限制、白名单准入、本地代理传输、目的地偏差、受保护文件写入、运行配置变更撤权、过期证据拒绝和代理故障。过期证据校验不代表已经实测租约计时器。

要验证真实租约到期，请运行：

```sh
make security-demo-live
# 等价：go run ./cmd/warden-security-demo --output _output/security-demo --live-expiry
```

长演示将快速版的“过期证据拒绝”场景替换为真实计时器检查：在每个模式下建立连接，停止续期，等待生产代码的 **90 秒租约**自然到期，确认已有连接被关闭、新连接被拒绝。两种模式合计约三分钟；没有缩短生产租约，也没有修改系统时钟。Linux CI 会执行该长演示，并上传证据。

## 演示实际做了什么

- 运行生产 `EgressGate`、目的地策略、传输包装和文件 Guard。
- 监听随机的 `127.0.0.1` 端口，作为仅回显数据的 HTTP CONNECT 代理。
- `1.1.1.1:443`、`9.9.9.9:443` 是 CONNECT 的目标标签；演示代理只对当前回环连接回显合成文本，不向这些目标建立连接。
- 使用真实 SFTP 协议访问独立目录中的合成 `.envrc`；阻断模式中模拟拒绝审批，监控模式中记录后写入。
- 改变运行配置的代理代次，验证授权撤销和已有连接关闭；这不等于对 `network` / `guarded` 文件提供热加载。
- 停止回环代理，确认配置为代理的传输返回失败，没有直连回退。

证据报告明确标记 `scope=local-protocol-demo`、`synthetic_evidence=true`。门禁需要的 11 项环境证据在此是**演示夹具**，不是实际 VM 的环境检查报告，不能用于给真实环境授权。该工具没有读取外部 profile 的入口。演示命令只在自己的进程内清除 `AGENT_VM_GUARDED_WRITES`，使两种模式可重复运行；不会修改调用者的环境变量。

## 证据与退出状态

标准输出为单个 JSON 报告，退出码 `0` 表示本轮所有场景通过，`1` 表示运行或断言失败，参数错误为 `2`。中断、取消或运行失败时，已创建的目录中仍尽量保留 `passed=false` 的报告；输出目录无法创建等错误没有证据目录。

每个目录包含：

```text
run-<随机编号>/
  report.json
  block/
    network
    egress/refusals.jsonl
    guard/decisions.jsonl
    project/.envrc
  monitor/
    network
    egress/refusals.jsonl
    guard/decisions.jsonl
    project/.envrc
```

`report.json` 包含模式、场景结果、起止时间、是否运行真实租约测试和错误。网络与文件记录保留准入、偏差、连接结果和合并后的计数；正常退出前会刷新剩余窗口计数。

这是一份协议级演示，不是任务审计或安全认证：没有 Agent 任务、签名或行为对账，也不替代 macOS/Linux 实机安装、虚拟化边界、真实出口与完整网络检查。`make test-vm` 是另外的真实 Debian VM 测试入口，完整产品检查与实测范围见 [P0 实机验收](p0-real-acceptance.md)。

## 本轮本机验证

macOS ARM64 已运行快速版与长版，长版耗时约 180 秒，22 个场景全部通过。新工具及 hostagent 退出回归、客服知识库测试的竞态检测通过；`go build ./...`、相关 Go vet、工作流 actionlint 和演示工具的 Linux amd64 / Windows amd64 交叉编译通过。Linux CI 的新演示步骤仍需推送后验证，不能将本机报告当作该新 CI 配置已经成功执行的证据。
