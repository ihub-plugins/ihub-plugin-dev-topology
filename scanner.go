package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type cacheEntry struct {
	at   time.Time
	snap map[string]any
}

type scanner struct {
	mu        sync.Mutex
	ttl       time.Duration
	cache     map[bool]cacheEntry
	nodeIndex map[string]map[string]any
}

func newScanner() *scanner {
	return &scanner{ttl: 4 * time.Second, cache: map[bool]cacheEntry{}, nodeIndex: map[string]map[string]any{}}
}

var globalScanner = newScanner()

func (s *scanner) invalidate() {
	s.mu.Lock()
	s.cache = map[bool]cacheEntry{}
	s.mu.Unlock()
}

func (s *scanner) getIndex(id string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nodeIndex[id]
}

func (s *scanner) snapshot(includeSystem, force bool) map[string]any {
	if os.Getenv("DEV_TOPOLOGY_MOCK") == "1" {
		snap := mockSnapshot(includeSystem)
		s.mu.Lock()
		s.nodeIndex = map[string]map[string]any{}
		for _, n := range snap["nodes"].([]map[string]any) {
			s.nodeIndex[strVal(n["id"])] = n
		}
		s.mu.Unlock()
		return snap
	}

	s.mu.Lock()
	if !force {
		if c, ok := s.cache[includeSystem]; ok && time.Since(c.at) < s.ttl {
			snap := c.snap
			s.mu.Unlock()
			return snap
		}
	}
	s.mu.Unlock()

	listeners := parseLsofListeners()
	established := parseLsofEstablished()
	pids := map[int]bool{}
	for _, it := range listeners {
		pids[it.PID] = true
	}
	psMap := readPSInfo(pids)
	cwdMap := readCwds(pids)
	myUID, myPID := os.Getuid(), os.Getpid()

	allNodes := []map[string]any{}
	portToNodeID := map[int]string{}
	pidToPrimary := map[int]string{}

	for _, item := range listeners {
		pid, port := item.PID, item.Port
		pinfo := psMap[pid]
		command := strVal(pinfo["command"])
		if command == "" {
			command = item.ProcName
		}
		cwd := cwdMap[pid]
		tier, label := classifyService(item.ProcName, command, port)
		project := inferProject(cwd, command)
		nodeID := fmt.Sprintf("p%d:%d", pid, port)
		uid, hasUID := -1, false
		if pinfo != nil {
			uid, hasUID = intVal(pinfo["uid"]), pinfo["uid"] != nil
		}
		if !hasUID {
			uid = -1
		}
		canStop := pid > 100 && pid != myPID && uid == myUID && tier != "system"
		var ppid, cpuPct, memMB, uptime any = 0, 0.0, 0.0, ""
		if pinfo != nil {
			ppid = pinfo["ppid"]
			cpuPct = pinfo["cpu_pct"]
			memMB = pinfo["mem_mb"]
			uptime = pinfo["uptime"]
		}
		node := map[string]any{
			"id": nodeID, "pid": pid, "ppid": ppid, "port": port, "proc_name": item.ProcName,
			"label": label, "tier": tier, "project": project, "user": item.User,
			"hosts": item.Hosts, "exposed": item.Exposed, "cpu_pct": cpuPct, "mem_mb": memMB,
			"uptime": uptime, "cwd": cwd, "command": command,
			"inbound_conns": 0, "outbound_conns": 0,
			"http_capable": tier == "gateway" || tier == "frontend" || tier == "backend" || tier == "ai",
			"can_stop":     canStop,
		}
		allNodes = append(allNodes, node)
		if _, exists := portToNodeID[port]; !exists {
			portToNodeID[port] = nodeID
		}
		if _, exists := pidToPrimary[pid]; !exists {
			pidToPrimary[pid] = nodeID
		}
	}

	nodeByID := map[string]map[string]any{}
	for _, n := range allNodes {
		nodeByID[strVal(n["id"])] = n
	}
	type edgeKey struct{ s, t string }
	edgeCounts := map[edgeKey]int{}

	for _, c := range established {
		srcNodeID := pidToPrimary[c.PID]
		if srcNode, ok := nodeByID[srcNodeID]; ok && srcNodeID != "" {
			if c.LocalPort == intVal(srcNode["port"]) {
				srcNode["inbound_conns"] = intVal(srcNode["inbound_conns"]) + 1
			} else {
				srcNode["outbound_conns"] = intVal(srcNode["outbound_conns"]) + 1
			}
		}
		if loopbackHosts[c.LocalHost] && loopbackHosts[c.RemoteHost] {
			if targetID, ok := portToNodeID[c.RemotePort]; ok && srcNodeID != "" && srcNodeID != targetID {
				edgeCounts[edgeKey{srcNodeID, targetID}]++
			}
		}
	}

	systemHidden := 0
	visibleNodes := []map[string]any{}
	for _, n := range allNodes {
		if n["tier"] == "system" {
			systemHidden++
		}
		if includeSystem || n["tier"] != "system" {
			visibleNodes = append(visibleNodes, n)
		}
	}
	visibleIDs := map[string]bool{}
	for _, n := range visibleNodes {
		visibleIDs[strVal(n["id"])] = true
	}
	sort.SliceStable(visibleNodes, func(i, j int) bool {
		ti, tj := tierOrder[strVal(visibleNodes[i]["tier"])], tierOrder[strVal(visibleNodes[j]["tier"])]
		if ti != tj {
			return ti < tj
		}
		pi, pj := intVal(visibleNodes[i]["port"]), intVal(visibleNodes[j]["port"])
		if pi != pj {
			return pi < pj
		}
		return strings.ToLower(strVal(visibleNodes[i]["label"])) < strings.ToLower(strVal(visibleNodes[j]["label"]))
	})

	ekKeys := make([]edgeKey, 0, len(edgeCounts))
	for k := range edgeCounts {
		ekKeys = append(ekKeys, k)
	}
	sort.Slice(ekKeys, func(i, j int) bool {
		if ekKeys[i].s != ekKeys[j].s {
			return ekKeys[i].s < ekKeys[j].s
		}
		return ekKeys[i].t < ekKeys[j].t
	})
	edges := []map[string]any{}
	seenPairs := map[edgeKey]bool{}
	for _, k := range ekKeys {
		if visibleIDs[k.s] && visibleIDs[k.t] {
			edges = append(edges, map[string]any{"source": k.s, "target": k.t, "type": "tcp", "count": edgeCounts[k]})
			seenPairs[k] = true
		}
	}
	for _, n := range visibleNodes {
		nid := strVal(n["id"])
		parentID := pidToPrimary[intVal(n["ppid"])]
		if parentID != "" && visibleIDs[parentID] && parentID != nid {
			pk := edgeKey{parentID, nid}
			rk := edgeKey{nid, parentID}
			if !seenPairs[pk] && !seenPairs[rk] {
				edges = append(edges, map[string]any{"source": parentID, "target": nid, "type": "parent", "count": 1})
				seenPairs[pk] = true
			}
		}
	}

	seenPIDs := map[int]bool{}
	totalMem := 0.0
	exposedCount := 0
	devCount := 0
	tierCounts := map[string]int{"gateway": 0, "frontend": 0, "backend": 0, "ai": 0, "data": 0, "system": 0}
	for _, n := range allNodes {
		if n["tier"] != "system" {
			devCount++
		}
	}
	for _, n := range visibleNodes {
		pid := intVal(n["pid"])
		if !seenPIDs[pid] {
			seenPIDs[pid] = true
			totalMem += numFloat(n["mem_mb"])
		}
		if boolVal(n["exposed"]) {
			exposedCount++
		}
		tierCounts[strVal(n["tier"])]++
	}
	if edges == nil {
		edges = []map[string]any{}
	}
	snap := map[string]any{
		"ok": true, "ts": time.Now().UnixMilli(), "theme": hostTheme(), "include_system": includeSystem,
		"summary": map[string]any{
			"services": len(visibleNodes), "dev_services": devCount,
			"system_hidden": map[bool]int{true: 0, false: systemHidden}[includeSystem],
			"edges":         len(edges), "exposed": exposedCount,
			"total_mem_mb": roundDigits(totalMem, 1), "tiers": tierCounts,
		},
		"nodes": visibleNodes,
		"edges": edges,
	}

	s.mu.Lock()
	s.cache[includeSystem] = cacheEntry{at: time.Now(), snap: snap}
	s.nodeIndex = map[string]map[string]any{}
	for _, n := range allNodes {
		s.nodeIndex[strVal(n["id"])] = n
	}
	s.mu.Unlock()
	return snap
}

