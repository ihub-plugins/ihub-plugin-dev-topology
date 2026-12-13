#!/usr/bin/env python3
"""End-to-end self-verification for ihub-plugin-dev-topology."""

from __future__ import annotations

import importlib.util
import json
import os
import pathlib
import re
import socket
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent


def _load_module(name: str, path: pathlib.Path):
    spec = importlib.util.spec_from_file_location(name, path)
    mod = importlib.util.module_from_spec(spec)
    sys.modules[name] = mod
    spec.loader.exec_module(mod)
    return mod


def _check_manifest_and_locales() -> None:
    manifest = json.loads((ROOT / "plugin.json").read_text(encoding="utf-8"))
    assert manifest["schema"] == 1
    assert manifest["id"] == "dev-topology"
    assert manifest["icon"] == "dashboard"
    assert manifest["min_ihub"] == "0.1.0"

    en = json.loads((ROOT / "locales" / "en.json").read_text(encoding="utf-8"))
    zh = json.loads((ROOT / "locales" / "zh-CN.json").read_text(encoding="utf-8"))
    assert set(en.keys()) == set(zh.keys()), f"Locale key mismatch: {set(en) ^ set(zh)}"

    for lang, loc in (("en", en), ("zh-CN", zh)):
        assert len(loc["name"]) <= 30, f"{lang} name too long"
        assert len(loc["description"]) <= 120, f"{lang} description too long"
        assert len(loc["tile.topo.title"]) <= 16, f"{lang} tile.topo.title too long"

    def _walk_at(obj):
        if isinstance(obj, str) and obj.startswith("@"):
            key = obj[1:]
            assert key in en and key in zh, f"Missing @{key}"
        elif isinstance(obj, dict):
            for v in obj.values():
                _walk_at(v)
        elif isinstance(obj, list):
            for v in obj:
                _walk_at(v)

    _walk_at(manifest)

    plugin_src = (ROOT / "plugin.py").read_text(encoding="utf-8")
    for m in re.finditer(r'\bt\(\s*"([^"]+)"', plugin_src):
        key = m.group(1)
        assert key in en and key in zh, f'Missing t("{key}")'

    handlers = (
        [r["handler"] for r in manifest["faces"]["routes"]]
        + [m["handler"] for m in manifest["faces"]["mcp"]]
        + [c["handler"] for c in manifest["faces"]["cli"]["subcommands"]]
    )
    for h in handlers:
        assert re.search(rf"\bdef\s+{re.escape(h)}\s*\(", plugin_src), f"Missing handler {h}"

    print("[OK] Manifest, locales (100% parity & length limits), and handler bindings")


def _check_offline_panel() -> None:
    panel = ROOT / "panel"
    for fn in ("index.html", "style.css", "topology.js", "app.js"):
        p = panel / fn
        assert p.is_file() and p.stat().st_size > 200, f"Missing/empty asset: {fn}"
        txt = p.read_text(encoding="utf-8")
        assert not re.search(r"https?://", txt), f"External URL found in {fn}"
    print("[OK] Offline CSP-safe panel assets (0 external URLs)")


def _check_scanner_and_probe() -> None:
    mod = _load_module("dev_topology_scan_verify", ROOT / "dev_topology_scan.py")

    # Classification checks
    assert mod._classify_service("node", "node node_modules/.bin/vite --port 5173", 5173)[0] == "frontend"
    assert mod._classify_service("python3", "python3 -m uvicorn app:app", 8000)[0] == "backend"
    assert mod._classify_service("ollama", "ollama serve", 11434)[0] == "ai"
    assert mod._classify_service("postgres", "postgres -D /var/pg", 5432)[0] == "data"
    assert mod._classify_service("caddy", "caddy run", 8443)[0] == "gateway"
    assert mod._classify_service("ControlCenter", "/System/Library/CoreServices/ControlCenter", 7000)[0] == "system"

    # Host:port parser checks
    assert mod._parse_host_port("[::1]:5173") == ("::1", 5173)
    assert mod._parse_host_port("*:8080") == ("*", 8080)

    # Real local TCP probe against an ephemeral socket (gracefully skipped in network-restricted sandboxes)
    try:
        srv = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        srv.bind(("localhost", 0))
        srv.listen(1)
        try:
            ephemeral_port = srv.getsockname()[1]
            probe = mod._probe_port(ephemeral_port, "data")
            assert probe["ok"] is True and probe["reachable"] is True and probe["latency_ms"] >= 0.0
        finally:
            srv.close()
    except PermissionError:
        probe_fail = mod._probe_port(1, "data")
        assert probe_fail["ok"] is True and probe_fail["reachable"] is False

    # Mock multi-tier topology + inspect + port lookup + security checks
    old_mock = os.environ.get("DEV_TOPOLOGY_MOCK")
    try:
        os.environ["DEV_TOPOLOGY_MOCK"] = "1"
        scanner = mod.DevTopologyScanner()
        snap = scanner.snapshot(include_system=False, force=True)
        assert snap["ok"] is True
        assert snap["summary"]["services"] == 6
        assert snap["summary"]["system_hidden"] == 1
        assert snap["summary"]["edges"] == 5

        snap_all = scanner.snapshot(include_system=True, force=True)
        assert snap_all["summary"]["services"] == 7

        detail = scanner.inspect_node("p1003:8000")
        assert detail and detail["ok"] is True
        assert len(detail["inbound"]) == 1 and len(detail["outbound"]) == 3

        matches = scanner.find_port(5432)
        assert len(matches) == 1 and matches[0]["label"] == "PostgreSQL"

        # Protected PID check
        denied = scanner.run_action("terminate", "p1003:8000")
        assert denied["ok"] is False and denied["error"] == "protected_pid"
        missing = scanner.run_action("probe", "p99999:9999")
        assert missing["ok"] is False and missing["error"] == "node_not_found"
    finally:
        if old_mock is None:
            os.environ.pop("DEV_TOPOLOGY_MOCK", None)
        else:
            os.environ["DEV_TOPOLOGY_MOCK"] = old_mock

    print("[OK] Classification, real TCP probe, topology graph, inspect & security checks")


def main() -> int:
    _check_manifest_and_locales()
    _check_offline_panel()
    _check_scanner_and_probe()
    print("ALL CHECKS PASSED")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
