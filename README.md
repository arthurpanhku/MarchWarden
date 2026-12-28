<div align="center">

<img src="assets/warden-logo.svg" alt="" width="88" />

<h1>MarchWarden</h1>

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

MarchWarden runs the agent in a Debian environment on your own machine and takes over the
one thing isolation leaves open: **where its traffic may go, and whether you can prove
afterwards what left.**

*A marchwarden was the officer who kept a march — a border — deciding what crossed it and
keeping the record.*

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
commands, screen, input, network — and calls can be approved before they run. In block mode, writes to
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
- **Supports block and monitor modes** — block is the default: unlisted destinations
  are refused. Monitor records destination-policy deviations while allowing public traffic
  through an authorized gate. Both direct and proxy exits apply the same local policy.
- **Fails closed.** Public UDP, IPv6 and ICMP have no path out. Connections back to the
  host, to your LAN, or to other environments are refused.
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
while the report still authorizes it. Any change to the applied runtime configuration revokes it
immediately and drops connections in flight.

What the gate decided is kept where you can read it, in the workbench and from
`warden egress`. A destination seen again is counted rather than repeated, so a
noisy one cannot push the rest of the record out.

Network records distinguish admission, monitor findings, transport connections and DNS
results. Allowed means admission only; a connected transport does not prove application
data was sent. Existing profiles now default to a closed destination allowlist. Configure
required destinations or explicitly select monitor mode before running online tasks.
On a running, authorized environment built from this source, use `warden egress mode block` or `warden egress mode monitor` on the host. Switching briefly interrupts networking for fresh checks and keeps the VM running.
See [mode configuration and upgrade notes](docs/p0-security-controls.md) (Chinese).

<p align="center">
<img src="assets/warden-gate-record.png" alt="The MarchWarden workbench showing the gate record: a Refused table listing three destinations with the rule that stopped each one, and an Allowed table listing policy decisions, without proving a successful connection." width="760" />
</p>

## Install

macOS 14+ (Apple Silicon and Intel) · Windows 10 22H2 / 11 x64 · Debian 12 /
Ubuntu 22.04 / 24.04 x86_64. Windows ARM64 is not supported.

