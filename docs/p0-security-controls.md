# P0 安全控制：监控与阻断

本文描述 v0.4.0 的安全控制。v0.3.0 用户需要升级并重启环境才能使用新功能。

MarchWarden 的 `network` 策略支持两种模式，虚拟机与容器、直连与代理共用同一套目的地准入逻辑。

| 模式 | 未列入白名单或命中拒绝规则的公网访问 | 受保护共享文件写入 |
|---|---|---|
| `mode block`（默认） | 在连接或 DNS 转发前拒绝 | 执行前请求确认；拒绝、超时或无法询问时不写入 |
| `mode monitor` | 门禁允许联网时可继续，记录 `would_block` | 继续写入，记录 `would_block`，不弹确认框 |

两种模式均保留联网门禁：检查未通过、手动暂停、配置失效、授权到期时，业务网络保持关闭。监控模式不会放开宿主/私网隔离、公共 UDP、IPv6 或 ICMP。`AGENT_VM_UNSAFE_OPEN_NETWORK` 不能放宽 MarchWarden 的策略；显式的 `AGENT_VM_GUARDED_WRITES=deny` 仍优先拒绝受保护文件写入。

## 配置与生效

默认配置目录下，策略文件为 `~/.warden/state/network`。使用 `WARDEN_CONFIG` 或迁移环境存储后，请使用该 profile 对应的 state 目录；`warden doctor` 会列出策略文件与运行时设置差异。

### 在线切换安全模式

在宿主机上选择一条命令。需要正在运行、已解锁且通过联网检查的新版环境。切换前请保存正在进行的下载或长连接任务。

```sh
warden egress mode block
warden egress mode monitor
```

命令会暂停外网、原子写入模式、执行完整联网检查，再核对同一个 Run ID 下的新门禁代次和实际模式。联网会短暂中断，VM 保持运行。监控模式会放宽公网目的地限制及受保护写入，请按需启用。

仅变更模式时可在线切换。受管项目 VM 和容器还会每 250 毫秒检查一次文件变化。直接编辑文件存在检测窗口，建议使用命令。若仅手动改动模式，门禁关闭后需运行 `warden agent call network.check --wait 4m`。写入成功不代表已恢复联网。检查失败时从工作台查看原因，修复后重新检查。命令不会主动恢复已手动暂停的环境。

已有共享目录在下一次受保护写入准入时查询门禁。只有监控授权有效时才免审批；检查中、暂停、授权过期和门禁不可用时采用阻断模式的审批逻辑。已打开的文件句柄不会被追溯撤销。

### 变更白名单等规则

其他规则改动、删除策略文件或读取错误会使该环境的原授权失效。请保存任务并执行 `warden stop`，编辑策略，再执行 `warden start`。旧版本的[撤权实验](../research/revocation.md)记录了文件轮询机制的初始测量。

阻断模式示例（`api.example.test` 是占位域名，应换成实际需要授权的目的地）：

```text
mode block
domain api.example.test
allow 93.184.216.34:443
deny 93.184.216.34:80
deny-domain blocked.example.test
record destinations
```

监控模式可使用相同的白名单和拒绝规则，仅将第一行改成：

```text
mode monitor
```

规则含义：

- `domain NAME`：授权这个名称及其子域解析；成功解析得到的 IPv4 地址暂时进入地址白名单。
- `allow ADDRESS[:PORT]` / `allow CIDR`：显式授权地址或网段，可限制端口。
- `deny ADDRESS[:PORT]` / `deny CIDR`：在阻断模式中优先于所有允许规则。
- `deny-domain NAME`：在阻断模式中拒绝该名称及子域解析。名称规则不会识别任意 IP 直连；明确禁止某个地址时同时配置 `deny`。
- `record destinations`：记录普通成功准入、连接建立和 DNS 成功结果。拒绝、失败和监控偏差不依赖此开关。

**阻断模式下，缺失文件、空文件、只有 `allow` 地址而没有域名列表，都不会隐式放行其余公网。** 未列出的名称或地址被拒绝。配置存在但不可读、语法错误、重复 `mode` 或不支持的模式值会导致启动失败。

地址规则仍需同时满足门禁的宿主与私网隔离；写一条 `allow localhost` 不会使 MarchWarden 放开宿主管理网络。域名授权基于解析结果的地址，有缓存窗口和共享 IP 的局限，不是 HTTPS URL、请求正文或应用身份级授权。

升级前使用“未列名单也能访问公网”的 profile，升级后默认转为阻断模式。为任务列出依赖目的地，或显式选择监控模式观察偏差后逐步收紧；升级不会自动把旧 profile 改成监控模式。

基础镜像构建是一个单独的可信软件安装阶段，不挂载用户项目。未显式指定模式时，它保留安装工具所需的公网访问；项目运行环境仍默认阻断。显式写出的 `mode` 和目的地规则也会约束该构建阶段，必要依赖未授权时安装会失败。

## 共享文件保护

默认保护 `.envrc`、`.vscode/tasks.json`、`.devcontainer/devcontainer.json`、Agent/MCP 启动配置及其他自动执行文件。自定义清单位于 state 目录的 `guarded` 文件：每行增加一个相对路径，`!路径` 移除相应默认项。

Guard 已接入 VM hostagent、工作台动态项目共享和容器默认共享。每个共享服务绑定独立 Guard，避免不同共享的模式互相覆盖。对受保护路径的同意会在该共享服务存活期间记住；停止并重新启动后重新确认。普通源码文件不会因为开启 Guard 而逐次弹窗；需要保护 `Makefile`、`package.json` 等文件时，应将其加入清单。

