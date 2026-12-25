# MarchWarden 技术中性化 / 企业出口管控 改造计划

> 2026-12-22：项目已从 Cage 全量改名为 **MarchWarden**（约 22,000 处，已定稿）。
> 本文档中早期阶段描述里的 `internal/cage`、`cmd/cage`、`CLAUDE_CAGE_CONFIG`
> 等路径与标识，现分别对应 `internal/warden`、`cmd/warden`、`WARDEN_CONFIG`。

## 命名

**MarchWarden** —— 看守，管进出。隐喻对应产品实质（受控出口而非囚禁），
企业语境下与 conditional access / egress control 同一语族，CISO 可直接理解。

已落地：Go module `github.com/arthurpanhku/Warden` · 二进制 `warden` ·
profile `~/.warden/` · 环境变量 `WARDEN_*` · 代理组 `WARDEN` ·
guest 用户 `warden` / `warden-browser` · deb 包 `warden` ·
npm `warden` / `warden-workbench` / `warden-website` ·
Android 包 `io.github.arthurpanhku.warden.mobile` · `Warden.app` / `Warden.exe`。

### 「Claude」不随之改名

全仓库 7,723 处 `Claude`，分三类，只有第三类该动：

| 类别 | 处数 | 处置 |
|---|---|---|
| 产品品牌（Claude Cage） | 0 | 改名时已清空 |
| **指向真实 Claude 产品**：`claude.ai`、`~/.claude/`、`ANTHROPIC_API_KEY`、`Claude Code`、`Claude Desktop`、被执行的 `claude` 命令 | ~2,000 | **必须保留**，改了产品直接失效 |
| 把 Claude 当唯一 agent 的硬编码：`ClaudeAccount*`、`claude_accounts.json`、`claude_desktop`、`accountBrowserClaudePage` | ~1,400 | 泛化重构，见下 |

### 插件市场：暂用上游（已决定）

`CommunityMarket` 的五个 URL 指向上游 `Lee-xeo/cage-plugins`，不自建。

依据：其 36 个插件只声明通用权限（`files` / `commands` / `network`），
索引里的 cage 字样全是仓库 URL 本身，抽查的插件包内无 Cage 专属标识；
`Engines.Range()` 同时接受 `engines.cage` 与 `engines.warden`，
实测 36/36 可读。

代价：插件来源不受控 —— 上游改动或删除会直接影响用户，且无法策展。

**切换到自建市场的条件**（满足其一即应自建）：

- 要做企业版 —— 供应商评估会追问插件来源与审计
- 上游停止维护或出现不兼容改动
- 需要自己策展或签名插件

**切换成本**：改 `internal/hostbridge/market.go` 里那五个 URL（注释已标明），
外加建仓库、fork 插件、维护 `index.json` 与 release 流程。
`engines.cage` 兼容层让切换不影响已安装的插件。

### 多 Provider 泛化（独立阶段，排在阶段五之后）

不是改名，是行为变更：

```
ClaudeAccount            → Account { Provider: "anthropic" | "openai" | ... }
claude_accounts.json     → accounts.json（带 provider 字段）
accountBrowserClaudePage → 各 provider 自己的登录页
warden claude <args>     → warden agent <name> <args>，claude 为其中一个
```

⚠️ 必须排在阶段五（删账号轮换）之后 —— 否则泛化的账号代码会被阶段五删掉一部分，白做。

目标定位：**面向企业内部的 agent 网络管控** —— 保留 VM 隔离与 EgressGate，
提供白名单/黑名单出口控制与网络环境符合性检测，删除无法技术中性化的功能。

基线状态（已验证，2026-12-22）：全部测试通过。
`internal/cage` 268s · `internal/workbench` 178s · `cmd/*` 全绿 ·
`limaembed` / `containerenv` / `managedproxy` / `appupdate` 全绿。

> 前置条件：`internal/desktopclient/web/` 需要有内容（`//go:embed web/*`）。
> 未构建前端时放一个占位 `index.html` 即可，该目录已被 .gitignore 忽略。

---

## 执行原则

1. **每个阶段独立可编译、可测试、可提交、可回滚。** 一个阶段一个分支一个 PR。
2. **先删耦合最小、信号最强的。** 供应商风险评估里一个 `mieru` 就足以否决，
   所以优先级按"被看到的代价"排，不按工作量排。
3. **每阶段结束跑该阶段影响到的包的测试**，不要等到最后一次性验证。
4. 删除时连带删除其测试文件；不要留 skip 的测试。

