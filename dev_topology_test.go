package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseHostPortAndClassify(t *testing.T) {
	if h, p, ok := parseHostPort("[::1]:8080"); !ok || h != "::1" || p != 8080 {
		t.Fatalf("ipv6 parse failed: %s %d %v", h, p, ok)
	}
	if h, p, ok := parseHostPort("127.0.0.1:5432"); !ok || h != "127.0.0.1" || p != 5432 {
		t.Fatalf("ipv4 parse failed")
	}
	if _, _, ok := parseHostPort("localhost:*"); ok {
		t.Fatal("wildcard port must be rejected")
	}
	if tier, lbl := classifyService("caddy", "caddy run", 8443); tier != "gateway" || lbl != "Caddy" {
		t.Fatalf("caddy classify failed: %s %s", tier, lbl)
	}
	if tier, _ := classifyService("postgres", "postgres -D /data", 5432); tier != "data" {
		t.Fatalf("postgres classify failed: %s", tier)
	}
	if tier, _ := classifyService("node", "node_modules/.bin/vite", 5173); tier != "frontend" {
		t.Fatalf("vite classify failed: %s", tier)
	}
	if tier, _ := classifyService("rapportd", "/usr/libexec/rapportd", 49153); tier != "system" {
		t.Fatalf("system classify failed: %s", tier)
	}
}

func TestProbePortLocalTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(2 * time.Second))
				buf := make([]byte, 256)
				_, _ = c.Read(buf)
				_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n"))
			}(c)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	res := probePort(port, "frontend")
	if res["ok"] != true || res["reachable"] != true || res["http_status"] != "200 OK" {
		t.Fatalf("probe failed: %+v", res)
	}
	_ = ln.Close()
	time.Sleep(50 * time.Millisecond)
	res2 := probePort(port, "frontend")
	if res2["reachable"] != false {
		t.Fatalf("closed port should report unreachable: %+v", res2)
	}
}

func TestMockSnapshotAndHandlerRoutes(t *testing.T) {
	t.Setenv("DEV_TOPOLOGY_MOCK", "1")
	t.Setenv("IHUB_CONFIG_DIR", t.TempDir())
	tmp := t.TempDir()
	t.Setenv("IHUB_PLUGIN_DIR", tmp)
	_ = os.MkdirAll(filepath.Join(tmp, "panel"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "panel", "style.css"), []byte(".body{color:red}"), 0o644)

	mux := NewHandler()

	// Tile
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/tile/cells", nil)
	r.Header.Set("X-IHub-Locale", "zh-CN")
	mux.ServeHTTP(rec, r)
	var tr struct {
		Cells []map[string]any `json:"cells"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	if len(tr.Cells) != 1 || tr.Cells[0]["id"] != "dev-topology.live" || tr.Cells[0]["embed"] == nil {
		t.Fatalf("unexpected tile: %s", rec.Body.String())
	}

	// Snapshot mock
	recS := httptest.NewRecorder()
	mux.ServeHTTP(recS, httptest.NewRequest(http.MethodGet, "/api/dev-topology/snapshot?include_system=0", nil))
	var snap map[string]any
	_ = json.Unmarshal(recS.Body.Bytes(), &snap)
	summ := snap["summary"].(map[string]any)
	if int(summ["services"].(float64)) != 6 || int(summ["system_hidden"].(float64)) != 1 {
		t.Fatalf("mock summary mismatch: %+v", summ)
	}

	// Inspect missing node -> 400 node_not_found
	recI := httptest.NewRecorder()
	mux.ServeHTTP(recI, httptest.NewRequest(http.MethodGet, "/api/dev-topology/inspect?node_id=p999:9999", nil))
	if recI.Code != http.StatusBadRequest || !strings.Contains(recI.Body.String(), "node_not_found") && !strings.Contains(recI.Body.String(), "目标服务节点") {
		t.Fatalf("expected missing node error, got %d %s", recI.Code, recI.Body.String())
	}

	// Action protected pid (mock nodes all can_stop=false) -> 400 protected
	recA := httptest.NewRecorder()
	reqA := httptest.NewRequest(http.MethodPost, "/api/dev-topology/action", strings.NewReader(`{"action":"terminate","node_id":"p1001:8443"}`))
	mux.ServeHTTP(recA, reqA)
	if recA.Code != http.StatusBadRequest {
		t.Fatalf("expected protected pid rejection, got %d %s", recA.Code, recA.Body.String())
	}

	// Asset endpoint
	recAsset := httptest.NewRecorder()
	mux.ServeHTTP(recAsset, httptest.NewRequest(http.MethodGet, "/api/dev-topology/assets/style.css", nil))
	body, _ := io.ReadAll(recAsset.Result().Body)
	if recAsset.Code != 200 || string(body) != ".body{color:red}" || !strings.HasPrefix(recAsset.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("asset endpoint failed: %d %s", recAsset.Code, string(body))
	}
	recBad := httptest.NewRecorder()
	mux.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/dev-topology/assets/../secret", nil))
	if recBad.Code == 200 {
		t.Fatal("path traversal asset must be rejected")
	}
}
