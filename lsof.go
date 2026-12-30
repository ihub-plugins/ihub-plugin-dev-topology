package main

import (
	"context"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

type mergedListener struct {
	PID      int
	Port     int
	ProcName string
	User     string
	Hosts    []string
	Exposed  bool
}

type lsofConn struct {
	PID        int
	LocalHost  string
	LocalPort  int
	RemoteHost string
	RemotePort int
}

func runCmd(timeout time.Duration, args ...string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return 1, ""
	}
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
		}
	}
	return code, string(out)
}

func findBin(name, fallback string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	if fi, err := os.Stat(fallback); err == nil && !fi.IsDir() {
		return fallback
	}
	return name
}

func lsofBin() string { return findBin("lsof", "/usr/sbin/lsof") }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseHostPort(addr string) (string, int, bool) {
	s := strings.TrimSpace(addr)
	if s == "" {
		return "", 0, false
	}
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end <= 1 || end+1 >= len(s) || s[end+1] != ':' {
			return "", 0, false
		}
		portStr := s[end+2:]
		if !isDigits(portStr) {
			return "", 0, false
		}
		p, err := strconv.Atoi(portStr)
		return s[1:end], p, err == nil
	}
	idx := strings.LastIndexByte(s, ':')
	if idx <= 0 || !isDigits(s[idx+1:]) {
		return "", 0, false
	}
	p, err := strconv.Atoi(s[idx+1:])
	if err != nil {
		return "", 0, false
	}
	return s[:idx], p, true
}

func parseLsofListeners() []mergedListener {
	rc, out := runCmd(4*time.Second, lsofBin(), "-nP", "-iTCP", "-sTCP:LISTEN")
	if rc != 0 || out == "" {
		return []mergedListener{}
	}
	type key struct{ pid, port int }
	idxMap := map[key]int{}
	list := []mergedListener{}
	lines := strings.Split(out, "\n")
	for i, ln := range lines {
		if i == 0 || strings.TrimSpace(ln) == "" {
			continue
		}
		parts := strings.Fields(ln)
		if len(parts) < 9 || !isDigits(parts[1]) {
			continue
		}
		pid, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		procName := strings.ReplaceAll(parts[0], `\x20`, " ")
		user := parts[2]
		nameToken := parts[len(parts)-1]
		if nameToken == "(LISTEN)" {
			nameToken = parts[len(parts)-2]
		}
		host, port, ok := parseHostPort(nameToken)
		if !ok {
			continue
		}
		exposed := host == "*" || host == "0.0.0.0" || host == "::" || host == "[::]"
		k := key{pid, port}
		if idx, exists := idxMap[k]; exists {
			m := &list[idx]
			hasHost := false
			for _, h := range m.Hosts {
				if h == host {
					hasHost = true
					break
				}
			}
			if !hasHost {
				m.Hosts = append(m.Hosts, host)
			}
			m.Exposed = m.Exposed || exposed
		} else {
			idxMap[k] = len(list)
			list = append(list, mergedListener{PID: pid, Port: port, ProcName: procName, User: user, Hosts: []string{host}, Exposed: exposed})
		}
	}
	return list
}

func parseLsofEstablished() []lsofConn {
	rc, out := runCmd(4*time.Second, lsofBin(), "-nP", "-iTCP", "-sTCP:ESTABLISHED")
	if rc != 0 || out == "" {
		return []lsofConn{}
	}
	outConns := []lsofConn{}
	lines := strings.Split(out, "\n")
	for i, ln := range lines {
		if i == 0 || strings.TrimSpace(ln) == "" {
			continue
		}
		parts := strings.Fields(ln)
		if len(parts) < 9 || !isDigits(parts[1]) {
			continue
		}
		pid, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		nameToken := parts[len(parts)-1]
		if nameToken == "(ESTABLISHED)" {
			nameToken = parts[len(parts)-2]
		}
		l, r, ok := strings.Cut(nameToken, "->")
		if !ok {
			continue
		}
		lh, lp, ok1 := parseHostPort(l)
		rh, rp, ok2 := parseHostPort(r)
		if !ok1 || !ok2 {
			continue
		}
		outConns = append(outConns, lsofConn{PID: pid, LocalHost: lh, LocalPort: lp, RemoteHost: rh, RemotePort: rp})
	}
	return outConns
}

func sortedJoinInts(pids map[int]bool) string {
	list := make([]int, 0, len(pids))
	for p := range pids {
		list = append(list, p)
	}
	sort.Ints(list)
	parts := make([]string, len(list))
	for i, p := range list {
		parts[i] = strconv.Itoa(p)
	}
	return strings.Join(parts, ",")
}

// splitWSN splits first n whitespace runs and keeps remainder (like Python split(None, n)).
func splitWSN(s string, n int) []string {
	s = strings.TrimLeft(s, " \t\r\n")
	out := []string{}
	for i := 0; i < n; i++ {
		j := 0
		for j < len(s) && s[j] != ' ' && s[j] != '\t' {
			j++
		}
		if j == len(s) {
			return out
		}
		out = append(out, s[:j])
		s = strings.TrimLeft(s[j:], " \t\r\n")
	}
	if s != "" {
		out = append(out, s)
	}
	return out
}

func readPSInfo(pids map[int]bool) map[int]map[string]any {
	info := map[int]map[string]any{}
	if len(pids) == 0 {
		return info
	}
	psBin := findBin("ps", "/bin/ps")
	rc, out := runCmd(3*time.Second, psBin, "-ww", "-o", "pid=,ppid=,uid=,pcpu=,rss=,etime=,command=", "-p", sortedJoinInts(pids))
	if rc != 0 || out == "" {
		return info
	}
	for _, ln := range strings.Split(out, "\n") {
		parts := splitWSN(strings.TrimSpace(ln), 6)
		if len(parts) < 7 {
			continue
		}
		pid, e1 := strconv.Atoi(parts[0])
		ppid, e2 := strconv.Atoi(parts[1])
		uid, e3 := strconv.Atoi(parts[2])
		cpu, e4 := strconv.ParseFloat(parts[3], 64)
		rssKB, e5 := strconv.Atoi(parts[4])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil {
			continue
		}
		info[pid] = map[string]any{
			"pid": pid, "ppid": ppid, "uid": uid, "cpu_pct": roundDigits(cpu, 1),
			"mem_mb": roundDigits(float64(rssKB)/1024.0, 1), "uptime": parts[5], "command": parts[6],
		}
	}
	return info
}

func readCwds(pids map[int]bool) map[int]string {
	cwds := map[int]string{}
	if len(pids) == 0 {
		return cwds
	}
	rc, out := runCmd(3*time.Second, lsofBin(), "-a", "-d", "cwd", "-Fn", "-p", sortedJoinInts(pids))
	if rc != 0 || out == "" {
		return cwds
	}
	curPID := 0
	for _, ln := range strings.Split(out, "\n") {
		if strings.HasPrefix(ln, "p") && isDigits(ln[1:]) {
			curPID, _ = strconv.Atoi(ln[1:])
		} else if strings.HasPrefix(ln, "n") && curPID > 0 {
			cwds[curPID] = strings.TrimSpace(ln[1:])
		}
	}
	return cwds
}