受保护写入的判定记录位于 `state/guard/decisions.jsonl`，格式包含 `stage=write_admission`、`outcome`、`mode`、路径与命中规则。允许表示允许尝试写入，并不保证写入成功。记录不包含文件正文，不进入诊断包。监控偏差或受保护写入的记录写入失败时，该次操作被拒绝。

## 网络记录的含义

`warden egress`、`warden egress --json` 与工作台“门禁记录”读取同一份 `state/egress/refusals.jsonl`，按阶段分别展示：

| stage | outcome | 能证明什么 |
|---|---|---|
| `admission` | `allowed` | 本地策略与门禁共同允许该次准入；不代表连接成功 |
| `admission` | `blocked` | 准入被拒绝，尚未调用业务连接传输 |
| `admission` | `would_block` | 监控模式允许了本应被目的地策略拒绝的准入 |
| `connect` | `connected` | 传输连接已建立；不代表已发送业务数据或对端处理了请求 |
| `connect` | `failed` | 连接尝试失败，不能展示成策略拒绝或访问成功 |
| `dns_result` | `resolved` / `failed` | DNS 请求的成功/失败结果；失败和截断结果不会为地址白名单增加授权 |

监控模式下的传输/DNS 结果还通过 `policy_violation=true` 标记目的地策略偏差，失败结果不会冒充访问成功。

未设置 `record destinations` 时，不记录普通成功结果；这不等于“没有发生访问”。Gate 拒绝时不会先产生一条虚假的 Allowed 记录。旧版没有 `stage` 的条目保留为旧策略记录，最终准入与连接结果未知，不升级解释为实际访问成功。

自定义 DNS 转发也会在访问上游前执行策略；仅成功响应中属于授权名称或其 CNAME 链的 A 记录可用于地址授权，无关附带记录不进入白名单。DNS 出错不回退到系统解析器。

日志按目的地、规则、阶段、结果和模式合并重复次数，4 MiB 轮转并保留上一代。正常关闭时刷新尚未写出的窗口计数，多进程写入通过文件锁串行化。记录写入失败会使需要记录的准入或连接返回失败，已建立但无法记录的连接会被关闭。

这仍是有容量上限的本机运行记录：进程异常退出可能丢失尚在合并窗口中的计数；它没有任务级 Run ID、哈希链、签名或完整性封存。这些属于后续可验证审计阶段，不能据此宣称任务行为完整可验证。

## 可复现演示

`make security-demo` 生成两种模式的独立证据；`make security-demo-live` 另外等待真实 90 秒租约到期，约三分钟。它们只使用合成 profile、本地回环代理和 SFTP，不加载用户配置。范围和证据格式见[安全控制演示](security-demo.md)。

## 测试与验收边界

回归测试覆盖默认拒绝、模式校验、监控偏差、门禁撤销、直连/代理共用控制、DNS 转发与地址授权、真实 SFTP 受保护写入、并行共享策略隔离、日志故障、阶段分组和 CLI/工作台展示。

单元与本机协议集成测试不能替代干净 macOS/Linux 机器的安装、VM/容器启动、真实代理及断网演练。完整 P0 发布验收仍需按支持矩阵执行并保留环境与安装包证据。

本轮验证记录：

| 平台/检查 | 结果 | 边界 |
|---|---|---|
| macOS ARM64：策略、日志、Guard、网络接线与容器协议回归 | 通过 | 本机代码与协议测试，不包含真实 VM/容器启动 |
| Go 竞态检测：`egresscontrol`、`netguard`、`guard`、`egresslog`、`limaembed`、`containerenv` | 通过 | 并发共享、日志写入及门禁组合的测试范围 |
| workbench、`cmd/warden` 全量测试及收尾改动的针对性复测 | 通过 | 使用仓库测试夹具 |
| 共享 SFTP 依赖 `reversesshfs` 测试与补丁反向应用检查 | 通过 | 新增每服务 Guard 回调的源码与补丁一致 |
| 前端 lint、527 项测试、生产构建及 22 项资源完整性校验 | 通过 | 没有进行桌面窗口实机交互验收 |
| `go build ./...`、`go vet ./cmd/... ./internal/...` | 通过 | 本机编译与静态检查 |
| 编译后的 `warden egress` JSON/表格/help 冒烟 | 通过 | 临时隔离 profile、合成记录，没有启动 VM |
| Linux amd64 CLI 交叉编译 | 通过 | 未在 Linux 运行该产物 |
| Windows amd64 相关控制包及 SFTP 的交叉 `go vet` | 通过 | 未在 Windows 实机运行 |

已核对提交 `895b4bb` 的 [三平台 CI](https://github.com/arthurpanhku/MarchWarden/actions/runs/51931206735)：macOS ARM64/Intel 检查、Linux 普通用户测试、Linux 包安装/重装/卸载、Debian 12/Ubuntu 24.04 包兼容性，以及 Linux 的真实 Debian VM 启动、共享和基本网络策略步骤均成功。VM 测试覆盖的是仓库通用运行路径，不能等同于 MarchWarden 的 11 项真实环境检查全部验收。

在这次成功证据基础上，Linux VM 测试已改为 CI 必须通过的步骤；本轮新 CI 配置还加入真实租约安全演示和证据上传。新配置本身尚待推送后执行。

后续已在本机 macOS ARM64 实测真实 Debian VM，并在两个独立产品 profile 中分别以监控和阻断模式通过直连出口完成 11 项必需网络检查。环境、模式、runner 签名修复与复现命令见 [P0 实机验收](p0-real-acceptance.md)。该结果不扩展为 Intel Mac 或任意代理节点均已验证。
