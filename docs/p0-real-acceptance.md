# P0 实机 VM 与真实网络验收

本文记录 macOS ARM64 的实际 VM/网络验收入口及范围，不将本地合成演示当作实机证据。

## 本轮环境与结果

- 基线源码：`3eb5ee926d06d20ae5597af74728d2fc009f039c`。实测 CLI 的 Go 构建信息为 `vcs.modified=false`，并记录了二进制 SHA-256。
- 2026-12-27 核对该提交的[主 CI](https://github.com/arthurpanhku/MarchWarden/actions/runs/52074080028)和[网站工作流](https://github.com/arthurpanhku/MarchWarden/actions/runs/52074079897)，两者均成功。主 CI 包含 Linux VM 测试和 macOS ARM64、Intel 构建检查。本轮新增脚本的测试结果来自本地。
- 宿主：macOS 27.2.1，ARM64，`kern.hv_support=1`；在这台 Mac 上通过 Apple Virtualization.framework 启动 Debian 13。
- 通用 VM 测试：`make test-vm` 通过，覆盖启动、共享文件读写、受保护文件拒绝、宿主/公网访问约束、迁移后重启与停止；规范入口实测约 35 秒。
- MarchWarden 产品路径：在新建的私有 profile 中安装真实环境，使用实际 `environment.start` 和 `network.check`。两个独立环境均使用本机直连出口，监控模式与阻断模式各通过 11 项必需检查；捕获状态时门禁为 open，报告与当前 Run ID、配置和授权一致。
- 非必需的 `third_party_reputation` 为 unknown：未自动查询社区评分，不记作通过，也不替代必需检查。
- 这不是代理节点验收，也没有验证 Intel Mac 的实机 VM。该机器与出口的结果不能推导为所有 macOS/Linux 环境均已验收。

| 检查 | 监控 | 阻断 |
| --- | --- | --- |
| 环境外出站约束 (`egress_policy`) | passed | passed |
| 终端检测通道 (`egress_transport`) | passed | passed |
| DNS 与解析约束 (`dns_transport`) | passed | passed |
| 系统时区与语言 (`guest_settings`) | passed | passed |
| 浏览器时区与语言 (`browser_settings`) | passed | passed |
| 共享文件与宿主私有目录 (`filesystem_boundary`) | passed | passed |
| 宿主管理接口 (`management_boundary`) | passed | passed |
| 出口故障关闭 (`fail_closed`) | passed | passed |
| UDP 出站约束 (`udp_policy`) | passed | passed |
| IPv6 出站约束 (`ipv6_policy`) | passed | passed |
| 出口符合网络策略 (`network_posture`) | passed | passed |
| 第三方 IP 信誉 (`third_party_reputation`) | unknown | unknown |

阻断模式在安装完成后停机，配置 `mode block` 与 `domain example.com` 后重新启动。上述结果验证产品的联网检查和门禁状态。两次验收结束后均已停止 VM 和控制服务。

## 普通 Agent 的白名单实测

2026-12-27，在同一台 Mac 上另建独立 Debian 13 环境，使用上述 CLI、空项目和工作台普通终端。两轮均配置 `record destinations` 和 `domain example.com`，仅将 `mode monitor` 改为 `mode block`，停机后重新启动。请求前后均核对门禁放行且授权有效。

Claude Code 2.1.358 以 UID 1000 运行。客机内的回环服务模拟模型响应，固定下发同一条 Bash 工具指令。Claude Code 实际执行 curl，使用默认 DNS 和证书验证，不跟随重定向。下表按工具返回值和宿主 DNS 准入日志对照。

| 目标 | 监控模式 | 阻断模式 |
| --- | --- | --- |
| 白名单内 `https://example.com/` | HTTP 200，`allowed` | HTTP 200，`allowed` |
| 白名单外 `https://example.org/` | HTTP 200，`would_block` | DNS 拒绝，curl 退出码 6，`blocked` |

复核时在两个模式下分别让 Agent 执行以下命令，并在对应 profile 的 `state/egress/refusals.jsonl` 中按时间、模式、完整域名和 `stage=admission` 核对。阻断轮的拒绝原因为 `not an allowed domain`。仅凭 curl 失败无法判定策略生效。

```sh
id -u
for h in example.com example.org; do
  curl -q -sS --max-time 12 -o /dev/null -w "$h http=%{http_code} " "https://$h/"
  echo "rc=$?"
done
```

该对照覆盖普通 Agent 工具的实际直连请求，未验证在线模型登录、代理出口或直接访问 IP。下方自动验收脚本只运行产品联网检查，Agent 对照需单独执行。

## 运行通用实机 VM 测试

```sh
make test-vm
```

首次会下载 Debian 镜像，需要硬件虚拟化。测试使用独立 Lima 目录和临时项目，结束时停止并删除自己创建的 VM。

macOS 的测试程序自身会被 Lima 当作 hostagent 启动，因此必须带虚拟化 entitlement。此前直接 `go test -tags e2e` 会因缺少该权限失败。新 runner 先编译测试程序，用本地 ad-hoc 身份签名并验证，再运行；Linux 不做签名。没有开发者证书也能在本机执行，不需要放宽 VM 或网络策略。

runner 会保留测试失败退出码，并拒绝将 `TestLimaBoot` 被跳过的结果解释为验收通过。只有明确执行并通过该测试才返回成功。可用 `AGENT_VM_E2E_TIMEOUT` 和 `WARDEN_VM_TEST_TIMEOUT` 分别限制启动与整个测试时长。

## 运行真实产品网络检查

准备包含前端和 VM 资源的 CLI。在 macOS 上按构建指南生成，或者仅用于本机验收：

```sh
npm run --prefix ui build
make assets
go build -o _output/p0-acceptance/warden ./cmd/warden
codesign --force --sign - --entitlements third_party/lima/vz.entitlements _output/p0-acceptance/warden
```

然后运行监控模式：

```sh
python3 scripts/real-network-acceptance.py \
  --binary _output/p0-acceptance/warden \
  --mode monitor
```

阻断模式示例：

```sh
python3 scripts/real-network-acceptance.py \
  --binary _output/p0-acceptance/warden \
  --mode block --allow-domain example.com
```

该脚本会：

1. 新建独立、短路径的临时 profile，不读取或复用默认 profile，不导入主机 Agent 凭据。
2. 创建随机密码的本地验收账户，设置 2 CPU / 4 GiB，并安装 Debian 和环境工具；不登录 Agent 服务、不打开用户项目。
3. 在监控模式下完成可信工具安装。请求阻断模式时，完整停止 VM、写入指定白名单，再启动已有环境，确保验收的是新规则。
4. 通过产品公开 Agent 接口运行完整 `network.check`，保留成功或失败的检查报告及状态。
5. 仅在 11 项必需检查均有通过证据、报告属于当前运行与配置、门禁授权仍有效且处于放行状态时记为网络通过。历史报告、缺项、重复项、unknown、过期或已暂停的门禁不能通过。
6. 停止本次创建的 VM 和控制服务。profile 与证据保留供检查；确认已停止后，可按报告中的精确路径自行清理。

首次下载与安装可能需要数分钟或更久，默认安装上限为 35 分钟。它会联系真实的镜像、工具下载、出口查询和位置服务。证据可能包含实际公网 IP、临时路径和运行标识，因此只保存在本机私有目录，**不要将整个 profile 或原始证据自动上传到公开 CI artifact**。

脚本当前验收本机直连；它没有接受代理凭据、导入现有节点或修改用户默认代理的入口。指定代理出口、不同国家/网络、Intel Mac 与 Linux 产品完整检查仍需分别执行验收。

## 证据与判定

默认输出到 `_output/p0-acceptance/network-<随机编号>/`，包括：

- `acceptance.json`：宿主、二进制指纹、模式、步骤结果、网络判定和停止结果。
- `session.json`：本次独立 profile 的位置，不包含验收密码。
- `status-final.json`：停止前捕获的实际工作台状态和当前授权。
- `safety-report.json`：产品真实生成的逐项证据，失败时也尽量保留。
- `latest-job.json`：安装/检查作业的最近状态，便于定位中断或失败。

以下 11 项均需通过：`egress_policy`、`egress_transport`、`dns_transport`、`guest_settings`、`browser_settings`、`filesystem_boundary`、`management_boundary`、`fail_closed`、`udp_policy`、`ipv6_policy`、`network_posture`。

故障关闭项由生产检查对专用诊断连接注入失败，验证实际客机终端、浏览器和 DNS 都失败且没有直连回退；它不会关闭宿主网络或停止用户的代理进程。报告不是签名审计，也不能证明任意 Agent 任务的全部行为。

## 独立代理的公网传输与撤权测试

2026-12-27 在 macOS ARM64 上启动独立 Mihomo v1.19.35，仅监听本机回环地址，末跳为 DIRECT。生产门禁通过 SOCKS5 使用该代理，代理日志可见发送到 DoH 服务和公网 HTTPS 站点的 TCP 连接。末跳与宿主共用公网出口。本测试没有向产品导入本机端口，也未验证托管节点、异地 IP 或代理内的 Agent 登录。

[代理集成测试](../internal/securitydemo/proxy_e2e_test.go)使用独立进程内的生产门禁、DNS 与拨号策略。初次授权和重新授权使用合成报告，不读取或授予真实 VM 的权限。外部解析、TLS 证书验证、HTTP 响应与 90 秒计时均为实测。

| 检查 | 监控 | 阻断 |
| --- | --- | --- |
| 白名单内 example.com | HTTP 200 | HTTP 200 |
| 白名单外 example.org | HTTP 200 | 本地拒绝，未调用上游解析 |
| 运行中变更代理配置版本 | 关闭已有隧道，拒绝新 DNS/TCP | 同左 |
| 重新授权后 90 秒未续期 | 关闭已有隧道，拒绝新 DNS/TCP | 同左 |

复测时先启动独立测试代理，将下列地址替换为其实际监听地址。测试会访问真实公网，默认使用 1.1.1.1 的 DoH 服务。未设置环境变量时用例跳过，验收须确认两个子测试均为 PASS。

```sh
WARDEN_TEST_PROXY_URL=socks5://127.0.0.1:39287 \
  go test -race -tags e2e ./internal/securitydemo -run '^TestProxyHTTPS$' -count=1 -v
```

反向验证时停止本次独立代理，再用原地址重跑。两组均在 DoH 请求处报上游不可用，未取得直连响应。这是预期的故障结果，不计入正常联网通过数。

## 运行中修改本地策略（历史基线）

后续版本已支持仅切换模式时无需重启。见[在线切换实机对照](../research/live-mode.md)和[使用方法](p0-security-controls.md)。

2026-12-27，使用上述 CLI 和单独的直连 Debian 13 VM，保持 `domain example.com` 不变。每轮均在普通终端以 UID 1000 启动新的 Claude Code 进程，用前述固定 Bash 指令访问两个域名。

| 时点 | example.com | example.org | 宿主对 example.org 的记录 |
| --- | --- | --- | --- |
| 启动时为监控模式 | 200 | 200 | monitor / would_block |
| 运行中原子替换 state/network 为阻断模式，等待 15 秒后启动探测 | 200 | 200 | monitor / would_block |
| 停止并重新启动环境，完整联网检查通过后 | 200 | DNS 拒绝，curl 退出码 6 | block / blocked |

**运行中收紧本地规则未及时生效。** 文件替换前后 Run ID、门禁代次和放行状态均未变化。新开终端仍沿用原规则。代理配置版本变更可以撤权，不能据此假设本地文件也会触发撤权。目前需要先停止环境，再修改文件并重新启动，复核实际准入记录。后续应让策略变化触发撤权和已有连接关闭，加载并验证新策略后才允许重新放行。

## 真实 VM 停止续期后的故障关闭

在上面的阻断模式环境中，完成 11 项真实联网检查后，先启动普通客机进程定时访问白名单内的 example.com，再暂停该隔离 profile 的控制进程 110 秒。VM 与 hostagent 继续运行，独立读取 Gate 状态，未改系统时间或伪造授权。每轮分别使用正常解析和预先解析的地址（curl --resolve，保留 TLS 主机名验证）。

- 到期前两条路径各 4 次 HTTP 200。租约截止时间保持不变。
- 到期后的首次请求约在截止时间后 1.65 秒，两条路径各 4 次全部失败（curl 退出码 7，无 HTTP 响应）。宿主记录 DNS 和 TCP 拒绝，同一 Run ID 下门禁代次由 8 变为 9，状态 closed，原因为“检查或监测授权已到期”。采样不能精确测量关断延迟。
- 恢复控制进程后再次执行 network.check，确认授权有效。Claude Code 复测 example.com 返回 200，example.org 被 DNS 拒绝。

本轮 VM 验证覆盖新请求。已建隧道撤销由上面的独立代理集成测试验证。控制进程暂停只适用于独立验收环境，日常环境不要用此方式切换策略。
