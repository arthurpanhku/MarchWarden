# P0 实机 VM 与真实网络验收

本文记录 macOS ARM64 的实际 VM/网络验收入口及范围，不将本地合成演示当作实机证据。当前实现尚未发布新安装包。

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
