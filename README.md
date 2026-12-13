# Dev Topology (`dev-topology`)

Standalone third-party ihub plugin (`schema: 1`, `min_ihub: 0.1.0`) — a live local development service & port topology observatory for macOS.

## Features

- **Interactive Architecture Topology (`Topology` view)**: Auto-classifies listening local services into `Gateway`, `Frontend`, `Backend / API`, `Local AI`, `Data / Cache`, and `System` tiers, arranges them in a clean layered blueprint with draggable cards, and animates glowing particles along live `ESTABLISHED` loopback TCP links.
- **Port Matrix (`Ports` view)**: Fast scannable table of every listening TCP port with project attribution, `localhost` vs `LAN *` exposure indicator, active connection counts, RAM/CPU, uptime, and one-click actions.
- **Slide-Over Service Inspector**: Click any node or row to run a live TCP/HTTP latency probe, jump between connected upstream/downstream peers, inspect PID/PPID/CWD/command line, open in browser/Finder/Terminal, or safely send `SIGTERM` to dev processes (protected system PIDs are strictly blocked).
- **ihub Native Surfaces**: Live wall card (`HERO`), HTTP API (`/api/dev-topology/*`), MCP tools (`dev_topology_snapshot`, `dev_topology_port`), and CLI (`ihub dev-topology status | ports | port --port <N>`).

## Install into ihub

```bash
ihub plugin install /Users/yifeitao/Projects/ihub/ihub-plugin-dev-topology --id dev-topology --force
```

## Verify Locally

```bash
python3 scripts/verify.py
```

## License

MIT
