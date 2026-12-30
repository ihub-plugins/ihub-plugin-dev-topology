# Dev Topology plugin for ihub (Go)

Standalone pure-Go external plugin for ihub: live local service & port topology — discovers listening
TCP services and loopback links via lsof + ps, classifies services into tiers, probes latency & HTTP
status, and serves an interactive topology panel and live wall card.

独立的纯 Go 外部插件（标准库零第三方依赖），通过标准插件协议与 ihub 通信，不内嵌进宿主二进制。

## Build, test, install

```bash
make test       # unit tests with mock mode and real local TCP listener probe (no external calls)
make build      # bundle in dist/dev-topology/ (binary + manifest.json + panel/)
make install    # installs to ~/.ihub/plugins/dev-topology via ihub plugin install
```

## Endpoints

- `GET /api/dev-topology/snapshot?include_system=0&refresh=0` — nodes, edges, summary & theme
- `GET /api/dev-topology/inspect?node_id=` — node detail, reachability probe and inbound/outbound edges
- `POST /api/dev-topology/action` — `{action, node_id}`: `probe`, `open_browser`, `open_finder`, `open_terminal`, `terminate`, `force_kill` (guarded by `can_stop`)
- `GET /api/dev-topology/assets/{style.css|topology.js|app.js}` — panel static assets

Wall tile: `dev-topology.live` (live HTML canvas feed via `embed.html` + `embed.data`).

## License

MIT (Ink & Coin Studio).
