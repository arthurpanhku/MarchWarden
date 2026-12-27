# MarchWarden 开发差距与交付清单

核对基线：提交 `8f7dd37`，`VERSION=0.3.0`。本文基于本地源码、测试和 CI 配置；不把工作流的存在当作成功运行的证据，也不把单元测试当作真实环境验收。尚未查询远端 CI 结果或验证已发布安装包。

目标：**Enforce what agents can do. Verify what they actually did.**

结论：已有 VM 隔离、联网门禁、配置绑定、报告过期撤销、部分网络记录及 MCP 审批基础。下一阶段主要是补齐这些能力在产品主路径中的接线与覆盖，再建立任务级可信审计、授权模型和执行对账。当前不能宣称“所有 Agent 行为均受控、均可验证”。

## 状态口径

- **部分实现**：有可复用代码，但覆盖、集成或验收未满足清单。
- **待开发**：未找到满足目标的完整实现；零散同名字段、依赖或业务日志不算完成。
- **待验收**：已有相关实现或测试入口，仍缺指定环境的运行证据。

## 实机验收进展

本机 macOS ARM64 的真实 Debian VM 测试已通过；修复了测试 hostagent 缺少 virtualization entitlement 的运行入口。产品监控、阻断两种模式在实际直连出口均已通过全部 11 项必需检查，并验证捕获时的报告与有效门禁一致。详见 [P0 实机验收](p0-real-acceptance.md)。Intel Mac 实机、指定代理出口和其他宿主环境仍未据此验收。

## 后续 P0 收尾进展

- 新增 `make security-demo` 与 `make security-demo-live`，覆盖阻断/监控和真实租约到期，使用合成证据与回环代理，见[演示说明](security-demo.md)。
- 修复 hostagent 在 `os.Exit` 前未执行窗口日志刷新的问题，包含正常退出和错误退出回归。
- 核对 `895b4bb` 的三平台 CI；Linux 真实 VM 步骤成功，现已将该步骤改为不可忽略失败，并加入长演示与证据上传。
- 清理客服服务的旧站 Origin 和文档 URL，补齐当前源码的 Quick Start、模式选择与分发状态说明。

这些进展仍不代表 macOS 实机 VM、真实代理节点的完整 11 项检查或签名发行包已完成验收。

## 第一轮 P0 实现进展

已补齐以下代码路径并新增回归测试：

- 默认阻断与显式监控模式；空白名单不隐式放行公网，模式错误阻止启动。
- VM/容器、直连/代理共用 `internal/egresscontrol`，包括自定义 DNS 转发与拨号前复查。
- VM、动态项目和容器共享接入 Guard；每个共享服务绑定独立回调。
- 记录区分最终准入与传输结果；旧条目不解释为连接成功，补写入错误处理、窗口刷新及写锁。

配置、生效、升级影响与本轮验证结果见 [P0 安全控制](p0-security-controls.md)。下面保留最初审查基线；其中四处执行/展示差距已在本轮修复，完整任务审计、策略热加载与实机发布验收仍未完成。

## 初次审查发现的实现与承诺差距（修复前）

