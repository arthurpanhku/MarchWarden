<div align="center">

<img src="assets/warden-logo.svg" alt="" width="88" />

<h1>Warden</h1>

**An open-source, auditable environment for running AI agents under network control.**

[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8)](go.mod)
[![Platforms](https://img.shields.io/badge/platforms-macOS%20%7C%20Windows%20%7C%20Linux-lightgrey)](#install)

English · [简体中文](README.zh-CN.md)

</div>

An AI coding agent reads your repository, installs packages, runs shell commands and
fetches web pages. Any of those steps can carry an instruction you did not write. The
agent then acts on it — with the permissions you gave it, over the network you gave it.

Isolation alone does not fix this. The damaging cases happen through access the agent
was *supposed* to have: a prompt injected into a pull-request title, a dependency's
README, or a fetched page tells the agent to push your source tree somewhere. A domain
allowlist does not stop it either, because `github.com` has to be on the list.

Warden runs the agent in a Debian environment on your own machine and takes over the
one thing isolation leaves open: **where its traffic may go, and whether you can prove
afterwards what left.**

---

## Three ideas

**1. The boundary is closed until it is earned.**
External networking starts off and stays off. It opens only when a complete set of
boundary checks has passed, each with recorded evidence, and it closes again by itself
unless that proof keeps being renewed. There is no direct-connection fallback: if the
configured route fails, traffic stops rather than leaking.

**2. Capability comes through a declared door, not a hole in the wall.**
The agent reaches your computer through an MCP bridge that runs on the host, listens on
loopback only and requires a bearer token. Each plugin declares what it needs — files,
commands, screen, input, network — and calls can be approved before they run. Writes to
files your machine executes on its own (`.envrc`, `.vscode/tasks.json`,
`.devcontainer/devcontainer.json`) are held for confirmation.

**3. Every authorized run leaves a record you can check.**
Going online produces a report: a policy version, the run it belongs to, a fingerprint
of the configuration it was granted under, and per-check evidence with timestamps. It
expires. It is meant to be the artifact you hand an auditor, not a screenshot of a
settings page.

---

## What it does

- **Runs agents in a real Linux environment**, not a shell wrapper. One Debian 13 image
  on macOS, Windows and Linux. Terminal, browser, editor and the agent's own desktop in
  a single workbench.
- **Controls egress by policy** — an allowlist of networks, hosts and domains; anything
  unlisted is refused, and denials are counted.
- **Fails closed.** Public UDP, IPv6 and ICMP have no path out. Connections back to the
  host, to your LAN, or to other environments are refused unless you allow them.
- **Shares only what you open** — the default workspace and the project folders you
  choose. Host SSH keys, browser profile and shell history are not imported.
- **Keeps host capability behind consent** via MCP plugins with declared permissions.
- **Redacts diagnostics** before they leave the machine.

## How the gate works

```
   closed  ──BeginCheck──▶  checking  ──Grant(evidence)──▶  open
     ▲                          │                             │
     └─── evidence incomplete · lease expired · config changed ┘
```

While `checking`, only a synthetic diagnostic endpoint is reachable — enough to verify
the path, not enough to reach a real host. `open` is held on a short lease, renewed only
while the report still authorizes it. Any change to the applied configuration revokes it
immediately and drops connections in flight.

## Install

macOS 14+ (Apple Silicon and Intel) · Windows 10 22H2 / 11 x64 · Debian 12 /
Ubuntu 22.04 / 24.04 x86_64. Windows ARM64 is not supported.

Build from source — the workbench build needs [`uv`](https://docs.astral.sh/uv/):

```bash
make
```

```bash
warden init && warden up
```

Configuration lives at `~/.warden/config.json`; override it with `WARDEN_CONFIG`.
Run `warden` with no arguments for the command overview.

## Know these boundaries

- Edits and deletions in a shared project change the real files on your machine, Git
  operations included. Use version control and check what was committed.
- Projects in one profile share a single Debian environment with its tools, accounts and
  filesystem. They are not isolated from each other.
- Checks report the current configuration and sampled evidence. They do not guarantee any
  outcome with a third-party service, and they do not replace a full virtualization
  security audit.
- Warden drives Claude Code and Claude Desktop, products of Anthropic. Warden is an
  independent community project with no affiliation to Anthropic.

## Status

Warden is a fork of [Claude Cage](https://github.com/Lee-xeo/Claude-Cage), being
repositioned from personal use toward auditable, policy-controlled agent operation.
Done so far: the TLS-handshake-splitting mode and the local proxy-client scanner are
removed, and the project is renamed throughout.

In progress:

- Narrowing the proxy layer to HTTP / SOCKS5 / WireGuard
- Replacing geography-based exit rules with administrator-defined network posture
- Exporting the run report as a verifiable artifact, and shipping it to a SIEM
- Treating providers equally rather than assuming a single agent vendor

Identity (OIDC/SAML), MDM-delivered managed policy and a multi-tenant policy server are
**not built**. [NEUTRALIZATION-PLAN.md](NEUTRALIZATION-PLAN.md) carries the sequence and
its constraints.

## Documentation

[Getting started](docs/getting-started.md) ·
[Network and egress](docs/guide/network.md) ·
[Plugins](docs/guide/plugins.md) ·
[Plugin spec](docs/plugins.md) ·
[Guest environment](docs/guide/guest-systems.md) ·
[Troubleshooting](docs/troubleshooting.md)

## License and attribution

MIT — see [LICENSE](LICENSE). Warden derives from
[Claude Cage](https://github.com/Lee-xeo/Claude-Cage), which derives from
[agent-vm](https://github.com/sylvinus/agent-vm). Both copyright lines are retained.

Bundled components keep their own licenses; Mihomo ships as a separate executable under
GPL-3.0. See [NOTICE](NOTICE) · [third-party licenses](THIRD_PARTY_LICENSES) ·
[noVNC](ui/vendor/novnc/LICENSE.txt).

## Acknowledgements

[agent-vm](https://github.com/sylvinus/agent-vm) ·
[Claude Cage](https://github.com/Lee-xeo/Claude-Cage) ·
[Lima](https://github.com/lima-vm/lima) ·
[gvisor-tap-vsock](https://github.com/containers/gvisor-tap-vsock) ·
[sshocker](https://github.com/lima-vm/sshocker) ·
[pkg/sftp](https://github.com/pkg/sftp) ·
[noVNC](https://github.com/novnc/noVNC) ·
[Mihomo](https://github.com/MetaCubeX/mihomo) ·
[code-server](https://github.com/coder/code-server)