验证命令（`go vet` 不可省略 —— 阶段二实测它抓到了 `go build` 漏掉的
测试辅助函数缺失）：

```bash
go build ./... && go vet ./cmd/... ./internal/...
```

```bash
go test ./internal/cage/ ./internal/workbench/ ./internal/managedproxy/ ./cmd/...
```

前端（改动 `ui/src` 时必跑）：

```bash
npm --prefix ui ci --include=dev --no-audit --no-fund && npm run --prefix ui lint && npm run --prefix ui test && npm run --prefix ui build
```

> **跑 CLI 冒烟前先确认隔离**：环境变量是 `CLAUDE_CAGE_CONFIG`，不是 `CAGE_CONFIG`。
> 写错会落到 `~/.claude-cage/` 的真实 profile 上。

---

## 进度

| 阶段 | 状态 | 实测 |
|---|---|---|
| 一 TLS ClientHello 分段 | ✅ 完成 | 删 ~300 行；修复 1 处自造回归 |
| 二 客户端目录扫描器 | ✅ 完成 | 删 3,120 行 + UI + 文档 + 350 个 locale 键 |
| 三 协议集 13→4 | ✅ 完成 | 删 3,840 行；修 1 处自造 API 契约问题 |
| 四 地理策略 + 检查项 | ✅ 完成 | 删 6,739 行；修 1 处改名遗留 |
| 四补 时区/语言随出口同步 | ✅ 完成 | 删 534 行；修 1 处阶段四自造缺陷 |
| 五 账号轮换 | ✅ 完成 | 删 3,892 行；纠正计划里 3 处误判 |
| 六 移动端（可选） | 待办 | — |

一～五阶段合计：192 文件，+215 / −19,575 行。
静态验证：`go test ./...` 全过 · `go vet ./...` 干净 · eslint 干净 ·
前端 523 个单测全过 · `npm run build` 通过（22 项资源校验）·
CLI 冒烟（version / help / init / agent capabilities，102 个 operations）通过 ·
文档相对链接 0 失效。

端到端验证见下一节。**仍未验证**：启动虚拟机、真实代理节点的完整链路、
`network.check` 的 11 项隔离检查 —— 需要真实节点与 VM，只能在本机做。

⚠️ 阶段三起会改配置结构与检查项契约（`SafetyPolicyVersion` 升版），
升级到改造版会使既有安全报告失效、需要重新检测。已有 profile 的用户要有迁移说明。

---

## 端到端验证（真实运行的服务）

2026-12-23，阶段三 / 四 / 四补 全部落地后做的一次。做法：建隔离 profile
（`WARDEN_CONFIG` 指向 scratchpad 下的 `config.json`，**不是**目录）→
`warden serve` → `account.create` → 经 `warden agent request` / `call`
走真实 HTTP 处理器，不是读代码。

| # | 验证项 | 结果 |
|---|---|---|
| 1 | 协议集收缩 | 导入 2 个保留协议 + 10 个已删协议 → 真实服务「已导入 2 个节点，跳过 10 个」 |
| 2 | 不回显来源协议串 | 10 个跳过项的 `type` 字段**全为空**，`reason` 只有统一的新文案 |
| 3 | 地区策略可配置 | `CN` / `RU` / `IR` / `US` / `PL` 逐个 `settings.patch`，**全部接受** |
| 4 | 网段库未进二进制 | `strings` 查 4 个已知大陆网段，各 **0 次**（旧版内嵌 6204 条） |
| 5 | 策略版本与检查项 | 二进制含 `warden-safety/4` ×1、`network_posture` ×1；`warden-safety/3` 与 `exit_consistency` 各 **0 次** |
| 6 | 自动同步已消失 | `/api/settings` 18 个键，四个 `auto_*` / `suggested_*` 字段全不在；落盘的 `workbench.json` 同样没有 |
| 7 | UI 手动项常显 | 服务投送的前端包里两个"跟随出口"开关标签 **0 次**，"系统时区"/"系统语言"/"网页首选语言"各 1 次 |
| 8 | 地区列表完整 | 包里的 ISO 列表解出**正好 249 个**，`CN` `RU` `IR` `KP` `SY` `CU` `TW` `HK` `MO` 都在 |
| 9 | i18n 缺陷已修 | 英文词表资源中 `出口符合网络策略 → "The exit matches the network policy"`，不含中文；旧标签与已删检查项都已不在词表 |
| 10 | fail-closed | 未选节点 `network_open: False`；选中后 `warden check` 失败（假域名），`network_open` 仍 **False** |