func numFloat(v any) float64 {
	f, _ := toF(v)
	return f
}

func boolVal(v any) bool {
	b, _ := v.(bool)
	return b
}

func probePort(port int, tier string) map[string]any {
	t0 := time.Now()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("localhost", strconv.Itoa(port)), 1500*time.Millisecond)
	if err != nil {
		return map[string]any{"ok": true, "reachable": false, "latency_ms": 0.0, "http_status": "", "error": err.Error()}
	}
	defer func() { _ = conn.Close() }()
	tcpMS := roundDigits(time.Since(t0).Seconds()*1000.0, 1)
	httpStatus := ""
	if tier == "gateway" || tier == "frontend" || tier == "backend" || tier == "ai" {
		_ = conn.SetDeadline(time.Now().Add(1200 * time.Millisecond))
		req := fmt.Sprintf("HEAD / HTTP/1.1\r\nHost: localhost:%d\r\nConnection: close\r\n\r\n", port)
		if _, err := conn.Write([]byte(req)); err == nil {
			buf := make([]byte, 256)
			n, err := conn.Read(buf)
			if err == nil && n > 0 {
				lines := strings.Split(string(buf[:n]), "\n")
				first := strings.TrimSpace(lines[0])
				if strings.HasPrefix(first, "HTTP/") {
					fields := strings.Fields(first)
					end := minI(3, len(fields))
					if end > 1 {
						httpStatus = strings.Join(fields[1:end], " ")
					}
				}
			}
		}
	}
	return map[string]any{"ok": true, "reachable": true, "latency_ms": tcpMS, "http_status": httpStatus}
}

