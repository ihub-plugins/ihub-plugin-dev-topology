package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	kit "ihub-plugin-dev-topology/kit"
)

var allowedAssets = map[string]string{
	"style.css":   "text/css; charset=utf-8",
	"topology.js": "text/javascript; charset=utf-8",
	"app.js":      "text/javascript; charset=utf-8",
}

func NewHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		kit.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": map[string]any{"ui_language": kit.ConfiguredLocale()}})
	})

	mux.HandleFunc("GET /tile/cells", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		snap := globalScanner.snapshot(false, false)
		summaryMap := snap["summary"].(map[string]any)
		nodes := snap["nodes"].([]map[string]any)

		services := intVal(summaryMap["services"])
		edges := intVal(summaryMap["edges"])
		memRounded := pyRound(numFloat(summaryMap["total_mem_mb"]))
		var summary string
		if services > 0 {
			summary = tr(locale, "status.active", map[string]any{"services": services, "links": edges, "mem": memRounded})
		} else {
			summary = tr(locale, "tile.topo.empty", nil)
		}
		items := []map[string]any{}
		detail := []kit.DetailItem{}
		for i, n := range nodes {
			if i >= 4 {
				break
			}
			label := strVal(n["project"])
			if label == "" {
				label = strVal(n["label"])
			}
			items = append(items, map[string]any{"name": clipText(label, 20), "port": n["port"], "tier": n["tier"]})
			detail = append(detail, kit.DetailItem{Text: ":" + anyIntStr(n["port"]) + " · " + clipText(label, 22) + " (" + strVal(n["tier"]) + ")"})
		}

		cell := kit.Cell{
			ID:         "dev-topology.live",
			Title:      tr(locale, "tile.topo.title", nil),
			Status:     "ok",
			Summary:    clip80(summary),
			UpdatedAt:  time.Now().Unix(),
			Href:       "/?tool=dev-topology",
			Zone:       "status",
			Order:      60,
			StaleAfter: 60,
			Source:     "dev-topology:live",
			Blocks: []kit.Block{
				{Label: tr(locale, "tile.topo.services", nil), Value: anyIntStr(summaryMap["services"])},
				{Label: tr(locale, "tile.topo.links", nil), Value: anyIntStr(summaryMap["edges"])},
				{Label: tr(locale, "tile.topo.memory", nil), Value: anyIntStr(memRounded) + " MB"},
			},
			Detail: detail,
			Embed: &kit.CellEmbed{
				HTML: heroHTML,
				Data: map[string]any{
					"services": services, "edges": edges, "mem": summaryMap["total_mem_mb"], "items": items,
					"labels": map[string]any{
						"services": tr(locale, "tile.topo.services", nil),
						"links":    tr(locale, "tile.topo.links", nil),
						"empty":    tr(locale, "tile.topo.empty", nil),
					},
				},
			},
		}
		kit.WriteJSON(w, http.StatusOK, map[string]any{"cells": []kit.Cell{cell}})
	})

	mux.HandleFunc("GET /api/dev-topology/snapshot", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		incSys := q.Get("include_system") == "1" || strings.ToLower(q.Get("include_system")) == "true"
		refresh := q.Get("refresh") == "1" || strings.ToLower(q.Get("refresh")) == "true"
		kit.WriteJSON(w, http.StatusOK, globalScanner.snapshot(incSys, refresh))
	})

	mux.HandleFunc("GET /api/dev-topology/inspect", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		res := globalScanner.inspectNode(r.URL.Query().Get("node_id"))
		if res == nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.node_not_found", nil), "hint": ""})
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("POST /api/dev-topology/action", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		var body map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.invalid_action", nil), "hint": ""})
			return
		}
		res := globalScanner.runAction(strVal(body["action"]), strVal(body["node_id"]))
		if !boolVal(res["ok"]) {
			switch strVal(res["error"]) {
			case "node_not_found":
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.node_not_found", nil), "hint": ""})
			case "protected_pid":
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.protected_pid", nil), "hint": ""})
			default:
				kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.invalid_action", nil), "hint": ""})
			}
			return
		}
		kit.WriteJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("GET /api/dev-topology/assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		locale := kit.Locale(r)
		name := r.PathValue("name")
		ctype, ok := allowedAssets[name]
		if !ok {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.invalid_asset", nil), "hint": ""})
			return
		}
		dir := os.Getenv("IHUB_PLUGIN_DIR")
		if dir == "" {
			dir = "."
		}
		raw, err := os.ReadFile(filepath.Join(dir, "panel", name))
		if err != nil {
			kit.WriteJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": tr(locale, "error.invalid_asset", nil), "hint": ""})
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})

	return mux
}

func anyIntStr(v any) string {
	switch n := v.(type) {
	case int:
		return strconvItoa(n)
	case float64:
		return strconvItoa(int(n))
	case string:
		return n
	default:
		return "0"
	}
}

func strconvItoa(i int) string {
	return strconv.FormatInt(int64(i), 10)
}

func main() {
	if err := kit.Run("dev-topology", NewHandler()); err != nil {
		log.Fatal(err)
	}
}