**第 10 项的错误分类**：`node.resolve.unavailable`，消息明确写"外网保持关闭"、
"MarchWarden 不会改用系统 DNS"，**不含任何已删协议的字样** —— 说明
`dial_failure.go` 保留的分类逻辑没被改坏。

### 阶段五的端到端验证（2026-12-23）

同样的做法：隔离 profile → `warden serve` → `account.create` →
经 `warden agent` 走真实处理器。

| # | 验证项 | 结果 |
|---|---|---|
| 1 | 账号面板字段 | 真实 `/api/claude-accounts` 只返回 `accounts` / `default_account` / `detection_status`；8 个轮换字段（scheduling、usage_panel_running、quota、handoff_group、usage_status…）**全部消失** |
| 2 | API 边界 | `auto_handoff` 被真实服务以 `请求格式无效：不支持字段 "auto_handoff"` 拒绝（HTTP 400）；`handoff_group` / `scheduling` 作为 `Unknown input field` 拒绝 |
| 3 | 前端资源 | 服务实际投送的 11 个 js 资源里，10 条轮换文案（自动选择账号、额度用尽后自动接续、用其他账号继续、接续分组、均衡分配…）**全为 0**，而"添加账号""账号设置""加入账号列表"仍在 |
| 4 | 多账户管理 | 写入 2 个具名账号的名册，面板完整读回编号、名称、邮箱、状态、启用位，且无额度/调度/接续字段 |

**修掉一处本次验证才发现的残留**：agent 的两条操作描述仍对外宣称
`claude-accounts.get` 读"quotas, scheduling"、`claude-accounts.change` 支持
"scheduling, refresh"动作 —— 与阶段三的 `reality_mlkem` 同类的契约问题，
只有跑真实接口才会暴露。

**清掉 48 个轮换相关的孤儿词表键**。它们不在任何组件里，只存在于构建出的
英文词表中。这次用的是项目自己 `interface-language.test.mjs` 的扫描逻辑
（递归 `ui/src`、含 `backendMessageKeys` / `tailnetText` / `errorText`），
而不是上次那个漏掉子目录的 `cat ui/src/*.jsx`。词表里另有约 1,230 个
历史孤儿键，非本次改动造成，未动。

**第一轮的 0 是假的**：只抓了 302 KB 的入口包，账号面板那块根本没在里面，
11 个"0 次"什么也没证明。加了"应当存在的字符串"做对照才发现。
**教训：残留检查必须带阳性对照。**

**未验证**：虚拟机未启动，所以账号动作层面（`scheduling` 等已删动作是否
返回"未知操作"）无法与"环境未就绪"区分 —— 处理器先检查环境状态。
冒烟脚本仍未运行（本机无 Playwright）。

### 验证方法本身的两次失误

- 第一版"协议名是否被回显"的检查把**节点名**当成了协议名（fixture 故意命名为
  `gone-vless`，脚本又把 `gone-` 前缀去掉），误报 9 项"回显了"。
  节点名本来就该回显——用户靠它认出是哪个节点被跳过。重做后只看
  `type` 与 `reason` 字段。
- `ss` 的命中是两字母针匹配到了 `ssh` 里的 `ss`。短关键词做残留检查要加词界。

### 几个踩过的环境细节

- `WARDEN_CONFIG` 是 **config.json 的文件路径**（默认 `$HOME/.warden/config.json`），
  不是 profile 目录；profile 目录是它的父目录。预先 `mkdir` 该路径会让
  `warden init` 的原子创建失败。
- 工作台的 Host 必须是 `localhost:<port>`，`127.0.0.1:<port>` 会被
  `desktopclient/routes.go` 以 `Host refused` 403 拒绝。
- 浏览器会话 token（`Listener.Session`）**只在进程内存里，从不落盘**，
  `control.json` 里的 `Token` 是给 agent/CLI 接口的 Bearer。
  所以界面只能由桌面应用打开；用 `warden agent` 驱动是可行的替代。
- Playwright 未安装（装它要下载浏览器），所以 UI 部分是从**服务实际投送的
  构建产物**里验的，不是点出来的。压缩后字符串用反引号，按双引号搜会漏。

### 卫生

隔离 profile（含测试账户凭据）与全部临时文件已删，`serve` 进程已停、
端口已释放。用户真实 profile 未动：`~/.warden` 不存在，
`~/.claude-cage` 在验证窗口内无改动。