func (s *scanner) inspectNode(nodeID string) map[string]any {
	s.mu.Lock()
	emptyIdx := len(s.nodeIndex) == 0
	s.mu.Unlock()
	if emptyIdx {
		s.snapshot(true, false)
	}
	node := s.getIndex(nodeID)
	if node == nil {
		return nil
	}
	snap := s.snapshot(true, false)
	inbound, outbound := []map[string]any{}, []map[string]any{}
	for _, e := range snap["edges"].([]map[string]any) {
		if strVal(e["target"]) == nodeID {
			inbound = append(inbound, e)
		}
		if strVal(e["source"]) == nodeID {
			outbound = append(outbound, e)
		}
	}
	p := probePort(intVal(node["port"]), strVal(node["tier"]))
	return map[string]any{"ok": true, "node": node, "probe": p, "inbound": inbound, "outbound": outbound}
}

func (s *scanner) runAction(action, nodeID string) map[string]any {
	act := strings.ToLower(strings.TrimSpace(action))
	s.mu.Lock()
	emptyIdx := len(s.nodeIndex) == 0
	s.mu.Unlock()
	if emptyIdx {
		s.snapshot(true, false)
	}
	node := s.getIndex(nodeID)
	if node == nil {
		return map[string]any{"ok": false, "error": "node_not_found"}
	}
	switch act {
	case "probe":
		return probePort(intVal(node["port"]), strVal(node["tier"]))
	case "open_browser":
		url := fmt.Sprintf("http://localhost:%d", intVal(node["port"]))
		go func() { _ = exec.Command("open", url).Run() }()
		return map[string]any{"ok": true, "action": "open_browser", "url": url}
	case "open_finder":
		cwd := strVal(node["cwd"])
		if fi, err := os.Stat(cwd); cwd == "" || err != nil || !fi.IsDir() {
			return map[string]any{"ok": false, "error": "invalid_action"}
		}
		go func() { _ = exec.Command("open", cwd).Run() }()
		return map[string]any{"ok": true, "action": "open_finder", "target": cwd}
	case "open_terminal":
		cwd := strVal(node["cwd"])
		if fi, err := os.Stat(cwd); cwd == "" || err != nil || !fi.IsDir() {
			return map[string]any{"ok": false, "error": "invalid_action"}
		}
		go func() { _ = exec.Command("open", "-a", "Terminal", cwd).Run() }()
		return map[string]any{"ok": true, "action": "open_terminal", "target": cwd}
	case "terminate", "force_kill":
		if !boolVal(node["can_stop"]) {
			return map[string]any{"ok": false, "error": "protected_pid"}
		}
		sig := syscall.SIGTERM
		if act == "force_kill" {
			sig = syscall.SIGKILL
		}
		err := syscall.Kill(intVal(node["pid"]), sig)
		if err != nil && err != syscall.ESRCH {
			return map[string]any{"ok": false, "error": "protected_pid"}
		}
		s.invalidate()
		return map[string]any{"ok": true, "action": act, "pid": node["pid"]}
	}
	return map[string]any{"ok": false, "error": "invalid_action"}
}

