"""Local dev service & port topology scanner for dev-topology."""

from __future__ import annotations

import json
import os
import pathlib
import re
import signal
import socket
import subprocess
import threading
import time
from typing import Any

_SYSTEM_PROCS = frozenset({
    "controlcenter", "rapportd", "sharingd", "airplayxpchelper", "identityservicesd",
    "mdnsresponder", "cupsd", "launchd", "wifiagent", "windowserver", "loginwindow",
    "bluetoothd", "configd", "apsd", "cloudd", "nsurlsessiond", "trustd", "remoted",
    "symptomsd", "locationd", "coreaudiod", "mediaremoted", "siriactionsd",
    "applevncexport", "screensharingd", "arvnc", "ardagent",
})

_SYSTEM_PATH_PREFIXES = (
    "/System/",
    "/usr/libexec/",
    "/usr/sbin/",
    "/sbin/",
    "/Library/Apple/",
)

_TIER_ORDER = {"gateway": 0, "frontend": 1, "backend": 2, "ai": 3, "data": 4, "system": 5}

_LOOPBACK_HOSTS = frozenset({"127.0.0.1", "::1", "[::1]", "localhost"})


def config_dir() -> pathlib.Path:
    root = os.environ.get("IHUB_CONFIG_DIR") or str(pathlib.Path.home() / ".ihub")
    p = pathlib.Path(root).expanduser()
    p.mkdir(parents=True, exist_ok=True)
    return p


def host_theme() -> str:
    sf = config_dir() / "settings.json"
    if not sf.is_file():
        return "dark"
    try:
        data = json.loads(sf.read_text(encoding="utf-8"))
        t = str(data.get("theme") or data.get("ui_theme") or "dark").lower()
        return "light" if t == "light" else "dark"
    except Exception:
        return "dark"


def _run_cmd(args: list[str], timeout: float = 3.0) -> tuple[int, str]:
    try:
        proc = subprocess.run(
            args,
            capture_output=True,
            text=True,
            timeout=timeout,
            env={**os.environ, "LC_ALL": "C"},
        )
        return proc.returncode, proc.stdout
    except (OSError, subprocess.TimeoutExpired):
        return 1, ""


def _parse_host_port(addr: str) -> tuple[str, int] | None:
    s = addr.strip()
    if not s:
        return None
    if s.startswith("["):
        m = re.match(r"^\[([^\]]+)\]:(\d+)$", s)
        if m:
            return m.group(1), int(m.group(2))
        return None
    idx = s.rfind(":")
    if idx <= 0:
        return None
    host = s[:idx]
    port_str = s[idx + 1 :]
    if not port_str.isdigit():
        return None
    return host, int(port_str)