---

## 阶段一：TLS ClientHello 分段（最优先）

**理由**：定位矛盾最严重。卖"帮企业控制 agent 网络"的产品不能内置挫败网络检测的开关。

| 项目 | 数据 |
|---|---|
| 引用总数 | 48 处 / 9 文件 |
| 测试钉住 | 1 个测试文件 |
| 耦合 | 低，开关式 |

删除清单：

- `internal/cage/tls_split_conn.go`
- `internal/cage/tls_split_conn_test.go`
- `internal/cage/config.go` — `TLSClientHelloSplit` 字段、`loadTLSClientHelloSplit()`
- `internal/cage/egress.go` — `splitClientHello` 字段、`wrapConn()` 的分支
- `internal/cage/profile.go` — `Fingerprint()` 里的 `tls_client_hello_split=1`
- `internal/controlapi/settings.go` — 对应设置项
- `internal/workbench/server.go` / `settings.go` — 读写该偏好
- `ui/src/settings.jsx` — 界面开关
- 全仓库搜索并删除提示文案里的「TLS ClientHello 分段传输兼容模式」
  （主要在 `internal/cage/gate_probe.go`，4 处长文案）

⚠️ `Fingerprint()` 改动会使所有既有安全报告失效 —— 这是预期行为（配置变更即撤销授权）。

验证：`go test ./internal/cage/ ./internal/workbench/ ./internal/controlapi/`

---

## 阶段二：客户端目录扫描器

**理由**：机制中性（导入配置文件），目标清单不中性（15+ 个消费级客户端目录）。

| 项目 | 数据 |
|---|---|
| 包体量 | 3,120 行 |
| 非测试 importer | **1 个**（`internal/workbench/proxy_import.go`） |
| 测试钉住 | 4 个测试文件 |

这是整个计划里最干净的一刀。

删除清单：

- `internal/proxyimport/` 整个包
- `internal/workbench/proxy_import.go` 中调用 `proxyimport.Discover` / `Scan` 的部分
- `internal/workbench/proxy_local_config_test.go`
- UI：`ui/src/local-config-import.jsx` / `.css`，以及"本机列表"相关界面
- API 路由：`/api/proxy/local-configs`（`server.go`）

**保留**：从文件/粘贴导入 Clash YAML 的路径（`managedproxy.Parse`），
这条是中性的，企业导入 PAC / 代理配置要用。

验证：`go test ./internal/workbench/ ./internal/managedproxy/`

---

## 阶段三：协议集收缩 ✅

**理由**：13 个协议里 9 个在企业网络中无正当用途。

原先（`internal/managedproxy/import.go`）13 个协议，现为 4 个：

```
http socks5 ssh wireguard
```

### 实际删除

| 项 | 行数 |
|---|---|
| `sharelink.go` + test（分享链接解析） | |
| `quantumult.go` + test | |
| `ech.go` + test | 三项合计 1,712 |
| `protocol_core_test.go`、`websocket_test.go`、`websocket_core_test.go` | 756 |
| `dial_failure_core_test.go` | 212 |
| `compatibility_test.go`（其中边界测试已抢救，见下） | 199 |
| `ui/scripts/proxy-reality-smoke.mjs` | 92 |
| 协议归一化函数 7 个 + REALITY 字段链路 | 散落 |

共 29 文件，+182 / −3,882 行。

### 抢救与修正

- **`TestImportBoundaryRecognizesCoreKeyVariants` 已抢救**到
  `import_boundary_test.go`。它整份建在 `type: http` 上，测的是 `unsafeOption`
  对键名变体（`INTERFACE-NAME` / `CA` / `PRIVATE_KEY` / `DIALER_PROXY`）的识别 ——
  属于保留功能，误删在先，已恢复。教训：按文件删测试前先数清里面有几个 `func Test`。
- **`TestImportNamesClientOnlyNinjaNodes` 改写**为
  `TestImportNeverEchoesAnUnsupportedProtocolName`。原测试（`#790`）守的是
  "只有固定已知名字会被回显为 type"；删掉 `clientOnlyTypes` /
  `unsupportedCoreTypes` 后该属性变强（任何来源协议名都不回显），测试按更强的
  版本重写，并加了一条敌意 payload 用例。
