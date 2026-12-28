<div align="center">

<img src="assets/warden-logo.svg" alt="" width="88" />

<h1>MarchWarden · 关令</h1>

**开源的、可审计的 AI agent 运行环境，出站受控。**

[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8)](go.mod)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#安装)

[English](README.md) · 简体中文

</div>

AI 编码 agent 会读你的仓库、装依赖、跑命令、抓网页。这里面任何一步都可能夹带一条
不是你写的指令。agent 随后就会照做——用你给它的权限，经你给它的网络。

**只做隔离解决不了这件事。** 真正造成损失的情况，恰恰是通过 agent *本该拥有* 的权限发生的：
一条注入在 PR 标题、依赖的 README 或被抓取页面里的提示，让 agent 把你的源码推到别处。
域名白名单也拦不住——因为 `github.com` 必须在名单上。

MarchWarden 把 agent 跑在你自己机器上的 Debian 环境里，并接管隔离留下的那个口子：
**它的流量能去哪，以及事后你能否证明什么离开过。**

*marchwarden 是旧时的边境守备官：march 指边境地带，守备官决定谁能通过，并留下记录。*

---

## 三个主张

**1. 边界默认关闭，放行要挣来。**
外网一开始就是关的。只有当一整套边界检查全部通过、每项都留下证据，它才打开；
而且除非这份证明持续续期，它会自己关回去。**没有直连回退**——配置的链路失效时，
流量停止，而不是泄漏出去。

**2. 能力走声明过的门，不是墙上的洞。**
agent 通过一座 MCP 桥访问你的电脑：桥跑在宿主侧，只监听 loopback，每次请求要 bearer token。
每个插件声明自己需要什么——`files`、`commands`、`screen`、`input`、`network`——调用可以逐次审批。
对那些**你的机器会自己执行**的文件（`.envrc`、`.vscode/tasks.json`、`.devcontainer/devcontainer.json`）
的写入在阻断模式下会等待确认；监控模式下记录偏差后继续。

**3. 每一次获准联网都留下可核验的记录。**
放行会生成一份报告：策略版本、所属运行、获批时的配置指纹、以及每项检查的证据和时间戳。
它会过期。它的定位是**交给审计的凭证**，不是设置页的截图。

---

## 它做什么

- **在真实 Linux 环境里跑 agent**，不是命令包装层。macOS、Windows、Linux 上是同一个
  Debian 13 镜像。终端、浏览器、编辑器和 agent 自己的桌面在同一个工作台里。
- **支持阻断与监控模式**——默认阻断，未列入白名单的目的地拒绝访问；监控模式记录偏差后继续公网访问。直连与代理应用同一套本地策略，联网门禁始终生效。
- **失败即关闭。** 公网 UDP、IPv6、ICMP 没有出路。回连宿主、本地网段、其他环境一律拒绝。
- **只共享你打开的**——默认工作区和你选择的项目文件夹。宿主的 SSH 私钥、浏览器配置、
  shell 历史不会被导入。
- **宿主能力留在同意之后**——插件是声明了权限的 MCP server。
- **诊断导出前先脱敏。**

## 门槛怎么工作

```
   关闭  ──开始检查──▶  检查中  ──提交证据获准──▶  放行
    ▲                      │                        │
    └──── 证据不全 · 租约到期 · 配置变更 ────────────┘
```

**检查中**只有一个合成的诊断地址可达——足以验证链路是否通，不足以碰到任何真实主机。
**放行**是短租约，只有报告仍然授权时才续期。已应用的运行配置一旦变更，授权立即撤销，在途连接当场断开。

门禁判过的事放在你看得见的地方：工作台里有一页，命令行用 `warden egress`。同一个去向
再出现只累加次数，不重复列出，所以一个反复重试的程序挤不掉其余记录。

记录区分准入、监控偏差、连接与 DNS 结果；准入允许不代表连接成功，连接建立也不代表
业务数据已发送。既有 profile 升级后默认收紧为白名单阻断，需要配置任务依赖的目的地，
或显式选择监控模式。新版环境通过联网检查后，可在宿主机运行 `warden egress mode block` 或 `warden egress mode monitor`，切换会短暂断网并重新检查，无需重启 VM。详见[模式配置与升级说明](docs/p0-security-controls.md)。