def _classify_service(proc_name: str, command: str, port: int) -> tuple[str, str]:
    """Return (tier, friendly_label)."""
    p = proc_name.lower()
    cmd = command.lower()

    if p in _SYSTEM_PROCS or any(command.startswith(pref) for pref in _SYSTEM_PATH_PREFIXES):
        return "system", proc_name

    # Gateway / Proxy / Tunnel
    for kw, lbl in (
        ("caddy", "Caddy"),
        ("nginx", "Nginx"),
        ("traefik", "Traefik"),
        ("haproxy", "HAProxy"),
        ("envoy", "Envoy"),
        ("cloudflared", "Cloudflared"),
        ("ngrok", "ngrok"),
        ("mitmproxy", "mitmproxy"),
        ("tailscaled", "Tailscale"),
        ("frpc", "FRP Tunnel"),
    ):
        if kw in p or kw in cmd:
            return "gateway", lbl

    # Local AI / Model runtimes
    for kw, lbl in (
        ("ollama", "Ollama"),
        ("llama-server", "llama.cpp"),
        ("llamafile", "Llamafile"),
        ("vllm", "vLLM"),
        ("mlx_lm", "MLX LM"),
        ("lmstudio", "LM Studio"),
        ("comfyui", "ComfyUI"),
        ("open-webui", "Open WebUI"),
    ):
        if kw in p or kw in cmd:
            return "ai", lbl

    # Data / Cache / Queue / Container runtime
    for kw, lbl in (
        ("postgres", "PostgreSQL"),
        ("postmaster", "PostgreSQL"),
        ("mysqld", "MySQL"),
        ("mariadbd", "MariaDB"),
        ("redis-server", "Redis"),
        ("valkey", "Valkey"),
        ("mongod", "MongoDB"),
        ("clickhouse", "ClickHouse"),
        ("qdrant", "Qdrant"),
        ("meilisearch", "Meilisearch"),
        ("minio", "MinIO"),
        ("nats-server", "NATS"),
        ("rabbitmq", "RabbitMQ"),
        ("kafka", "Kafka"),
        ("etcd", "etcd"),
        ("orbstack", "OrbStack"),
        ("com.docker", "Docker"),
        ("vpnkit", "Docker Proxy"),
        ("colima", "Colima"),
    ):
        if kw in p or kw in cmd:
            return "data", lbl
    if port in (5432, 3306, 6379, 27017, 9200, 6333, 9000, 5672, 9092):
        return "data", proc_name

    # Frontend / Dev bundlers
    for kw, lbl in (
        ("vite", "Vite"),
        ("next-server", "Next.js"),
        ("next dev", "Next.js"),
        ("nuxt", "Nuxt"),
        ("astro", "Astro"),
        ("webpack", "Webpack"),
        ("storybook", "Storybook"),
        ("parcel", "Parcel"),
        ("svelte", "SvelteKit"),
        ("remix", "Remix"),
        ("trunk", "Trunk"),
        ("http-server", "HTTP Server"),
        ("live-server", "Live Server"),
    ):
        if kw in cmd or kw in p:
            return "frontend", lbl

    # Backend / API / Agent runtimes
    for kw, lbl in (
        ("ihub", "ihub"),
        ("uvicorn", "Uvicorn"),
        ("gunicorn", "Gunicorn"),
        ("fastapi", "FastAPI"),
        ("flask", "Flask"),
        ("django", "Django"),
        ("manage.py", "Django"),
        ("mcp", "MCP Server"),
        ("bun", "Bun"),
        ("deno", "Deno"),
        ("node", "Node.js"),
        ("python", "Python"),
        ("ruby", "Ruby"),
        ("puma", "Puma"),
        ("java", "JVM"),
        ("go-build", "Go"),
        ("cargo", "Rust"),
        ("php", "PHP"),
        ("dotnet", ".NET"),
    ):
        if kw in p or kw in cmd:
            return "backend", lbl

    if port in (3000, 3001, 4173, 4321, 5173, 5174, 8080):
        return "frontend", proc_name

    if "/Applications/" in command and not any(k in cmd for k in ("code", "cursor", "docker", "orbstack", "lm studio")):
        return "system", proc_name

    return "backend", proc_name


def _infer_project(cwd: str, command: str) -> str:
    if cwd and cwd not in ("/", str(pathlib.Path.home())):
        name = pathlib.Path(cwd).name
        if name and not name.startswith("."):
            return name
    parts = command.split()
    for tok in parts[1:4]:
        if tok.startswith("-"):
            continue
        if "/" in tok:
            p = pathlib.Path(tok)
            if p.parent.name and p.parent.name not in ("bin", "sbin", "usr", "local"):
                return p.parent.name
            return p.name
    return ""


def _read_ps_info(pids: set[int]) -> dict[int, dict[str, Any]]:
    if not pids:
        return {}
    pid_list = ",".join(str(p) for p in sorted(pids))
    rc, out = _run_cmd(
        ["ps", "-ww", "-o", "pid=,ppid=,uid=,pcpu=,rss=,etime=,command=", "-p", pid_list],
        timeout=3.0,
    )
    info: dict[int, dict[str, Any]] = {}
    if rc != 0 or not out:
        return info
    for ln in out.splitlines():
        ln = ln.strip()
        if not ln:
            continue
        parts = ln.split(None, 6)
        if len(parts) < 7:
            continue
        try:
            pid = int(parts[0])
            ppid = int(parts[1])
            uid = int(parts[2])
            cpu = float(parts[3])
            rss_kb = int(parts[4])
            etime = parts[5]
            cmd = parts[6]
        except ValueError:
            continue
        info[pid] = {
            "pid": pid,
            "ppid": ppid,
            "uid": uid,
            "cpu_pct": round(cpu, 1),
            "mem_mb": round(rss_kb / 1024.0, 1),
            "uptime": etime,
            "command": cmd,
        }
    return info