On Debian or Ubuntu x86_64, install the published package. Take
`Warden-<version>-linux-amd64.deb` and `SHA256SUMS` from
[Releases](https://github.com/arthurpanhku/MarchWarden/releases), check the digest of the
`.deb` against that file, then:

```bash
sudo apt install ./Warden-<version>-linux-amd64.deb
```

macOS and Windows have no published package. Build it yourself on macOS — one line, from
nothing to an app you can open:

```bash
git clone https://github.com/arthurpanhku/MarchWarden.git && cd MarchWarden && bash scripts/build-app.sh --install
```

That installs `Warden.app` into `~/Applications`. The build signs it ad hoc, and a locally
built app carries no quarantine attribute, so it opens without any developer certificate —
the thing this project does not have yet. Needs Go 1.26, Node.js ^20.19 || >=22.12,
[`uv`](https://docs.astral.sh/uv/) and the Xcode command line tools; the script checks for
each and says what is missing.

On Linux run `bash scripts/build-linux.sh`, on Windows `pwsh -File scripts/build-windows.ps1`.
`make` on its own builds only the `warden` CLI:

```bash
make && warden init && warden up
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
- MarchWarden drives Claude Code and Claude Desktop, products of Anthropic. MarchWarden is an
  independent community project with no affiliation to Anthropic.

## Status

MarchWarden is a fork of [Claude Cage](https://github.com/Lee-xeo/Claude-Cage), repositioned
from personal use toward auditable, policy-controlled agent operation. The [latest release](https://github.com/arthurpanhku/MarchWarden/releases/latest) provides a Linux amd64 package. Signed macOS and Windows packages need developer certificates
this project does not have yet, so on those two you build it yourself.

Removed, because their purpose was to make traffic hard to identify:

- The TLS ClientHello splitting mode
- The scanner that read other proxy clients' configuration directories
- Nine of the thirteen import protocols. MarchWarden imports the four an operator can account
  for: HTTP, SOCKS5, SSH and WireGuard
- The bundled address list for one country's networks. Which countries or regions an
  environment may exit through is now the operator's configuration, and no region is on a
  built-in allow or deny list
- Deriving the environment's time zone and language from the exit node's location
- Account rotation: quota-weighted allocation across accounts, moving a live session to
  another account when one runs out, and polling each account's remaining quota

Added: **direct egress**. An environment leaves on this machine's own network, confined by
the allowlist, so MarchWarden runs without anyone supplying a proxy node. It is the default for
a new environment; routing through a node is still available when the exit region has to
be fixed.

Not done:

- The code still assumes a single agent vendor in places. Treating providers equally is
  the next structural change
- The run report is produced and checked locally, but is not yet signed, exportable, or
  shipped to a SIEM
- Identity (OIDC/SAML), MDM-delivered managed policy and a multi-tenant policy server are
  **not built**. A policy an operator can centrally own — and that the machine cannot edit
  — does not exist yet

Verified on [commit 895b4bb's CI](https://github.com/arthurpanhku/MarchWarden/actions/runs/51931206735): Linux package installation, reinstall and removal; package compatibility on Debian 12 and Ubuntu 24.04; and a real Debian VM boot with shares and basic network-policy checks. This VM test uses the generic runtime path. A local macOS ARM64 run now also passes a real Debian VM test and all 11 required MarchWarden checks in both monitor and block modes using the machine's direct egress; see [real acceptance scope](docs/p0-real-acceptance.md) (Chinese). Intel Mac VM startup, arbitrary proxy exits and clean-machine release-install acceptance still require separate evidence.

For a reproducible local protocol demonstration, run `make security-demo`; `make security-demo-live` also waits for the real authorization lease to expire in both modes. These use synthetic evidence and an echo-only loopback proxy, not a real Agent or VM. See [the demo guide](docs/security-demo.md) (Chinese).

[NEUTRALIZATION-PLAN.md](NEUTRALIZATION-PLAN.md) carries the sequence, what each phase
measured, and the judgements that were corrected along the way.

## Documentation

[Getting started](docs/getting-started.md) ·
[Network and egress](docs/guide/network.md) ·
[Plugins](docs/guide/plugins.md) ·
[Plugin spec](docs/plugins.md) ·
[Guest environment](docs/guide/guest-systems.md) ·
[Troubleshooting](docs/troubleshooting.md)

## Mascot

<div align="center">
<img src="assets/warden-mascot-portrait.jpg" alt="薇登, the MarchWarden mascot: a green-haired young woman in a cream blouse, the MarchWarden mark on her hair clip, her ribbon brooch and the cover of the ledger she is holding, with a key on a chain at her waist" width="260" />
</div>

**薇登** (Wēidēng) — the *-warden* half of the name, said in Chinese. In Chinese the
project is 关令 (guān lìng), the office of the officer who keeps a mountain pass; 薇登 is
the person who holds it. The officer at the Hangu Pass would not let Laozi through until
he left something behind, which is the same bargain this gate drives.

She keeps the gate, which is the whole job: the mark appears on her clip, on the
ribbon at her throat and on the ledger she carries, and the key hangs where she can
reach it. The ledger is the point — the gate does not only decide, it writes down
what it decided.

<div align="center">
<img src="assets/warden-mascot-sheet.jpg" alt="Full-body reference for 薇登 and three chibi poses: holding up the MarchWarden mark while a check runs, stamping a report once it passes, and a raised palm with a blocked shield when it does not" width="680" />
</div>

The three small poses are the gate's three states: **checking**, **open** once the
report is accepted, and **closed** when it is not.

The two illustrations were produced with an image model and are the project's own
character material; the marks, colours and props are MarchWarden's.

## License and attribution

MIT — see [LICENSE](LICENSE). MarchWarden derives from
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