<p align="center">
<img src="assets/warden-gate-record.png" alt="MarchWarden 工作台里的门禁记录：被拒绝的表格列出三个去向以及拦下它们的规则，放行表格是策略判定，不能证明连接成功。" width="760" />
</p>

## 安装

macOS 14+（Apple Silicon 与 Intel）· Windows 10 22H2 / 11 x64 · Debian 12 /
Ubuntu 22.04 / 24.04 x86_64。暂不支持 Windows ARM64。

Debian 或 Ubuntu 的 x86_64 可以直接装发布的包。从
[Releases](https://github.com/arthurpanhku/MarchWarden/releases) 取
`Warden-<版本>-linux-amd64.deb` 和 `SHA256SUMS`，核对 `.deb` 的摘要后执行：

```bash
sudo apt install ./Warden-<版本>-linux-amd64.deb
```

macOS 与 Windows 没有发布的安装包。在 macOS 上自己构建——一行命令，从零到一个能打开的应用：

```bash
git clone https://github.com/arthurpanhku/MarchWarden.git && cd MarchWarden && bash scripts/build-app.sh --install
```

它会把 `Warden.app` 装到 `~/Applications`。构建用的是 adhoc 签名，而本地构建的应用
不带隔离属性，因此**不需要任何开发者证书就能打开**——这恰好是本项目目前缺的东西。
需要 Go 1.26、Node.js ^20.19 || >=22.12、[`uv`](https://docs.astral.sh/uv/) 和 Xcode
命令行工具；脚本会逐项检查并指出缺哪个。

Linux 上执行 `bash scripts/build-linux.sh`，Windows 上执行
`pwsh -File scripts/build-windows.ps1`。单独的 `make` 只构建 `warden` 命令行：

```bash
make && warden init && warden up
```

配置在 `~/.warden/config.json`，可用 `WARDEN_CONFIG` 覆盖。直接运行 `warden` 查看命令总览。

## 使用前了解这些边界

- 共享项目中的修改和删除**直接影响本机原文件**，包括 Git 操作。请使用版本控制或备份，
  并核对提交结果。
- 同一份配置中的项目共用同一个 Debian 环境及其工具、账户与文件系统，**项目之间没有独立隔离**。
- 检查展示的是当前配置和采样证据。它不保证第三方服务那边的任何结果，也不能代替
  完整的虚拟化安全审计。
- MarchWarden 驱动的 Claude Code 和 Claude Desktop 是 Anthropic 的产品。
  MarchWarden 是独立社区项目，与 Anthropic 无隶属关系。

## 当前状态

MarchWarden 派生自 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage)，定位从个人自用转向
可审计、按策略管控的代理运行。[最新版本](https://github.com/arthurpanhku/MarchWarden/releases/latest)提供 Linux amd64 安装包。签名的 macOS 与 Windows 安装包需要开发者证书，本项目目前还
没有，这两个平台仍需自己构建。

已移除，因为它们的用途是让流量难以识别：

- TLS ClientHello 分段
- 读取其他代理客户端配置目录的扫描器
- 十三个导入协议中的九个。现在只导入运维能说清楚的四个：HTTP、SOCKS5、SSH、WireGuard
- 内嵌的某国网段库。环境可以从哪些国家或地区出网，现在是运维自己的配置，
  没有任何地区处在内置的放行或禁止名单上
- 按出口节点的地理位置推导环境的时区与语言
- 账号轮换：按剩余额度在账号间轮转分配、在某个账号触顶时把运行中的会话挪到另一个账号、
  以及逐账号轮询剩余额度

新增：**直连出口**。环境经本机自己的网络出网，去向由允许清单裁决，因此不需要任何人提供
代理节点就能运行。这是新环境的默认；需要固定出口地区时，仍可改回经节点出网。

尚未完成：

- 代码里仍有多处假设只有一家代理厂商。平等对待各家提供商是下一个结构性改动
- 运行报告会产出并在本地校验，但尚未签名、尚不可导出、也还没送往 SIEM
- 身份对接（OIDC/SAML）、经 MDM 下发的受管策略、多租户策略服务**都没有做**。
  一份运维可以集中持有、且本机改不了的策略，目前还不存在

已核对 [895b4bb 的三平台 CI](https://github.com/arthurpanhku/MarchWarden/actions/runs/51931206735)：Linux 安装、重装、卸载及包兼容性检查通过，真实 Debian VM 的启动、共享和基本网络策略步骤也成功。该 CI VM 测试属于通用运行路径；此外，本机 macOS ARM64 已通过真实 VM 测试，监控、阻断两种模式下的直连出口均通过 11 项必需检查，见[实机验收范围](docs/p0-real-acceptance.md)。Intel Mac VM、指定代理出口及干净机器安装包验收仍需分别补齐。

可运行 `make security-demo` 生成两种模式的合成安全演示证据；`make security-demo-live` 还会等待真实租约自然到期。详见[演示说明](docs/security-demo.md)，它们不使用真实 Agent、VM 或用户 profile。

[NEUTRALIZATION-PLAN.md](NEUTRALIZATION-PLAN.md) 记录了阶段顺序、每个阶段的实测数据，
以及过程中被纠正的判断。

## 文档

[开始使用](docs/getting-started.md) ·
[网络与出站](docs/guide/network.md) ·
[插件](docs/guide/plugins.md) ·
[插件规范](docs/plugins.md) ·
[环境说明](docs/guide/guest-systems.md) ·
[常见问题](docs/troubleshooting.md)

## 吉祥物

<div align="center">
<img src="assets/warden-mascot-portrait.jpg" alt="薇登，MarchWarden 的拟人形象：绿发少女，米白衬衫，发饰、领口缎带扣与手中账册封面上都是 MarchWarden 标志，腰间挂着一把钥匙" width="260" />
</div>

**薇登** —— 名字取自 MarchWarden 后半段 warden 的音译。

「关令」是职，薇登是人。古时守关的官称关令，函谷关那位名叫尹喜：老子西出，他不放
行，索要著述，得了五千言才开关。**凭据不足就不放行**——两千年前的守关人，做的正是
这道门禁在做的事。

她守的是那道闸口，而这就是全部工作：发饰、领口的缎带扣、手里那本账册的封面，
三处都是项目的标志，钥匙就挂在伸手可及的地方。账册才是重点——门禁不只是做判断，
它还把判断本身记下来。

<div align="center">
<img src="assets/warden-mascot-sheet.jpg" alt="薇登的全身设定图，以及三枚 Q 版状态：检查进行中举起标志、通过后在报告上盖章、不通过时举手拦下并显示拒绝盾牌" width="680" />
</div>

右边三枚小图就是门禁的三个状态：**检查中**、报告签发后的**放行**，以及没通过时的**关闭**。

两张插画由图像模型生成，作为本项目自己的角色素材；其中的标志、配色与道具都来自 MarchWarden。

## 许可与来源

MIT，见 [LICENSE](LICENSE)。MarchWarden 派生自
[Claude Cage](https://github.com/Lee-xeo/Claude-Cage)，后者派生自
[agent-vm](https://github.com/sylvinus/agent-vm)。两者的版权声明均已保留。

随附组件保留各自许可；Mihomo 作为独立可执行文件按 GPL-3.0 分发。
参阅 [NOTICE](NOTICE) · [第三方许可](THIRD_PARTY_LICENSES) ·
[noVNC](ui/vendor/novnc/LICENSE.txt)。

## 致谢

[agent-vm](https://github.com/sylvinus/agent-vm) ·
[Claude Cage](https://github.com/Lee-xeo/Claude-Cage) ·
[Lima](https://github.com/lima-vm/lima) ·
[gvisor-tap-vsock](https://github.com/containers/gvisor-tap-vsock) ·
[sshocker](https://github.com/lima-vm/sshocker) ·
[pkg/sftp](https://github.com/pkg/sftp) ·
[noVNC](https://github.com/novnc/noVNC) ·
[Mihomo](https://github.com/MetaCubeX/mihomo) ·
[code-server](https://github.com/coder/code-server)