def _read_cwds(pids: set[int]) -> dict[int, str]:
    if not pids:
        return {}
    pid_list = ",".join(str(p) for p in sorted(pids))
    rc, out = _run_cmd(["lsof", "-a", "-d", "cwd", "-Fn", "-p", pid_list], timeout=3.0)
    cwds: dict[int, str] = {}
    if rc != 0 or not out:
        return cwds
    cur_pid = 0
    for ln in out.splitlines():
        if ln.startswith("p") and ln[1:].isdigit():
            cur_pid = int(ln[1:])
        elif ln.startswith("n") and cur_pid:
            cwds[cur_pid] = ln[1:].strip()
    return cwds


def _parse_lsof_listeners() -> list[dict[str, Any]]:
    rc, out = _run_cmd(["lsof", "-nP", "-iTCP", "-sTCP:LISTEN"], timeout=4.0)
    if rc != 0 or not out:
        return []
    merged: dict[tuple[int, int], dict[str, Any]] = {}
    for ln in out.splitlines()[1:]:
        parts = ln.split()
        if len(parts) < 9:
            continue
        proc_name = parts[0].replace("\\x20", " ")
        if not parts[1].isdigit():
            continue
        pid = int(parts[1])
        user = parts[2]
        name_token = parts[-2] if parts[-1] == "(LISTEN)" else parts[-1]
        parsed = _parse_host_port(name_token)
        if not parsed:
            continue
        host, port = parsed
        exposed = host in ("*", "0.0.0.0", "::", "[::]")
        key = (pid, port)
        if key not in merged:
            merged[key] = {
                "pid": pid,
                "port": port,
                "proc_name": proc_name,
                "user": user,
                "hosts": [host],
                "exposed": exposed,
            }
        else:
            if host not in merged[key]["hosts"]:
                merged[key]["hosts"].append(host)
            merged[key]["exposed"] = merged[key]["exposed"] or exposed
    return list(merged.values())


def _parse_lsof_established() -> list[dict[str, Any]]:
    rc, out = _run_cmd(["lsof", "-nP", "-iTCP", "-sTCP:ESTABLISHED"], timeout=4.0)
    if rc != 0 or not out:
        return []
    conns: list[dict[str, Any]] = []
    for ln in out.splitlines()[1:]:
        parts = ln.split()
        if len(parts) < 9:
            continue
        if not parts[1].isdigit():
            continue
        pid = int(parts[1])
        name_token = parts[-2] if parts[-1] == "(ESTABLISHED)" else parts[-1]
        if "->" not in name_token:
            continue
        left, right = name_token.split("->", 1)
        lp = _parse_host_port(left)
        rp = _parse_host_port(right)
        if not lp or not rp:
            continue
        conns.append({
            "pid": pid,
            "local_host": lp[0],
            "local_port": lp[1],
            "remote_host": rp[0],
            "remote_port": rp[1],
        })
    return conns


def _probe_port(port: int, tier: str) -> dict[str, Any]:
    t0 = time.perf_counter()
    try:
        with socket.create_connection(("localhost", port), timeout=1.5) as sock:
            tcp_ms = round((time.perf_counter() - t0) * 1000.0, 1)
            http_status = ""
            if tier in ("gateway", "frontend", "backend", "ai"):
                try:
                    sock.settimeout(1.2)
                    sock.sendall(f"HEAD / HTTP/1.1\r\nHost: localhost:{port}\r\nConnection: close\r\n\r\n".encode())
                    head = sock.recv(256).decode("utf-8", errors="ignore")
                    first = head.splitlines()[0].strip() if head else ""
                    if first.startswith("HTTP/"):
                        http_status = " ".join(first.split()[1:3])
                except OSError:
                    pass
            return {"ok": True, "reachable": True, "latency_ms": tcp_ms, "http_status": http_status}
    except OSError as exc:
        return {"ok": True, "reachable": False, "latency_ms": 0.0, "http_status": "", "error": str(exc)}