- **`subscriptionNoticeLabel` 的 `1.1.1.1` 分支已删**：它必须靠
  `type == "vless"` 加显式 `tls: false` 做判别（真实 CDN 节点也用 1.1.1.1:443），
  VLESS 移除后这条启发式没有安全判据。占位节点识别收窄到 `8.8.8.8:8`。
- **修复一处自造的 API 契约问题**：`desktopclient/agent.go` 的 `edit-node`
  仍对外声明接受 `reality_mlkem`，而 workbench 处理器已拒绝该字段。
  agent 调用会拿到"不支持字段"。已一并去掉。
- **UI 文案**：6 处仍在让用户"粘贴 v2rayN 分享链接"，已改为只提
  Clash/Mihomo YAML，`en.json` 同步改键。

### 已知保留项（有意不动）

`dial_failure.go`（22 处）与 `gate_probe.go`（28 处）仍保留 REALITY /
hysteria / anyTLS 的**日志分类**分支。它们与路由推断逻辑（`hysteriaTCP` map、
`anyTLS` 标志、peer 检测）交织，而这些协议已无法导入，分支不可达。
选择记为残留而不做深度手术 —— 改动面大且难以快速复验。
`diagnostics/redact.go` 的脱敏正则一并保留：旧日志仍需脱敏。

### 验证

`go vet ./...` 干净 · Go 根模块与 `shared/` 模块 0 失败 ·
eslint 干净 · 前端 522 个单测全过。

---

## 阶段四：地理策略 + 检查项语义 ✅

**理由**：`exit_consistency` 检查项依赖 `CheckExitCountry`，两者耦合，分开改会留下
不一致的中间状态。

### 4a. 内嵌网段库已删

| 删除项 | 规模 |
|---|---|
| `internal/exitpolicy/data/`（`mainland-ipv4.txt` 6,204 条网段 + 第三方 MIT 许可） | 96 KB |
| `internal/exitpolicy/country.go` + `country_test.go` | 5,710 字节 |
| `scripts/update-exit-country-list.mjs`（维护该列表） | |
| `THIRD_PARTY_LICENSES` / `scripts/licenses` 中该列表的署名 | |

**关键区分**：`CheckExitCountry` 原本做两件事 —— 判定大陆（不中性）与**校验出口证据**
（中性且必需）。拆分后保留后者为 `CheckExitEvidence`（`evidence.go`）：校验是否为
公网 IPv4、国家信息是否属于同一地址、代码是否可解析。

它**永不返回 `Failed`**。证据缺失或不可用一律是 `Unknown`，门禁保持关闭 ——
MarchWarden 无法确认网络环境就不放行。只有已配置的策略才产生 `Failed`。
这正是"侦测到网络环境不符合定义范围就不允许访问"的实现形态。

`internal/exitpolicy` 的其余部分**本就中性可配置**（`Mode` static/dynamic ×
`Scope` any/country/region/city），无需改造。

### 4b. 检查项换语义

- `exit_consistency` → **`network_posture`**（"出口符合网络策略"）。
  语义不变：终端、浏览器与宿主观测到同一出口，且符合已保存的出口规则。
- `SafetyPolicyVersion` `warden-safety/3` → **`warden-safety/4`**。
  升级后旧报告不再授权，门禁关闭直至重新检测 —— 预期的 fail-closed 行为。
- `proxy_transport` / `dns_transport` / `guest_settings` / `browser_settings`
  **全部保留**。复核后确认：前两者验证流量确实走指定代理与 DNS，属出口控制本身；
  后两者断言的是"**符合已应用配置**"，即环境处于运维声明的状态，对企业方向有用。
  计划原先写"降为非 critical"，复核后判断无需降级。

### 4c. UI 的地理策略

国家建议列表原为写死的 20 个且**不含 CN**（却列了 TW/HK/MO）。
扩为完整的 249 个 ISO 3166-1 alpha-2 代码，按本地化名称排序。
该字段本就是可输入的 `InlineSelect editable`，任何代码本来就能手输；
问题在建议列表本身偏向。冒烟断言从"CN 必须不出现"翻转为"CN 必须出现"。

### 测试处置

| 测试 | 处置 |
|---|---|
| `country_test.go` 4 个测试 | 2 个纯属大陆判定 → 删；2 个（初始基准、国家证据）→ 改写进 `evidence_test.go` |
| `exit_country_test.go` 7 个测试 | 5 个中性门禁机制 → 原样保留；2 个改为按已配置策略判定 |
| `network_recovery_test.go` | 删 `mainland location` / `mainland range` 两个条件；`outside country` 已覆盖策略违规 |
| `exit_policy_draft_test.go` | 删"大陆静态 IP 即便离线草稿也拒绝"子测试 |
| 6 处 `exit_consistency` 字面量 | 改名 |