| 问题 | 源码证据 | 开发结论 |
|---|---|---|
| 门禁 Fail-Closed 不等于目的地默认拒绝 | [`netguard.Policy`](../internal/netguard/netguard.go) 在未配置 `Domains` 时允许公网；只有 `allow IP` 也不会使其他公网目的地自动被拒绝 | 增加明确的默认拒绝策略，定义空策略、缺失策略和无效策略的行为；文档区分“门关闭”与“门打开后允许到哪里” |
| 直连与代理的本地策略覆盖不同 | [`confineEgress`](../internal/egresscontrol/control.go) 仅在直连时组合 `netguard` 与 Gate；代理模式直接返回 Gate；[`limaembed.go`](../internal/limaembed/limaembed.go) 在代理模式清除本地名称规则回调 | 统一直连/代理目的地约束与审计入口，不能把代理节点的行为等同于本机策略执行 |
| 文件 Guard 存在，但未接入 MarchWarden 主路径 | [`limaembed.go`](../internal/limaembed/limaembed.go) 在设置 `WARDEN_CONFIG` 时明确将 `reversesshfs.Guard` 置为 `nil`；[`guard`](../internal/guard/guard.go) 用于另一条运行路径 | 若继续承诺共享目录敏感文件写入需确认，必须在产品主路径接入并验证；现有 Guard 单测通过不能证明此承诺 |
| 网络记录不是最终执行事实 | [`egresslog.Entry`](../internal/egresslog/egresslog.go) 记录策略判断，缺少任务/进程关联；`confineEgress` 即使 Gate 拒绝仍调用 `policy.Allows`，后者可触发 `Allowed` 回调 | 区分策略允许、最终授权、连接成功/失败；不能把 Allowed 表直接解释为“实际已访问” |
| 当前出网日志存在覆盖和完整性限制 | 仅 `netguard` 回调写记录；成功方向需显式启用 `record destinations`；按窗口合并、仅保留一次轮转、写错误被忽略；窗口剩余计数没有任务结束刷盘机制 | 可保留为运维记录，但任务审计需要独立的可靠写入、结束封存、故障状态和保留策略；不能直接给现有文件加签名就称为完整审计 |

这些问题应进入 P0 或审计阶段的前置工作。尤其要避免把“存在模块”误判为“产品入口已强制执行”。

## 按原方案逐项核对

### P0：产品可用性（原计划 v0.4.0）

| ID | 原清单 | 状态 | 现有基础与剩余工作 |
|---|---|---|---|
| P0-01 | macOS、Linux 真实环境端到端测试 | 部分实现，待验收 | 已有 [`make test-vm`](../Makefile)、[`TestLimaBoot`](../internal/vm/lima_e2e_test.go)、安装冒烟和平台工作流。Linux VM 步骤仍为 `continue-on-error: true`；现有 VM 测试验证通用隔离路径，不能替代 MarchWarden 主路径与完整联网检查。补 macOS ARM64/Intel、支持的 Linux 平台的安装→启动→运行 Agent→策略执行→停止/恢复证据 |
| P0-02 | 断网、策略变更、授权过期 Fail-Closed | 部分实现，待验收 | [`gate.go`](../internal/warden/gate.go)、[`safety.go`](../internal/warden/safety.go)、watcher 及测试覆盖初始关闭、旧报告拒绝、配置变化、租约/报告过期、已有隧道撤销和休眠恢复。补真实出口中断、监控进程退出、恢复联网、两种出口模式和旧连接测试；明确报告授权与任务授权的区别 |
| P0-03 | 清理遗留代码、文档及品牌 | 部分实现 | 主显示品牌与命名检查已迁移；仍有 [`www/support/main.go`](../www/support/main.go)、`knowledge.go`、`investigate.go` 的旧站地址、旧使用文案及上游运行语义。按“有效逻辑、兼容接口、历史资料、署名”分类处理；保留 LICENSE/NOTICE 的上游归属和真实 Claude 产品名 |
| P0-04 | 一键安装及 Quick Start | 部分实现 | Linux 打包、npm launcher、macOS 本地一行构建和 Quick Start 已存在。README 标明 macOS 尚无公开签名包。补可验证安装渠道、干净机器安装证据、前提检测、默认直连的最短路径、失败恢复；核对 [`packaging/npm/README.md`](../packaging/npm/README.md) 中 npm 包名与旧版本安装承诺 |
| P0-05 | 可复现安全控制演示 | 部分素材，待开发完整演示 | 有门禁截图、组件测试及 CLI 出网记录。新增隔离 profile 的固定演示脚本，使用合成数据与受控端点，输出断言、环境信息和机器可读证据；包括允许/拒绝、断网、配置变更、过期撤权 |

P0 发布验收：对支持矩阵逐格给出 commit、安装包摘要、OS/架构、出口模式、场景结果和复现命令；失败步骤必须影响验收结论。发布前修复上表中策略与 Guard 的承诺差距，或明确收窄产品承诺。macOS 分发签名/公证还包含开发者账户和证书准备，不能只列为代码工作。

