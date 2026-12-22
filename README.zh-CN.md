<div align="center">

<img src="assets/warden-logo.svg" alt="" width="88" />

<h1>Warden</h1>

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

Warden 把 agent 跑在你自己机器上的 Debian 环境里，并接管隔离留下的那个口子：
**它的流量能去哪，以及事后你能否证明什么离开过。**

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
的写入会被拦下来等你确认。

**3. 每一次获准联网都留下可核验的记录。**
放行会生成一份报告：策略版本、所属运行、获批时的配置指纹、以及每项检查的证据和时间戳。
它会过期。它的定位是**交给审计的凭证**，不是设置页的截图。

---

## 它做什么

- **在真实 Linux 环境里跑 agent**，不是命令包装层。macOS、Windows、Linux 上是同一个
  Debian 13 镜像。终端、浏览器、编辑器和 agent 自己的桌面在同一个工作台里。
- **按策略控制出站**——网段、主机、域名的白名单；未列出的一律拒绝，拒绝次数可见。
- **失败即关闭。** 公网 UDP、IPv6、ICMP 没有出路。回连宿主、本地网段、其他环境，
  除非你明确允许，否则一律拒绝。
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
**放行**是短租约，只有报告仍然授权时才续期。配置一旦变更，授权立即撤销，在途连接当场断开。

## 安装

macOS 14+（Apple Silicon 与 Intel）· Windows 10 22H2 / 11 x64 · Debian 12 /
Ubuntu 22.04 / 24.04 x86_64。暂不支持 Windows ARM64。

从源码构建——工作台构建需要 [`uv`](https://docs.astral.sh/uv/)：

```bash
make
```

```bash
warden init && warden up
```

配置在 `~/.warden/config.json`，可用 `WARDEN_CONFIG` 覆盖。直接运行 `warden` 查看命令总览。

## 使用前了解这些边界

- 共享项目中的修改和删除**直接影响本机原文件**，包括 Git 操作。请使用版本控制或备份，
  并核对提交结果。
- 同一份配置中的项目共用同一个 Debian 环境及其工具、账户与文件系统，**项目之间没有独立隔离**。
- 检查展示的是当前配置和采样证据。它不保证第三方服务那边的任何结果，也不能代替
  完整的虚拟化安全审计。
- Warden 驱动的 Claude Code 和 Claude Desktop 是 Anthropic 的产品。
  Warden 是独立社区项目，与 Anthropic 无隶属关系。

## 当前状态

Warden 是 [Claude Cage](https://github.com/Lee-xeo/Claude-Cage) 的 fork，正在从个人使用
转向可审计、按策略管控的 agent 运行。已完成：移除 TLS 握手分段模式、移除本机代理客户端
目录扫描器、全量改名。

进行中：

- 把代理层收缩到 HTTP / SOCKS5 / WireGuard
- 用管理员定义的网络环境符合性取代按地理位置的出口规则
- 把运行报告导出为可离线验证的凭证，并投递到 SIEM
- 平等对待各家 provider，而不是假定只有一个 agent 厂商

身份接入（OIDC/SAML）、MDM 下发的托管策略、多租户策略服务器**尚未构建**。
顺序与依赖约束见 [NEUTRALIZATION-PLAN.md](NEUTRALIZATION-PLAN.md)。

## 文档

[开始使用](docs/getting-started.md) ·
[网络与出站](docs/guide/network.md) ·
[插件](docs/guide/plugins.md) ·
[插件规范](docs/plugins.md) ·
[环境说明](docs/guide/guest-systems.md) ·
[常见问题](docs/troubleshooting.md)

## 许可与来源

MIT，见 [LICENSE](LICENSE)。Warden 派生自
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
