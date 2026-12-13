"""Dev Topology adapter (standalone third-party ihub plugin).

Local development service & port topology observatory:
- Discovers listening TCP services and live loopback connections on macOS via lsof + ps.
- Classifies processes into Gateway, Frontend, Backend, AI, Data, and System tiers.
- Renders an interactive layered architecture topology canvas + port matrix + inspector drawer.
"""

from __future__ import annotations

import importlib.util
import json
import mimetypes
import pathlib
import sys
from typing import Any

from fastapi import Body
from fastapi.responses import FileResponse, JSONResponse

from ihub.plugin_api import ToolError, clip, ok, translator

_HERE = pathlib.Path(__file__).resolve().parent
_PANEL_DIR = _HERE / "panel"


def _load_impl(name: str):
    spec = importlib.util.spec_from_file_location(f"ihub_plugin_dev_topology_{name}", _HERE / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


_SCAN_MOD = _load_impl("dev_topology_scan")
_SCANNER = _SCAN_MOD.DevTopologyScanner()
t = translator("dev-topology")

_ASSET_TYPES = {
    ".js": "text/javascript; charset=utf-8",
    ".css": "text/css; charset=utf-8",
    ".html": "text/html; charset=utf-8",
}
_ALLOWED_ASSETS = frozenset({"style.css", "topology.js", "app.js"})


# ---------------------------------------------------------------- Wall card


HERO = """<!doctype html><meta charset="utf-8">
<style>
  :root { color-scheme: dark light; }
  * { box-sizing: border-box; }
  body {
    margin: 0; padding: 2px 1px 0; color: #e8ecf1; background: transparent;
    font: 12px/1.35 system-ui, -apple-system, "PingFang SC", sans-serif;
    -webkit-font-smoothing: antialiased; overflow: hidden;
    display: flex; flex-direction: column; height: 100vh; justify-content: space-between;
  }
  body.light { color: #111827; }
  .top { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
  .hero-num { font-size: 24px; font-weight: 600; letter-spacing: -0.6px; font-variant-numeric: tabular-nums; }
  .hero-sub { font-size: 10.5px; color: #94a3b8; margin-left: 4px; }
  body.light .hero-sub, body.light .meta, body.light .sub { color: #64748b; }
  .pills { display: flex; gap: 6px; align-items: center; }
  .chip { font-size: 10.5px; padding: 2px 7px; border-radius: 99px; font-variant-numeric: tabular-nums; font-weight: 500; }
  .chip.links { background: rgba(56,189,248,.16); color: #38bdf8; }
  .chip.mem { background: rgba(167,139,250,.16); color: #c4b5fd; }
  body.light .chip.links { color: #0284c7; background: rgba(2,132,199,.12); }
  body.light .chip.mem { color: #6d28d9; background: rgba(124,58,237,.12); }
  .list { display: flex; flex-direction: column; gap: 3px; overflow: hidden; margin-top: 4px; }
  .row { display: flex; align-items: center; justify-content: space-between; gap: 6px; font-size: 11px; white-space: nowrap; }
  .left { display: flex; align-items: center; gap: 6px; min-width: 0; }
  .dot { width: 6px; height: 6px; border-radius: 50%; flex: 0 0 auto; }
  .dot.gateway { background: #f59e0b; }
  .dot.frontend { background: #38bdf8; }
  .dot.backend { background: #34d399; }
  .dot.ai { background: #c084fc; }
  .dot.data { background: #fb7185; }
  .dot.system { background: #64748b; }
  .name { overflow: hidden; text-overflow: ellipsis; font-weight: 500; }
  .meta { font: 500 10.5px ui-monospace, Menlo, monospace; color: #94a3b8; flex: 0 0 auto; }
  .sub { font-size: 11px; color: #94a3b8; }
</style>
<div class="top">
  <div>
    <span class="hero-num" id="vCount">0</span>
    <span class="hero-sub" id="lSvc"></span>
  </div>
  <div class="pills">
    <span class="chip links" id="vLinks">0</span>
    <span class="chip mem" id="vMem">0 MB</span>
  </div>
</div>
<div class="list" id="list"></div>
<script>
  const $ = (id) => document.getElementById(id)
  const paint = (msg) => {
    const d = msg.data || {}
    document.body.classList.toggle('light', msg.theme === 'light')
    const L = d.labels || {}
    $('vCount').textContent = String(d.services ?? 0)
    $('lSvc').textContent = L.services || 'Services'
    $('vLinks').textContent = `${d.edges ?? 0} ${L.links || 'Links'}`
    $('vMem').textContent = `${Math.round(d.mem || 0)} MB`

    const list = $('list')
    list.innerHTML = ''
    const items = Array.isArray(d.items) ? d.items : []
    if (!items.length) {
      const p = document.createElement('div')
      p.className = 'sub'
      p.textContent = L.empty || ''
      list.append(p)
      return
    }
    for (const it of items.slice(0, 4)) {
      const row = document.createElement('div')
      row.className = 'row'
      const left = document.createElement('span')
      left.className = 'left'
      const dot = document.createElement('span')
      dot.className = `dot ${it.tier || 'backend'}`
      const nm = document.createElement('span')
      nm.className = 'name'
      nm.textContent = it.name || ''
      left.append(dot, nm)
      const mt = document.createElement('span')
      mt.className = 'meta'
      mt.textContent = `:${it.port}`
      row.append(left, mt)
      list.append(row)
    }
  }
  addEventListener('message', (event) => {
    const msg = event.data
    if (!msg || msg.type !== 'ihub:cell') return
    paint(msg)
  })
</script>
"""


def _status() -> str:
    snap = _SCANNER.snapshot(include_system=False)
    s = snap["summary"]
    if not s["services"]:
        return t("status.empty")
    return t("status.active", services=s["services"], links=s["edges"], mem=int(round(s["total_mem_mb"])))


def _tiles() -> list[dict[str, Any]]:
    return [
        {
            "id": "dev-topology.live",
            "zone": "status",
            "order": 60,
            "title": t("tile.topo.title"),
            "source": "dev-topology:live",
            "stale_after": 60,
            "refresh": 15,
            "href": "/?tool=dev-topology",
            "group": "dev-topology",
            "critical": False,
            "enabled": True,
            "params": {},
            "fetch": _fetch_tiles,
            "span": "md",
            "page": 1,
        }
    ]


def _fetch_tiles(specs: list[dict[str, Any]]) -> dict[str, dict[str, Any]]:
    snap = _SCANNER.snapshot(include_system=False)
    s = snap["summary"]
    nodes = snap["nodes"]

    summary = (
        t("status.active", services=s["services"], links=s["edges"], mem=int(round(s["total_mem_mb"])))
        if s["services"]
        else t("tile.topo.empty")
    )
    items = [
        {
            "name": clip(n["project"] or n["label"], 20),
            "port": n["port"],
            "tier": n["tier"],
        }
        for n in nodes[:4]
    ]
    detail = [{"text": f":{n['port']} · {clip(n['project'] or n['label'], 22)} ({n['tier']})"} for n in nodes[:4]]

    payload = ok(
        clip(summary, 80),
        status="ok",
        detail=detail,
        updated_at=None,
        blocks=[
            {"label": t("tile.topo.services"), "value": str(s["services"])},
            {"label": t("tile.topo.links"), "value": str(s["edges"])},
            {"label": t("tile.topo.memory"), "value": f"{int(round(s['total_mem_mb']))} MB"},
        ],
        embed={
            "html": HERO,
            "data": {
                "services": s["services"],
                "edges": s["edges"],
                "mem": s["total_mem_mb"],
                "items": items,
                "labels": {
                    "services": t("tile.topo.services"),
                    "links": t("tile.topo.links"),
                    "empty": t("tile.topo.empty"),
                },
            },
        },
    )
    return {spec["id"]: payload for spec in specs}


TOOL_META = {
    "ready": lambda: True,
    "status": _status,
    "tiles": _tiles,
}


# ---------------------------------------------------------------- HTTP routes


def _route_snapshot(include_system: int = 0, refresh: int = 0) -> dict[str, Any]:
    return _SCANNER.snapshot(include_system=bool(include_system), force=bool(refresh))


def _route_inspect(node_id: str) -> dict[str, Any]:
    res = _SCANNER.inspect_node(node_id)
    if res is None:
        raise ToolError(t("error.node_not_found"))
    return res


def _route_action(payload: dict[str, Any] = Body(...)) -> dict[str, Any]:
    if not isinstance(payload, dict):
        raise ToolError(t("error.invalid_action"))
    action = str(payload.get("action") or "").strip()
    node_id = str(payload.get("node_id") or "").strip()
    res = _SCANNER.run_action(action, node_id)
    if not res.get("ok"):
        err = res.get("error")
        if err == "node_not_found":
            raise ToolError(t("error.node_not_found"))
        if err == "protected_pid":
            raise ToolError(t("error.protected_pid"))
        raise ToolError(t("error.invalid_action"))
    return res


def _route_asset(name: str):
    if not name or "/" in name or "\\" in name or ".." in name or name not in _ALLOWED_ASSETS:
        return JSONResponse(status_code=404, content={"ok": False, "error": t("error.invalid_asset")})
    target = (_PANEL_DIR / name).resolve()
    if _PANEL_DIR.resolve() not in target.parents or not target.is_file():
        return JSONResponse(status_code=404, content={"ok": False, "error": t("error.invalid_asset")})
    media = _ASSET_TYPES.get(target.suffix.lower()) or mimetypes.guess_type(target.name)[0] or "application/octet-stream"
    return FileResponse(target, media_type=media)


# ---------------------------------------------------------------- MCP face


def mcp_snapshot(include_system: int = 0) -> dict[str, Any]:
    snap = _SCANNER.snapshot(include_system=bool(include_system), force=True)
    return {
        "ok": True,
        "summary": snap["summary"],
        "nodes": [
            {
                "id": n["id"],
                "port": n["port"],
                "pid": n["pid"],
                "label": n["label"],
                "project": n["project"],
                "tier": n["tier"],
                "exposed": n["exposed"],
                "mem_mb": n["mem_mb"],
                "cpu_pct": n["cpu_pct"],
                "cwd": n["cwd"],
            }
            for n in snap["nodes"][:50]
        ],
        "edges": snap["edges"][:80],
    }


def mcp_port(port: int) -> dict[str, Any]:
    matches = _SCANNER.find_port(int(port))
    return {"ok": True, "port": int(port), "occupied": bool(matches), "matches": matches}


# ---------------------------------------------------------------- CLI face


def _cli_status(include_system: int = 0) -> int:
    snap = _SCANNER.snapshot(include_system=bool(include_system), force=True)
    s = snap["summary"]
    if not s["services"]:
        print(t("status.empty"))
        return 0
    print(t("status.active", services=s["services"], links=s["edges"], mem=int(round(s["total_mem_mb"]))))
    for n in snap["nodes"][:25]:
        proj = f" ({n['project']})" if n["project"] else ""
        exp = " [LAN]" if n["exposed"] else ""
        print(
            f"  :{n['port']:<5d} [{n['tier'][:4].upper():4s}] {clip(n['label'] + proj, 28):28s}  "
            f"pid={n['pid']:<6d}  {n['mem_mb']:>6.1f} MB{exp}"
        )
    return 0


def _cli_ports(include_system: int = 0) -> int:
    return _cli_status(include_system=include_system)


def _cli_port(port: int) -> int:
    res = mcp_port(port)
    print(json.dumps(res, ensure_ascii=False, indent=2))
    return 0