### 过程中发现

- **测试抓住了我自己写错的 fixture**：`BindMissing` 拿同一个观测自检，
  "国家属于另一地址"在那里结构上不可能出现。
- **配置指纹的保护机制**：改 `cfg.ExitPolicy` 会改变指纹，门禁因此忽略该次观测
  （"旧观测不能撤销新授权"）。所以策略违规的集成覆盖放在
  `network_recovery_test.go`，它能在配置落盘前设好策略。
- **修掉一处改名遗留**：`scripts/licenses` 里"agent-vm is MIT licensed"描述的是
  本项目，应作 MarchWarden。`agent-vm` 同时是上游项目名（`sylvinus/agent-vm`），
  README 中的署名是正当的必须保留 —— `AGENT_VM_*` 改名待办要区分二者。

### 验证

`go vet ./...` 干净 · Go 两个模块 0 失败 · eslint 干净 · 前端 522 个单测全过 ·
`npm run build` 通过（22 项资源校验）· CLI 冒烟：102 个 operations，
`proxy.edit-node` 恰为 `id node_id server server_port`，无 reality 相关操作。

---

## 阶段四补：删除时区/语言随出口自动同步 ✅

**为什么推翻原判断**：本计划原先写"时区/语言随出口同步，保留，本身中性"。
读完 `internal/workbench/region.go` 后认定该判断有误。

运维设定一个时区是中性的。但 `autoRegionSettings` 把客机时区**按出口节点的
地理位置自动推导**，`accountRegionOverrides` 还能按账号逐节点覆盖浏览器语言，
`AutoTimezone` / `AutoLanguage` 默认都开。这个功能只有一个用途：消除本会
暴露代理使用的指纹不一致。企业控制 agent 出口，要的是公司的钟，不是
跟着当前节点走的钟。

### 删除

| 项 | 说明 |
|---|---|
| `internal/workbench/region.go` + `region_test.go` | 整份：`autoRegionSettings`、`accountRegionOverrides`、`languageSuggestion`、`regionLanguage`（40 个地区的语言默认值）、`accountLanguagePattern` |
| `Preferences.AutoTimezone` / `AutoLanguage` | 偏好开关及其控制接口、状态发布、补丁字段 |
| `Location.SuggestedLocale` / `SuggestedBrowserLanguage` | 按国家推导的语言建议 |
| `language_suggestion` 检查项 | "当前地区没有可用的自动语言建议" |
| `syncTimezone` 参数 | 随之失效，从 `startEnvironment` / `startEnvironmentDisk` / `hookStartEnv` / `deviceReset.startEnv` 全链路移除 |
| UI 两个开关 | 时区与语言卡片的"跟随出口"开关，手动选择器转为常显 |

共 42 文件，+128 / −534 行。

### 发现

- **`accountRegionOverrides` 在生产代码里零调用者**，只有测试在用 ——
  按账号逐节点覆盖时区语言早已是死代码。
- **修掉一处阶段四自造的用户可见缺陷**：阶段四把展示标签从
  "出口符合已保存规则"改成"出口符合网络策略"，却没更新前端的
  `backendMessageKeys`，导致新标签在英文界面下显示中文。
  已有的词表覆盖测试没抓住，因为它只检查**旧**标签还有译文 ——
  列表与词表彼此一致，但双双落后于 Go 源码。
  **新增 `backend-message.test.mjs` 的漂移测试**：直接从
  `internal/workbench/safety.go` 读取检查项标题，断言每条都登记在
  `backendMessageKeys` 中。已验证该测试在故意改名时失败、还原后通过。
- **`internal/warden/safety.go` 的 5 条标题未登记翻译**
  （`代理连接`、`DNS 解析`、`项目目录共享`、`宿主管理接口隔离`、`代理故障断网`）。
  它们进的是错误消息模板而非展示清单，属**先前就存在**的 i18n 缺口，
  不在本次改动范围内，记此备查。
- **`warden.LoadNodeLocation` 失去最后一个读取方**。`saveNodeLocation` 的
  写入侧来自账号轮换，阶段五会整体删掉 `account_egress.go`，
  故不在将被删除的文件里来回改动，记为与阶段五绑定的残留。

### 保留