### P1：多 Agent（原计划 v0.5.0）

| ID | 原清单 | 状态 | 现有基础与剩余工作 |
|---|---|---|---|
| MA-01 | 统一 Agent Provider Interface | 待开发 | [`internal/cli/commands.go`](../internal/cli/commands.go) 有静态启动命令表；[`cliconversation.Runner`](../internal/cliconversation/provider.go) 仍绑定 Claude 协议。抽象 provider 注册、能力发现、安装/版本检测、启动、停止、配置、凭据引用及事件适配 |
| MA-02 | Claude Code、Codex、Gemini CLI | 部分实现 | Claude 集成完整度最高；Codex 有 VM CLI 入口及 [`宿主 app-server 对话适配`](../internal/workbench/codex_conversation.go)，两者执行位置不同；Codex/Gemini 有账号保存辅助。未形成三者在同一受控运行模型中的一致体验；补 Gemini 启动/安装/会话适配和三者统一验收 |
| MA-03 | 独立配置与凭据隔离 | 部分实现 | [`agent-account.py`](../internal/warden/agent-account.py) 为 Codex/Gemini 保存私有副本，但通过覆盖当前用户的凭据文件进行切换；[`账号指南`](guide/accounts.md) 要求切换前关闭会话。这不是并发 Agent 的隔离边界。补每个 Agent/账号/运行的配置与凭据绑定、环境变量净化及跨 Agent 读取限制 |
| MA-04 | 自定义启动命令 | 部分实现 | 已有 `ClaudeTerminalCommand` 与普通 `warden run`；缺 provider 级定义、argv/env/cwd 结构化配置及与任务授权和审计的关联。自定义命令必须经过同一执行边界 |

验收：三个 Provider 跑同一组合成任务，授权语义、Run ID、审计和撤销一致；并发运行时 A 无法读取 B 的凭据。仅改变 `HOME`、目录权限为 0700、或不把 token 显示在界面上，都不足以证明同 UID 进程间隔离。

### P1：可验证审计（原计划 v0.6.0）

| ID | 原清单 | 状态 | 现有基础与剩余工作 |
|---|---|---|---|
| AU-01 | 统一 Audit Event Schema | 待开发 | 有 SafetyReport、网络 Entry、任务/对话/审批结构，但无统一且版本化的行为事件契约 |
| AU-02 | 网络、文件、进程、MCP 行为记录 | 部分实现 | 网络有策略层记录；MCP 有执行与审批接点；未找到覆盖 VM 全部文件修改、子进程执行及 MCP 开始/结束结果的持久统一审计。补独立采集与覆盖清单，涵盖共享目录、客机本地磁盘、宿主桥接和代理出口 |
| AU-03 | 每任务独立 Run ID | 部分实现 | `GateStatus.RunID` 在创建 Gate 时生成，SafetyReport 绑定该运行环境；它不是每次用户任务的 ID。新增任务级 Run ID，并保留 environment/gate/session/parent run 的关联；无任务归属的行为需有明确状态 |
| AU-04 | 哈希链及数字签名 | 待开发 | SafetyReport 有配置指纹，但无审计链与签名字段。使用成熟算法和库实现规范序列化、序号、链式摘要、结束封存、签名与密钥标识；补受保护密钥、轮换与公钥信任配置 |
| AU-05 | JSON/JSONL 导出及离线验签 | 部分基础 | `warden egress --json` 能输出网络记录，内部文件为 JSONL；尚无完整任务证据包、签名清单和离线校验。导出包含版本、任务授权、策略快照/摘要、事件、封存状态及验证所需元数据 |
| AU-06 | `warden audit`、`warden verify` | 待开发 | 当前有 `warden egress`；未找到这两个审计命令。新增任务查询/导出与离线验证，定义稳定的机器输出和成功、验证失败、材料缺失退出码 |

