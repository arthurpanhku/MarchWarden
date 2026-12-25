# Use MarchWarden with an external Agent

Start with [the complete Agent guide](docs/guide/agent.md). It covers locating the installed CLI, release download and checksum verification, platform installation, accounts, proxy setup, guest installation, settings, job tracking and recovery.

Run `<installed MarchWarden CLI> agent capabilities` for the platform and confirm the JSON `protocol` and `data.operations`. If no usable CLI is found, install a compatible official release using the verified download flow, then probe again. Build from source only when the user authorizes that option. `warden agent` was introduced in the v0.1.7 series. Use the installed CLI's capabilities output to determine which operations are available. Every `agent` command returns JSON.

The Agent uses the same configuration, account checks, native operations and client preferences as the user interface. Use `agent routes` for the live HTTP route list, `agent request METHOD /api/PATH` for JSON or file operations, and `agent socket /api/PATH` for WebSocket NDJSON. Desktop configuration and selected workloads require an explicit scope and connection generation as described in the guide. Native credential operations stay inside the existing OS bridge.

Website entry points: [agent.md](https://marchwarden.arthurpanhku.me/agent.md), [llms.txt](https://marchwarden.arthurpanhku.me/llms.txt), [download helper](https://marchwarden.arthurpanhku.me/agent-bootstrap.mjs).

`AGENTS.md` contains repository contributor instructions. Product users and their agents should follow the usage guide above.