`internal/transfermeta`（传输文件时清除时区、国家等地域元数据）与自动同步无关，
是中性的隐私功能。`settings.jsx` 的 `check` / `probe` / `currentLoc` 仍由
出口检测控件使用，非死代码。

### 验证

`go vet ./...` 干净 · Go 两个模块 0 失败 · eslint 干净 · 前端 523 个单测全过
（新增 1 个）· `npm run build` 通过 · 文档相对链接 0 失效 · CLI 冒烟：
102 个 operations，`auto_timezone` / `auto_language` / `suggested_locale`
各出现 0 次。

---

## 阶段五：账号轮换 ✅

**理由**：席位管理中性，但"同一会话切换账号接续历史"是轮换。

### 轮换由四件事组成，全部移除

| 项 | 证据 |
|---|---|
| **按额度轮转分配** | `pickClaudeAccount` 的注释："从上次分配的下一个账号开始；在合格账号中优先选活跃会话少的，然后选已知剩余额度窗口最大的"。连同 `allocateClaudeAccount`、`claudeScheduling`（balanced/sequential）、`readClaudeGuestQuotas`、项目亲和一并删除 |
| **跨账号接续会话** | `claude_switch.go` 整份（532 行）。`maybeSwitchClaudeAccount` 会在当前账号触顶时把**运行中的会话**挪到同组里还有余额的账号 |
| **逐账号额度轮询** | `claude_accounts_usage.go`（305 行）、`claudeQuota` / `claudeWindow`、`headroom`（读服务商的 5 小时 / 7 天限额窗口剩余百分比）、`mergeQuota` |
| **`HandoffGroup`** | 授权跨账号转移的分组，及其 UI 表单与 API 字段 |

共 44 文件，+215 / −3,892 行（含文档）。

### 计划里三处误判，已纠正

- **`account_epoch.go` 只有 5 行**，是"防止操作从后续解锁窃取权限"的安全机制，
  与轮换无关。计划写"评估后删或改" —— **整份保留**。按文件名判断是错的。
- **`account_recovery.go` 整份是恢复密钥与重置口令**，里面没有"换账号接续"。
  计划写"保留恢复，删换账号接续" —— **整份保留**。
- **`token_usage.go` / `token_usage.py`（642 行）读的是本机自有的用量计数**
  （`~/.local/share/workbench` 下的会话文件，像 ccusage），**不参与账号选择**
  （已验证）。计划写"删" —— **保留**：运维知道自己花了多少 Token 是正当需要。

### 保留

具名多账户及其显式选择、登录登出、按账号的 profile 隔离、重复身份检测、
身份变更报告（标为 changed 而非静默改绑）、账号列表顺序（降为显示顺序）。

### 发现

- **`accountRegionOverrides` 在生产代码里零调用者**，只有测试在用 ——
  按账号逐节点覆盖时区语言早已是死代码（阶段四补已删其读取方）。
- **按账号设置代理路由已被 `errUnsupportedAccountNetwork` 拒绝**，
  `ProxyNodeID` 上游注释写着"仅保留在磁盘上，所有客户端继承环境网络"。
  删它属死代码清理不属中性化，**不在本阶段范围**，记备查。
- **显式选择不做实时探测**（`codeSelection` 把验证留给启动器）。
  原测试里"选择已消失的默认身份会失败"这条，是 `auto` 路径独有的性质；
  改写后由面板的探测承担，并把"失败的实时检查应报告为 unavailable"
  拆成独立测试 `TestClaudeDefaultDetectionReportsAFailedLiveCheck`。

### 过程中两次自造失误

- 用简单的 `cat ui/src/*.jsx` 扫描判定"孤儿词条"，误删 **667 个** en.json 键 ——
  该扫描没覆盖 `ui/src/mobile-cli/`、`backendMessageKeys`、移动端词表。
  已还原，只补新增的 10 条译文。**教训与阶段四补的 `sort_keys` 同类：
  改词表前先确认扫描覆盖面。**
- `ui/src/mobile-cli/` 子目录没被 `ui/src/*.jsx` 扫到，漏删一处
  `SessionAccount` 引用，`npm run build` 报 UNRESOLVED_IMPORT 才发现。

### 已知残留

冒烟脚本里还有若干 mock 响应带 `scheduling` / `switch_policy` 字段（UI 会忽略，
惰性），以及 `account-privacy-smoke.mjs` 两处指向已删会话换账号界面的定位。
本机没有 Playwright（装它要下载浏览器），**这些脚本未运行**，
需要在有 Playwright 的机器上重跑。`docs/releases/` 为历史记录，不改写。