建议最小事件契约包含：`schema_version`、`event_id`、`run_id`、`environment_id`、`sequence`、`occurred_at`、`observed_at`、`source`、`actor`、`action`、`resource`、`policy_ref`、`authorization_ref`、`decision`、`result`。进程树、调用关系、哈希链与敏感字段的表示方式另行版本化；未知信息必须显式标记，不得猜测补齐。

审计验收必须包括：修改、插入、删除、重排事件；截断尾部；任务未正常结束；写满磁盘；采集器退出；密钥轮换；跨机器离线验证。哈希链不能单独证明没有删去尾部，需要受信任的结束清单/检查点；签名只能证明签名者认可了这些记录，不能证明采集完整或行为被阻止。

当前日志会忽略写入错误，因此还需定义“必需审计不可用”时的运行策略：拒绝新任务、暂停/撤销既有授权或进入明确的不完整状态。对外不能将不完整任务显示成验证通过。

### P1：执行对账（原计划 v0.7.0，核心差异化）

| ID | 原清单 | 状态 | 现有基础与剩余工作 |
|---|---|---|---|
| ER-01 | 定义用户任务授权与允许操作 | 待开发 | 项目共享和插件授权不是任务授权。新增经用户确认的 Task Authorization，绑定主体、资源、操作、期限、策略版本和预算/次数约束；自然语言描述只作辅助 |
| ER-02 | 独立采集实际行为 | 部分接点，待开发任务级体系 | 可复用 hostagent、文件共享服务、进程执行入口和 MCP bridge；不得仅依赖 Agent 自报工具事件。定义各采集器权限、健康状态及对 guest root 的威胁边界 |
| ER-03 | 授权与实际行为比较 | 待开发 | 建立确定性的匹配与归一化规则，支持资源范围、子进程、委托调用及动态新增授权 |
| ER-04 | 未声明、越权与执行偏差识别 | 待开发 | 至少区分未授权尝试、阻止成功、获批后执行、实际越权、授权操作未观察到和证据缺口；不能仅以工具名或命令字符串断言任务完成 |
| ER-05 | Alert / Block / Require Approval | 部分原语 | 网络拒绝、[`HostApprovals`](../internal/desktopclient/host_tools_approval.go)、插件审批和通用 Guard 可复用，但无统一对账决策器。Block/Approval 必须接在副作用发生前；只能事后观察的动作先提供 Alert，并明确覆盖边界 |
| ER-06 | Execution Reconciliation Report | 待开发 | 新增按 Run 输出的授权、观察、匹配结果、偏差、处置和证据引用，并关联审计验签结果、覆盖范围和不完整原因 |

建议先做“单 Agent、单任务、受控出口 + 指定文件范围 + 宿主命令/MCP”的最小闭环，再扩大覆盖。终端 shell、后台进程和 guest root 的动作若绕过受控入口，必须新增系统层采集/拦截或降低支持范围；不能靠多加一个 Provider hook 获得全行为管控。

验收场景使用固定授权清单：允许修改指定目录、允许指定测试操作、允许指定目的地，随后触发合成的越界文件修改、未授权目的地、未授权宿主命令/MCP。报告必须能从实际事件指向授权规则和最终处置；审批拒绝/超时不能产生副作用，授权撤销不能被后台任务继续使用。

### P2：企业安全控制（原计划 v0.8.0）

| ID | 原清单 | 状态 | 现有基础与剩余工作 |
|---|---|---|---|
| EN-01 | YAML Policy as Code | 部分语义，待开发统一格式 | 当前有文本 `network`、`guarded`、JSON 配置和出口策略。定义版本化 YAML schema、校验/lint、预览、迁移与原子应用；仅存在 YAML 依赖不代表已支持 |
| EN-02 | 资源级、操作级访问控制 | 部分实现 | 网络地址/域名/端口、项目共享、插件粗粒度权限与审批可复用。补一致的主体—资源—操作模型、路径规范化、规则优先级、继承/覆盖和任务授权关联 |
| EN-03 | 敏感数据外发检测 | 待开发 | [`diagnostics.Redact`](../internal/diagnostics/safety.go) 是诊断内容脱敏，不是 DLP。先定义可观察/可拦截的数据出口，再实现合成密钥和敏感标记检测及处置；域名/IP 层看不到加密请求正文，不能承诺覆盖任意 HTTPS 外发 |
| EN-04 | 集中策略下发与本地防篡改 | 待开发 | 有本地配置与指纹，但没有完整的集中托管策略体系。补管理源、签名策略包、版本/回滚保护、缓存期限、断连行为、原子生效和权限分离；本机管理员是否在信任边界内需明确 |
| EN-05 | SIEM / Syslog / OpenTelemetry | 待开发 | 现有诊断、HTTP/WS 事件不能替代标准审计输出。统一 schema 后增加 exporter、缓冲、重试、去重、背压、敏感字段控制和投递状态 |