def _mock_snapshot(include_system: bool) -> dict[str, Any]:
    nodes = [
        {
            "id": "p1001:8443", "pid": 1001, "ppid": 1, "port": 8443, "proc_name": "caddy",
            "label": "Caddy", "tier": "gateway", "project": "edge-proxy", "user": "dev",
            "hosts": ["localhost"], "exposed": False, "cpu_pct": 0.4, "mem_mb": 28.5,
            "uptime": "02:14:09", "cwd": "/tmp/edge-proxy", "command": "caddy run --config Caddyfile",
            "inbound_conns": 4, "outbound_conns": 3, "http_capable": True, "can_stop": False,
        },
        {
            "id": "p1002:5173", "pid": 1002, "ppid": 1001, "port": 5173, "proc_name": "node",
            "label": "Vite", "tier": "frontend", "project": "web-client", "user": "dev",
            "hosts": ["localhost"], "exposed": False, "cpu_pct": 1.8, "mem_mb": 142.0,
            "uptime": "01:42:10", "cwd": "/tmp/web-client", "command": "node node_modules/.bin/vite --port 5173",
            "inbound_conns": 2, "outbound_conns": 2, "http_capable": True, "can_stop": False,
        },
        {
            "id": "p1003:8000", "pid": 1003, "ppid": 1, "port": 8000, "proc_name": "python3",
            "label": "FastAPI", "tier": "backend", "project": "api-core", "user": "dev",
            "hosts": ["localhost"], "exposed": False, "cpu_pct": 2.3, "mem_mb": 196.4,
            "uptime": "03:05:22", "cwd": "/tmp/api-core", "command": "python3 -m uvicorn app.main:app --port 8000",
            "inbound_conns": 3, "outbound_conns": 4, "http_capable": True, "can_stop": False,
        },
        {
            "id": "p1004:11434", "pid": 1004, "ppid": 1, "port": 11434, "proc_name": "ollama",
            "label": "Ollama", "tier": "ai", "project": "ollama", "user": "dev",
            "hosts": ["localhost"], "exposed": False, "cpu_pct": 4.2, "mem_mb": 612.0,
            "uptime": "05:11:00", "cwd": "/tmp/ollama", "command": "ollama serve",
            "inbound_conns": 1, "outbound_conns": 0, "http_capable": True, "can_stop": False,
        },
        {
            "id": "p1005:5432", "pid": 1005, "ppid": 1, "port": 5432, "proc_name": "postgres",
            "label": "PostgreSQL", "tier": "data", "project": "pgdata", "user": "dev",
            "hosts": ["localhost"], "exposed": False, "cpu_pct": 0.9, "mem_mb": 118.2,
            "uptime": "12:00:00", "cwd": "/tmp/pgdata", "command": "postgres -D /tmp/pgdata",
            "inbound_conns": 2, "outbound_conns": 0, "http_capable": False, "can_stop": False,
        },
        {
            "id": "p1006:6379", "pid": 1006, "ppid": 1, "port": 6379, "proc_name": "redis-server",
            "label": "Redis", "tier": "data", "project": "cache", "user": "dev",
            "hosts": ["*"], "exposed": True, "cpu_pct": 0.2, "mem_mb": 24.1,
            "uptime": "12:00:00", "cwd": "/tmp/cache", "command": "redis-server *:6379",
            "inbound_conns": 1, "outbound_conns": 0, "http_capable": False, "can_stop": False,
        },
    ]
    if include_system:
        nodes.append({
            "id": "p200:7000", "pid": 200, "ppid": 1, "port": 7000, "proc_name": "ControlCenter",
            "label": "ControlCenter", "tier": "system", "project": "", "user": "dev",
            "hosts": ["*"], "exposed": True, "cpu_pct": 0.1, "mem_mb": 42.0,
            "uptime": "2-04:10:00", "cwd": "/", "command": "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter",
            "inbound_conns": 0, "outbound_conns": 0, "http_capable": False, "can_stop": False,
        })
    edges = [
        {"source": "p1001:8443", "target": "p1002:5173", "type": "tcp", "count": 2},
        {"source": "p1002:5173", "target": "p1003:8000", "type": "tcp", "count": 2},
        {"source": "p1003:8000", "target": "p1004:11434", "type": "tcp", "count": 1},
        {"source": "p1003:8000", "target": "p1005:5432", "type": "tcp", "count": 2},
        {"source": "p1003:8000", "target": "p1006:6379", "type": "tcp", "count": 1},
    ]
    total_mem = round(sum(n["mem_mb"] for n in nodes), 1)
    return {
        "ok": True,
        "ts": int(time.time() * 1000),
        "theme": host_theme(),
        "include_system": include_system,
        "summary": {
            "services": len(nodes),
            "dev_services": sum(1 for n in nodes if n["tier"] != "system"),
            "system_hidden": 0 if include_system else 1,
            "edges": len(edges),
            "exposed": sum(1 for n in nodes if n["exposed"]),
            "total_mem_mb": total_mem,
            "tiers": {t: sum(1 for n in nodes if n["tier"] == t) for t in _TIER_ORDER},
        },
        "nodes": nodes,
        "edges": edges,
    }