### 验证

`go vet ./...` 干净 · Go 两个模块 0 失败 · eslint 干净 ·
前端 523 个单测全过 · `npm run build` 通过（22 项资源校验）·
文档相对链接 0 失效。

---

## 阶段六：移动端（可选，风险最高，放最后）

**理由**：不是合规问题，是维护成本问题。企业场景用不上。

| 项目 | 数据 |
|---|---|
| 体量 | 7,331 行 |
| 测试钉住 | **22 个测试文件** ← 全计划最高 |
| workbench 内耦合 | `mobile_*.go` 多个文件 + `notifications.go` + `settings.go` |

- `mobile/`（android + ios + bindings）
- `internal/mobilelink/`
- `cmd/cage-mobile-link/`
- `internal/workbench/mobile_*.go`（约 6 个非测试文件）
- `notifications.go` / `settings.go` 中的手机相关部分
- UI：`ui/src/mobile-*.jsx` / `mobile-pair-settings.jsx` / `ui/mobile.html`

⚠️ 这一步耦合最广，**确认企业版确实不需要再做**。如果不确定，先跳过 ——
它不影响合规定位。

验证：`go build ./... && go test ./internal/workbench/ ./cmd/...`

---

## 阶段七：中性化改绑定（不删代码）

| 现状 | 改成 |
|---|---|
| `accountBrowserClaudePage = "https://claude.ai/"`（`account_browser.go:17`） | 可配置的默认首页 |
| `account_browser.go` / `account_device.go` 围绕 Claude 账号生命周期 | 通用 identity profile |
| 时区/语言随出口同步 | ~~保留，本身中性~~ → **已删除**，判断有误，见阶段四补 |
| `cli.Command = "claude-cage"` 等品牌字符串 | 新产品名 |
| 15 种语言 README | 砍到英文 + 中文，重写叙事 |
| 文案中的「封号」「指纹」「出口 IP」 | posture / egress control / allowlist |

---

## 新增（删完之后要补的）

删除是减法，产品要靠这些立住：

### N1. 出口白名单 UI（后端已存在）

`internal/netguard` 已实现策略文件格式：

```
allow 192.168.1.0/24
allow 10.0.0.5:8080
domain github.com
```

有 `domain` 条目时只有列出的域名可达，其余全拒 —— 这就是 fail-closed 白名单。

要做的：工作台界面、策略热加载、拒绝事件的可视化（`GateCounters` 已有计数）。

### N2. 网络环境符合性（posture）

复用 `locationProbeGate` + `probeEnvironmentLocation` + `ExitPolicy.Evaluate` 的形状，
把判定维度从"出口国家"换成：

- 出口 IP 是否在管理员定义的企业网段内
- 内网 DNS 是否可解析
- 企业网关 / 内部服务是否可达

不符即不放行（`closeProxyGate`）。企业术语对应 **conditional access / named location /
device posture**。

### N3. 出站审计导出

`SafetyReport` 已是签名凭证的形状（policy 版本 + runID + 配置指纹 + 逐项证据 +
时间戳 + 24h 有效期）。要做：

- `cage attest --export` 导出报告
- `cage verify <report>` 离线验证
- OTel / CEF 格式往 SIEM 发（`internal/diagnostics` 有基础，已带 `Redact()`）

### N4. 企业接入（后续）

OIDC / SAML · MDM 可下发的托管策略 · 多租户策略服务器。

---

## 工作量与风险

| 阶段 | 删除行数（约） | 风险 |
|---|---|---|
| 一 TLS 分段 | 300 | 低 |
| 二 扫描器 | 3,120 | **极低**（单一 importer） |
| 三 协议集 | 1,137+ | 中（协议归一化散落） |
| 四 地理策略+检查项 | 1,200 | 中（8 个测试文件要改） |
| 五 账号轮换 | 1,446 | 低 |
| 六 移动端 | 7,331 | **高**（22 个测试文件） |

一到五合计约 **7,200 行**，加阶段六约 **1.45 万行**。
`internal/managedproxy` 余下的部分（HTTP/SOCKS5/WireGuard 路径）保留。

---

## 不能折中的一条

一级清单（阶段一到四）里**任何一项留着，整个企业定位都不成立**。
评估人员只需要看到一个 `mieru`、一个内嵌国家网段库、或一个 ClientHello 分段开关，
就会把整个产品归类为规避工具。这件事没有部分通过。