func mockSnapshot(includeSystem bool) map[string]any {
	nodes := []map[string]any{
		{"id": "p1001:8443", "pid": 1001, "ppid": 1, "port": 8443, "proc_name": "caddy", "label": "Caddy", "tier": "gateway", "project": "edge-proxy", "user": "dev", "hosts": []string{"localhost"}, "exposed": false, "cpu_pct": 0.4, "mem_mb": 28.5, "uptime": "02:14:09", "cwd": "/tmp/edge-proxy", "command": "caddy run --config Caddyfile", "inbound_conns": 4, "outbound_conns": 3, "http_capable": true, "can_stop": false},
		{"id": "p1002:5173", "pid": 1002, "ppid": 1001, "port": 5173, "proc_name": "node", "label": "Vite", "tier": "frontend", "project": "web-client", "user": "dev", "hosts": []string{"localhost"}, "exposed": false, "cpu_pct": 1.8, "mem_mb": 142.0, "uptime": "01:42:10", "cwd": "/tmp/web-client", "command": "node node_modules/.bin/vite --port 5173", "inbound_conns": 2, "outbound_conns": 2, "http_capable": true, "can_stop": false},
		{"id": "p1003:8000", "pid": 1003, "ppid": 1, "port": 8000, "proc_name": "python3", "label": "FastAPI", "tier": "backend", "project": "api-core", "user": "dev", "hosts": []string{"localhost"}, "exposed": false, "cpu_pct": 2.3, "mem_mb": 196.4, "uptime": "03:05:22", "cwd": "/tmp/api-core", "command": "python3 -m uvicorn app.main:app --port 8000", "inbound_conns": 3, "outbound_conns": 4, "http_capable": true, "can_stop": false},
		{"id": "p1004:11434", "pid": 1004, "ppid": 1, "port": 11434, "proc_name": "ollama", "label": "Ollama", "tier": "ai", "project": "ollama", "user": "dev", "hosts": []string{"localhost"}, "exposed": false, "cpu_pct": 4.2, "mem_mb": 612.0, "uptime": "05:11:00", "cwd": "/tmp/ollama", "command": "ollama serve", "inbound_conns": 1, "outbound_conns": 0, "http_capable": true, "can_stop": false},
		{"id": "p1005:5432", "pid": 1005, "ppid": 1, "port": 5432, "proc_name": "postgres", "label": "PostgreSQL", "tier": "data", "project": "pgdata", "user": "dev", "hosts": []string{"localhost"}, "exposed": false, "cpu_pct": 0.9, "mem_mb": 118.2, "uptime": "12:00:00", "cwd": "/tmp/pgdata", "command": "postgres -D /tmp/pgdata", "inbound_conns": 2, "outbound_conns": 0, "http_capable": false, "can_stop": false},
		{"id": "p1006:6379", "pid": 1006, "ppid": 1, "port": 6379, "proc_name": "redis-server", "label": "Redis", "tier": "data", "project": "cache", "user": "dev", "hosts": []string{"*"}, "exposed": true, "cpu_pct": 0.2, "mem_mb": 24.1, "uptime": "12:00:00", "cwd": "/tmp/cache", "command": "redis-server *:6379", "inbound_conns": 1, "outbound_conns": 0, "http_capable": false, "can_stop": false},
	}
	if includeSystem {
		nodes = append(nodes, map[string]any{
			"id": "p200:7000", "pid": 200, "ppid": 1, "port": 7000, "proc_name": "ControlCenter",
			"label": "ControlCenter", "tier": "system", "project": "", "user": "dev",
			"hosts": []string{"*"}, "exposed": true, "cpu_pct": 0.1, "mem_mb": 42.0,
			"uptime": "2-04:10:00", "cwd": "/", "command": "/System/Library/CoreServices/ControlCenter.app/Contents/MacOS/ControlCenter",
			"inbound_conns": 0, "outbound_conns": 0, "http_capable": false, "can_stop": false,
		})
	}
	edges := []map[string]any{
		{"source": "p1001:8443", "target": "p1002:5173", "type": "tcp", "count": 2},
		{"source": "p1002:5173", "target": "p1003:8000", "type": "tcp", "count": 2},
		{"source": "p1003:8000", "target": "p1004:11434", "type": "tcp", "count": 1},
		{"source": "p1003:8000", "target": "p1005:5432", "type": "tcp", "count": 2},
		{"source": "p1003:8000", "target": "p1006:6379", "type": "tcp", "count": 1},
	}
	totalMem := 0.0
	tiers := map[string]int{"gateway": 0, "frontend": 0, "backend": 0, "ai": 0, "data": 0, "system": 0}
	exposed := 0
	for _, n := range nodes {
		totalMem += numFloat(n["mem_mb"])
		tiers[strVal(n["tier"])]++
		if boolVal(n["exposed"]) {
			exposed++
		}
	}
	sysHidden := 0
	if !includeSystem {
		sysHidden = 1
	}
	return map[string]any{
		"ok": true, "ts": time.Now().UnixMilli(), "theme": hostTheme(), "include_system": includeSystem,
		"summary": map[string]any{
			"services": len(nodes), "dev_services": len(nodes) - tiers["system"], "system_hidden": sysHidden,
			"edges": len(edges), "exposed": exposed, "total_mem_mb": roundDigits(totalMem, 1), "tiers": tiers,
		},
		"nodes": nodes, "edges": edges,
	}
}
