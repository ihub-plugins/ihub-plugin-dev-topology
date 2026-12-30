package main

import (
	"os"
	"path/filepath"
	"strings"
)

var systemProcs = map[string]bool{
	"controlcenter": true, "rapportd": true, "sharingd": true, "airplayxpchelper": true, "identityservicesd": true,
	"mdnsresponder": true, "cupsd": true, "launchd": true, "wifiagent": true, "windowserver": true, "loginwindow": true,
	"bluetoothd": true, "configd": true, "apsd": true, "cloudd": true, "nsurlsessiond": true, "trustd": true, "remoted": true,
	"symptomsd": true, "locationd": true, "coreaudiod": true, "mediaremoted": true, "siriactionsd": true,
	"applevncexport": true, "screensharingd": true, "arvnc": true, "ardagent": true,
}

var systemPathPrefixes = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}

var tierOrder = map[string]int{"gateway": 0, "frontend": 1, "backend": 2, "ai": 3, "data": 4, "system": 5}
var tierKeys = []string{"gateway", "frontend", "backend", "ai", "data", "system"}

var loopbackHosts = map[string]bool{"127.0.0.1": true, "::1": true, "[::1]": true, "localhost": true}

type kwLabel struct{ kw, lbl string }

var gatewayRules = []kwLabel{
	{"caddy", "Caddy"}, {"nginx", "Nginx"}, {"traefik", "Traefik"}, {"haproxy", "HAProxy"}, {"envoy", "Envoy"},
	{"cloudflared", "Cloudflared"}, {"ngrok", "ngrok"}, {"mitmproxy", "mitmproxy"}, {"tailscaled", "Tailscale"}, {"frpc", "FRP Tunnel"},
}
var aiRules = []kwLabel{
	{"ollama", "Ollama"}, {"llama-server", "llama.cpp"}, {"llamafile", "Llamafile"}, {"vllm", "vLLM"}, {"mlx_lm", "MLX LM"},
	{"lmstudio", "LM Studio"}, {"comfyui", "ComfyUI"}, {"open-webui", "Open WebUI"},
}
var dataRules = []kwLabel{
	{"postgres", "PostgreSQL"}, {"postmaster", "PostgreSQL"}, {"mysqld", "MySQL"}, {"mariadbd", "MariaDB"},
	{"redis-server", "Redis"}, {"valkey", "Valkey"}, {"mongod", "MongoDB"}, {"clickhouse", "ClickHouse"},
	{"qdrant", "Qdrant"}, {"meilisearch", "Meilisearch"}, {"minio", "MinIO"}, {"nats-server", "NATS"},
	{"rabbitmq", "RabbitMQ"}, {"kafka", "Kafka"}, {"etcd", "etcd"}, {"orbstack", "OrbStack"}, {"com.docker", "Docker"},
	{"vpnkit", "Docker Proxy"}, {"colima", "Colima"},
}
var frontendRules = []kwLabel{
	{"vite", "Vite"}, {"next-server", "Next.js"}, {"next dev", "Next.js"}, {"nuxt", "Nuxt"}, {"astro", "Astro"},
	{"webpack", "Webpack"}, {"storybook", "Storybook"}, {"parcel", "Parcel"}, {"svelte", "SvelteKit"},
	{"remix", "Remix"}, {"trunk", "Trunk"}, {"http-server", "HTTP Server"}, {"live-server", "Live Server"},
}
var backendRules = []kwLabel{
	{"ihub", "ihub"}, {"uvicorn", "Uvicorn"}, {"gunicorn", "Gunicorn"}, {"fastapi", "FastAPI"}, {"flask", "Flask"},
	{"django", "Django"}, {"manage.py", "Django"}, {"mcp", "MCP Server"}, {"bun", "Bun"}, {"deno", "Deno"},
	{"node", "Node.js"}, {"python", "Python"}, {"ruby", "Ruby"}, {"puma", "Puma"}, {"java", "JVM"},
	{"go-build", "Go"}, {"cargo", "Rust"}, {"php", "PHP"}, {"dotnet", ".NET"},
}

var dataPorts = map[int]bool{5432: true, 3306: true, 6379: true, 27017: true, 9200: true, 6333: true, 9000: true, 5672: true, 9092: true}
var frontendPorts = map[int]bool{3000: true, 3001: true, 4173: true, 4321: true, 5173: true, 5174: true, 8080: true}

func matchRules(p, cmd string, rules []kwLabel) (string, string, bool) {
	for _, r := range rules {
		if strings.Contains(p, r.kw) || strings.Contains(cmd, r.kw) {
			return r.kw, r.lbl, true
		}
	}
	return "", "", false
}

func classifyService(procName, command string, port int) (string, string) {
	p := strings.ToLower(procName)
	cmd := strings.ToLower(command)

	if systemProcs[p] {
		return "system", procName
	}
	for _, pref := range systemPathPrefixes {
		if strings.HasPrefix(command, pref) {
			return "system", procName
		}
	}
	if _, lbl, ok := matchRules(p, cmd, gatewayRules); ok {
		return "gateway", lbl
	}
	if _, lbl, ok := matchRules(p, cmd, aiRules); ok {
		return "ai", lbl
	}
	if _, lbl, ok := matchRules(p, cmd, dataRules); ok {
		return "data", lbl
	}
	if dataPorts[port] {
		return "data", procName
	}
	if _, lbl, ok := matchRules(p, cmd, frontendRules); ok {
		return "frontend", lbl
	}
	if _, lbl, ok := matchRules(p, cmd, backendRules); ok {
		return "backend", lbl
	}
	if frontendPorts[port] {
		return "frontend", procName
	}
	if strings.Contains(command, "/Applications/") {
		skip := false
		for _, k := range []string{"code", "cursor", "docker", "orbstack", "lm studio"} {
			if strings.Contains(cmd, k) {
				skip = true
				break
			}
		}
		if !skip {
			return "system", procName
		}
	}
	return "backend", procName
}

func inferProject(cwd, command string) string {
	home, _ := os.UserHomeDir()
	if cwd != "" && cwd != "/" && cwd != home {
		name := filepath.Base(cwd)
		if name != "" && !strings.HasPrefix(name, ".") {
			return name
		}
	}
	parts := strings.Fields(command)
	for i := 1; i < len(parts) && i < 4; i++ {
		tok := parts[i]
		if strings.HasPrefix(tok, "-") {
			continue
		}
		if strings.Contains(tok, "/") {
			p := filepath.Clean(tok)
			parent := filepath.Base(filepath.Dir(p))
			if parent != "" && parent != "bin" && parent != "sbin" && parent != "usr" && parent != "local" {
				return parent
			}
			return filepath.Base(p)
		}
	}
	return ""
}

func hostTheme() string {
	dir := kitConfigRoot()
	if data, err := os.ReadFile(filepath.Join(dir, "ihub.yaml")); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			text := strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if strings.HasPrefix(text, "theme:") {
				v := strings.ToLower(strings.Trim(strings.TrimSpace(text[6:]), "'\""))
				if v == "light" || v == "dark" {
					return v
				}
			}
		}
	}
	return "dark"
}

func kitConfigRoot() string { return kitConfigRootImpl() }

func kitConfigRootImpl() string {
	if v := strings.TrimSpace(os.Getenv("IHUB_CONFIG_DIR")); v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".ihub")
}