验收：无效策略不放宽权限、低版本策略不能覆盖新策略、离线行为可复现、普通 Agent 不能修改策略与密钥、下游不可用时事件状态可追踪。插件市场的上游信任与来源固定也需纳入企业交付，但不必在 P0 无差别删除兼容链接。

## 开发依赖与建议拆单

沿用用户建议的工作顺序：**P0 → 可验证审计 → 执行对账 → 多 Agent → 企业安全控制**。

1. **先修产品主路径的策略与 Guard 接线，补真实验收和复现演示。** 明确默认拒绝、代理路径和审计记录含义；同步修正文档承诺。
2. **建立任务生命周期、任务级 Run ID 和审计契约。** 本阶段可预留 `provider_id` 和能力字段，无须先完成三家 Provider 集成。任务授权的数据结构在此时与对账阶段共同确定。
3. **接入独立采集、可靠存储、签名封存、导出和离线验证。** 先证明证据的来源、顺序和覆盖范围，再实现对账。
4. **完成授权—行为—处置—报告闭环。** 先 Alert，再对已有执行前拦截能力的动作启用 Block/Approval；每一种动作分别声明覆盖能力。
5. **泛化 Provider 并完成并发凭据隔离。** 把已有 Claude/Codex/Gemini 代码迁入统一模型，避免三套独立审计和授权逻辑。
6. **统一企业策略与对外集成。** YAML、托管下发、DLP 和 SIEM 复用已稳定的授权、事件与信任模型。

原清单中多 Agent 标为 v0.5.0，而建议先交付 v0.6.0 审计、v0.7.0 对账，版本编号与交付顺序不一致。若按上述顺序发布，建议：**v0.4.0 可用性 → v0.5.0 审计 → v0.6.0 对账 → v0.7.0 多 Agent → v0.8.0 企业控制**。这是排期建议，本文没有修改代码版本或现有发布计划。

## 初次梳理的核验记录（修复前）

以下检查在本机 macOS ARM64、Go 1.26.10 下执行：

- `go test ./internal/egresslog ./internal/netguard ./internal/guard ./internal/warden -run 'Test(ARefusal|TheDestination|Retries|Distinct|Tracked|TheRecord|APartial|Allowed|AnOlder|Fold|APolicyRefusal|SafetyReport|Gate|Renew|ProxyRevision|StatusAfterWake|DirectEgress|ANewProfile)' -count=1`：通过；门禁、报告、配置变更、直连及网络记录相关用例执行成功，netguard/guard 在这个过滤条件下没有匹配用例，另由下一条覆盖。
- `go test ./internal/netguard ./internal/guard ./internal/limaembed ./internal/cli -run 'Test' -count=1`：四个包全部通过。
- `python3 internal/warden/agent-account.test.py`：17 项通过，使用临时 HOME 与合成凭据文件。
- `node scripts/check-names.mjs`：通过，只证明其列明文件的命名一致性。
- workbench 针对性测试当前被构建前提阻断：`internal/desktopclient/web_assets.go` 的 `web/*` 无匹配文件；需先构建所需嵌入前端资源再执行。未用占位资源将其记作通过。

初次梳理没有运行 VM 启动、真实网络故障注入、macOS/Linux 干净机器安装或真实 Agent 凭据登录；当时仅产出梳理文档。当前实现进展见本文开头及 P0 安全控制说明。