class DevTopologyScanner:
    """Thread-safe local service & port topology scanner with short TTL cache."""

    def __init__(self, ttl_sec: float = 4.0) -> None:
        self._ttl = ttl_sec
        self._lock = threading.Lock()
        self._cache: dict[bool, tuple[float, dict[str, Any]]] = {}
        self._node_index: dict[str, dict[str, Any]] = {}

    def invalidate(self) -> None:
        with self._lock:
            self._cache.clear()

    def snapshot(self, *, include_system: bool = False, force: bool = False) -> dict[str, Any]:
        if os.environ.get("DEV_TOPOLOGY_MOCK") == "1":
            snap = _mock_snapshot(include_system)
            with self._lock:
                self._node_index = {n["id"]: n for n in snap["nodes"]}
            return snap

        now = time.time()
        with self._lock:
            cached = self._cache.get(include_system)
            if not force and cached and (now - cached[0]) < self._ttl:
                return cached[1]

        listeners = _parse_lsof_listeners()
        established = _parse_lsof_established()

        pids = {item["pid"] for item in listeners}
        ps_map = _read_ps_info(pids)
        cwd_map = _read_cwds(pids)
        my_uid = os.getuid()
        my_pid = os.getpid()

        all_nodes: list[dict[str, Any]] = []
        port_to_node_id: dict[int, str] = {}
        pid_to_primary_node: dict[int, str] = {}

        for item in listeners:
            pid = item["pid"]
            port = item["port"]
            pinfo = ps_map.get(pid, {})
            command = pinfo.get("command") or item["proc_name"]
            cwd = cwd_map.get(pid, "")
            tier, label = _classify_service(item["proc_name"], command, port)
            project = _infer_project(cwd, command)
            node_id = f"p{pid}:{port}"
            uid = pinfo.get("uid", -1)
            can_stop = bool(pid > 100 and pid != my_pid and uid == my_uid and tier != "system")

            node = {
                "id": node_id,
                "pid": pid,
                "ppid": pinfo.get("ppid", 0),
                "port": port,
                "proc_name": item["proc_name"],
                "label": label,
                "tier": tier,
                "project": project,
                "user": item["user"],
                "hosts": item["hosts"],
                "exposed": item["exposed"],
                "cpu_pct": pinfo.get("cpu_pct", 0.0),
                "mem_mb": pinfo.get("mem_mb", 0.0),
                "uptime": pinfo.get("uptime", ""),
                "cwd": cwd,
                "command": command,
                "inbound_conns": 0,
                "outbound_conns": 0,
                "http_capable": tier in ("gateway", "frontend", "backend", "ai"),
                "can_stop": can_stop,
            }
            all_nodes.append(node)
            port_to_node_id.setdefault(port, node_id)
            pid_to_primary_node.setdefault(pid, node_id)

        node_by_id = {n["id"]: n for n in all_nodes}
        edge_counts: dict[tuple[str, str], int] = {}

        for c in established:
            src_pid = c["pid"]
            lh = c["local_host"]
            rh = c["remote_host"]
            lp = c["local_port"]
            rp = c["remote_port"]

            src_node_id = pid_to_primary_node.get(src_pid)
            if src_node_id and src_node_id in node_by_id:
                if lp == node_by_id[src_node_id]["port"]:
                    node_by_id[src_node_id]["inbound_conns"] += 1
                else:
                    node_by_id[src_node_id]["outbound_conns"] += 1

            if lh in _LOOPBACK_HOSTS and rh in _LOOPBACK_HOSTS:
                target_id = port_to_node_id.get(rp)
                if target_id and src_node_id and src_node_id != target_id:
                    edge_counts[(src_node_id, target_id)] = edge_counts.get((src_node_id, target_id), 0) + 1

        system_hidden = sum(1 for n in all_nodes if n["tier"] == "system")
        visible_nodes = all_nodes if include_system else [n for n in all_nodes if n["tier"] != "system"]
        visible_ids = {n["id"] for n in visible_nodes}

        visible_nodes.sort(key=lambda n: (_TIER_ORDER.get(n["tier"], 9), n["port"], n["label"].lower()))

        edges: list[dict[str, Any]] = []
        seen_pairs: set[tuple[str, str]] = set()
        for (s_id, t_id), cnt in sorted(edge_counts.items()):
            if s_id in visible_ids and t_id in visible_ids:
                edges.append({"source": s_id, "target": t_id, "type": "tcp", "count": cnt})
                seen_pairs.add((s_id, t_id))

        for n in visible_nodes:
            parent_node = pid_to_primary_node.get(n["ppid"])
            if parent_node and parent_node in visible_ids and parent_node != n["id"]:
                if (parent_node, n["id"]) not in seen_pairs and (n["id"], parent_node) not in seen_pairs:
                    edges.append({"source": parent_node, "target": n["id"], "type": "parent", "count": 1})
                    seen_pairs.add((parent_node, n["id"]))

        seen_pids: set[int] = set()
        total_mem = 0.0
        for n in visible_nodes:
            if n["pid"] not in seen_pids:
                seen_pids.add(n["pid"])
                total_mem += n["mem_mb"]

        snap = {
            "ok": True,
            "ts": int(time.time() * 1000),
            "theme": host_theme(),
            "include_system": include_system,
            "summary": {
                "services": len(visible_nodes),
                "dev_services": sum(1 for n in all_nodes if n["tier"] != "system"),
                "system_hidden": 0 if include_system else system_hidden,
                "edges": len(edges),
                "exposed": sum(1 for n in visible_nodes if n["exposed"]),
                "total_mem_mb": round(total_mem, 1),
                "tiers": {t: sum(1 for n in visible_nodes if n["tier"] == t) for t in _TIER_ORDER},
            },
            "nodes": visible_nodes,
            "edges": edges,
        }

        with self._lock:
            self._cache[include_system] = (time.time(), snap)
            self._node_index = {n["id"]: n for n in all_nodes}
        return snap

    def find_port(self, port: int) -> list[dict[str, Any]]:
        snap = self.snapshot(include_system=True, force=True)
        return [n for n in snap["nodes"] if n["port"] == port]

    def inspect_node(self, node_id: str) -> dict[str, Any] | None:
        if not self._node_index:
            self.snapshot(include_system=True)
        with self._lock:
            node = self._node_index.get(node_id)
        if not node:
            return None
        snap = self.snapshot(include_system=True)
        inbound = [e for e in snap["edges"] if e["target"] == node_id]
        outbound = [e for e in snap["edges"] if e["source"] == node_id]
        probe = (
            _probe_port(node["port"], node["tier"])
            if os.environ.get("DEV_TOPOLOGY_MOCK") != "1"
            else {"ok": True, "reachable": True, "latency_ms": 1.4, "http_status": "200 OK" if node["http_capable"] else ""}
        )
        return {
            "ok": True,
            "node": node,
            "probe": probe,
            "inbound": inbound,
            "outbound": outbound,
        }

    def run_action(self, action: str, node_id: str) -> dict[str, Any]:
        act = (action or "").strip().lower()
        if not self._node_index:
            self.snapshot(include_system=True)
        with self._lock:
            node = self._node_index.get(node_id)
        if not node:
            return {"ok": False, "error": "node_not_found"}

        if act == "probe":
            return _probe_port(node["port"], node["tier"])

        if act == "open_browser":
            url = f"http://localhost:{node['port']}"
            subprocess.Popen(["open", url])
            return {"ok": True, "action": "open_browser", "url": url}

        if act == "open_finder":
            cwd = node.get("cwd") or ""
            if not cwd or not pathlib.Path(cwd).is_dir():
                return {"ok": False, "error": "invalid_action"}
            subprocess.Popen(["open", cwd])
            return {"ok": True, "action": "open_finder", "target": cwd}

        if act == "open_terminal":
            cwd = node.get("cwd") or ""
            if not cwd or not pathlib.Path(cwd).is_dir():
                return {"ok": False, "error": "invalid_action"}
            subprocess.Popen(["open", "-a", "Terminal", cwd])
            return {"ok": True, "action": "open_terminal", "target": cwd}

        if act in ("terminate", "force_kill"):
            if not node.get("can_stop"):
                return {"ok": False, "error": "protected_pid"}
            sig = signal.SIGKILL if act == "force_kill" else signal.SIGTERM
            try:
                os.kill(int(node["pid"]), sig)
            except ProcessLookupError:
                pass
            except PermissionError:
                return {"ok": False, "error": "protected_pid"}
            self.invalidate()
            return {"ok": True, "action": act, "pid": node["pid"]}

        return {"ok": False, "error": "invalid_action"}
