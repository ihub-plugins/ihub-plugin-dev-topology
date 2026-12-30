/* Interactive Layered Architecture Topology Canvas for Dev Topology */
(function () {
  const TIER_ORDER = ['gateway', 'frontend', 'backend', 'ai', 'data', 'system'];

  const PALETTE = {
    dark: {
      grid: 'rgba(148, 163, 184, 0.12)',
      colHead: 'rgba(148, 163, 184, 0.48)',
      colLine: 'rgba(148, 163, 184, 0.08)',
      cardBg: 'rgba(13, 19, 34, 0.94)',
      cardBorder: 'rgba(148, 163, 184, 0.22)',
      cardHover: '#38bdf8',
      text: '#e8ecf4',
      muted: '#94a3b8',
      portBg: 'rgba(56, 189, 248, 0.14)',
      portText: '#38bdf8',
      edgeTcp: 'rgba(56, 189, 248, 0.45)',
      edgeTcpActive: '#38bdf8',
      edgeParent: 'rgba(148, 163, 184, 0.34)',
      particle: '#7dd3fc',
      pillBg: '#0d1322',
      tiers: {
        gateway: '#f59e0b',
        frontend: '#38bdf8',
        backend: '#34d399',
        ai: '#c084fc',
        data: '#fb7185',
        system: '#64748b',
      },
    },
    light: {
      grid: 'rgba(15, 23, 42, 0.09)',
      colHead: 'rgba(71, 85, 105, 0.65)',
      colLine: 'rgba(15, 23, 42, 0.06)',
      cardBg: 'rgba(255, 255, 255, 0.97)',
      cardBorder: 'rgba(15, 23, 42, 0.14)',
      cardHover: '#0284c7',
      text: '#0f172a',
      muted: '#475569',
      portBg: 'rgba(2, 132, 199, 0.1)',
      portText: '#0284c7',
      edgeTcp: 'rgba(2, 132, 199, 0.42)',
      edgeTcpActive: '#0284c7',
      edgeParent: 'rgba(100, 116, 139, 0.36)',
      particle: '#0284c7',
      pillBg: '#ffffff',
      tiers: {
        gateway: '#d97706',
        frontend: '#0284c7',
        backend: '#059669',
        ai: '#9333ea',
        data: '#e11d48',
        system: '#64748b',
      },
    },
  };

  class DevTopologyCanvas {
    constructor(canvas, opts) {
      this.canvas = canvas;
      this.ctx = canvas.getContext('2d');
      this.onHover = opts.onHover || (() => {});
      this.onSelect = opts.onSelect || (() => {});
      this.theme = 'dark';
      this.tierTitles = {
        gateway: 'GATEWAY',
        frontend: 'FRONTEND',
        backend: 'BACKEND',
        ai: 'LOCAL AI',
        data: 'DATA',
        system: 'SYSTEM',
      };
      this.nodes = [];
      this.edges = [];
      this.layoutMap = new Map(); // id -> {x, y, w, h, pinned}
      this.columns = [];
      this.selectedId = '';
      this.hoveredId = '';
      this.dragging = null;
      this.dragMoved = false;
      this.width = 720;
      this.height = 440;
      this.dpr = Math.min(window.devicePixelRatio || 1, 2);
      this._t0 = performance.now();

      this._bindEvents();
      this.resize();
      this._loop();
    }

    setTheme(theme) {
      this.theme = theme === 'light' ? 'light' : 'dark';
    }

    setTierTitles(titles) {
      this.tierTitles = { ...this.tierTitles, ...titles };
    }

    setSelected(id) {
      this.selectedId = id || '';
    }

    resetLayout() {
      for (const box of this.layoutMap.values()) {
        box.pinned = false;
      }
      this._computeLayout();
    }

    setGraph(nodes, edges) {
      this.nodes = Array.isArray(nodes) ? nodes : [];
      this.edges = Array.isArray(edges) ? edges : [];
      const activeIds = new Set(this.nodes.map((n) => n.id));
      for (const id of [...this.layoutMap.keys()]) {
        if (!activeIds.has(id)) this.layoutMap.delete(id);
      }
      this._computeLayout();
    }

    resize() {
      const rect = this.canvas.parentElement.getBoundingClientRect();
      this.width = Math.max(320, Math.floor(rect.width));
      this.height = Math.max(240, Math.floor(rect.height));
      this.dpr = Math.min(window.devicePixelRatio || 1, 2);
      this.canvas.width = Math.floor(this.width * this.dpr);
      this.canvas.height = Math.floor(this.height * this.dpr);
      this.ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
      this._computeLayout();
    }

    _computeLayout() {
      const groups = new Map();
      for (const tier of TIER_ORDER) {
        const list = this.nodes.filter((n) => n.tier === tier);
        if (list.length) groups.set(tier, list);
      }
      const tiers = [...groups.keys()];
      this.columns = [];
      if (!tiers.length) return;

      const padX = 28;
      const topY = 52;
      const botPad = 56;
      const availW = Math.max(240, this.width - padX * 2);
      const colW = availW / tiers.length;
      const cardW = Math.max(138, Math.min(188, colW - 28));
      const cardH = 62;

      tiers.forEach((tier, colIdx) => {
        const list = groups.get(tier);
        const cx = padX + colW * (colIdx + 0.5);
        this.columns.push({ tier, x: cx, left: padX + colW * colIdx, width: colW });

        const usableH = Math.max(120, this.height - topY - botPad);
        const gap = Math.min(20, Math.max(10, (usableH - list.length * cardH) / Math.max(1, list.length + 1)));
        const totalH = list.length * cardH + (list.length - 1) * gap;
        const startY = topY + Math.max(0, (usableH - totalH) / 2);

        list.forEach((node, rowIdx) => {
          const prev = this.layoutMap.get(node.id);
          if (prev && prev.pinned) {
            prev.w = cardW;
            prev.h = cardH;
            prev.x = Math.max(8, Math.min(this.width - cardW - 8, prev.x));
            prev.y = Math.max(36, Math.min(this.height - cardH - 44, prev.y));
            return;
          }
          this.layoutMap.set(node.id, {
            x: cx - cardW / 2,
            y: startY + rowIdx * (cardH + gap),
            w: cardW,
            h: cardH,
            pinned: false,
          });
        });
      });
    }

    _hitTest(mx, my) {
      for (let i = this.nodes.length - 1; i >= 0; i--) {
        const n = this.nodes[i];
        const b = this.layoutMap.get(n.id);
        if (!b) continue;
        if (mx >= b.x && mx <= b.x + b.w && my >= b.y && my <= b.y + b.h) {
          return n;
        }
      }
      return null;
    }

    _bindEvents() {
      const ro = new ResizeObserver(() => this.resize());
      ro.observe(this.canvas.parentElement);

      this.canvas.addEventListener('mousedown', (e) => {
        const rect = this.canvas.getBoundingClientRect();
        const mx = e.clientX - rect.left;
        const my = e.clientY - rect.top;
        const hit = this._hitTest(mx, my);
        if (hit) {
          const b = this.layoutMap.get(hit.id);
          this.dragging = { id: hit.id, ox: mx - b.x, oy: my - b.y, sx: mx, sy: my };
          this.dragMoved = false;
          this.canvas.style.cursor = 'grabbing';
        }
      });

      window.addEventListener('mousemove', (e) => {
        const rect = this.canvas.getBoundingClientRect();
        const mx = e.clientX - rect.left;
        const my = e.clientY - rect.top;

        if (this.dragging) {
          const b = this.layoutMap.get(this.dragging.id);
          if (b) {
            if (Math.hypot(mx - this.dragging.sx, my - this.dragging.sy) > 4) {
              this.dragMoved = true;
            }
            b.x = Math.max(8, Math.min(this.width - b.w - 8, mx - this.dragging.ox));
            b.y = Math.max(36, Math.min(this.height - b.h - 44, my - this.dragging.oy));
            b.pinned = true;
          }
          this.onHover(null, 0, 0);
          return;
        }

        if (mx < 0 || my < 0 || mx > this.width || my > this.height) return;
        const hit = this._hitTest(mx, my);
        this.hoveredId = hit ? hit.id : '';
        this.canvas.style.cursor = hit ? 'pointer' : 'default';
        this.onHover(hit, e.clientX, e.clientY);
      });

      window.addEventListener('mouseup', () => {
        if (!this.dragging) return;
        const id = this.dragging.id;
        const moved = this.dragMoved;
        this.dragging = null;
        this.canvas.style.cursor = this.hoveredId ? 'pointer' : 'default';
        if (!moved) {
          const node = this.nodes.find((n) => n.id === id);
          if (node) {
            this.selectedId = node.id;
            this.onSelect(node);
          }
        }
      });

      this.canvas.addEventListener('mouseleave', () => {
        if (!this.dragging) {
          this.hoveredId = '';
          this.onHover(null, 0, 0);
        }
      });
    }

    _loop() {
      const tick = (now) => {
        this._render((now - this._t0) / 1000);
        requestAnimationFrame(tick);
      };
      requestAnimationFrame(tick);
    }

    _render(t) {
      const ctx = this.ctx;
      const pal = PALETTE[this.theme];
      ctx.clearRect(0, 0, this.width, this.height);

      // Architectural dot grid
      ctx.fillStyle = pal.grid;
      const step = 24;
      for (let x = step; x < this.width; x += step) {
        for (let y = step; y < this.height; y += step) {
          ctx.fillRect(x, y, 1.3, 1.3);
        }
      }

      // Column separators & headers
      ctx.font = '600 10.5px system-ui, -apple-system, sans-serif';
      ctx.textAlign = 'center';
      ctx.textBaseline = 'middle';
      this.columns.forEach((col, i) => {
        if (i > 0) {
          ctx.strokeStyle = pal.colLine;
          ctx.lineWidth = 1;
          ctx.beginPath();
          ctx.moveTo(col.left, 18);
          ctx.lineTo(col.left, this.height - 46);
          ctx.stroke();
        }
        ctx.fillStyle = pal.colHead;
        ctx.fillText(this.tierTitles[col.tier] || col.tier.toUpperCase(), col.x, 24);
      });

      const focusId = this.hoveredId || this.selectedId;
      const neighborIds = new Set();
      if (focusId) {
        neighborIds.add(focusId);
        for (const e of this.edges) {
          if (e.source === focusId) neighborIds.add(e.target);
          if (e.target === focusId) neighborIds.add(e.source);
        }
      }

      // Draw edges + animated TCP data particles
      for (const e of this.edges) {
        const sb = this.layoutMap.get(e.source);
        const tb = this.layoutMap.get(e.target);
        if (!sb || !tb) continue;

        const isActive = !focusId || e.source === focusId || e.target === focusId;
        const leftToRight = sb.x + sb.w / 2 <= tb.x + tb.w / 2;
        const sx = leftToRight ? sb.x + sb.w : sb.x;
        const sy = sb.y + sb.h / 2;
        const tx = leftToRight ? tb.x : tb.x + tb.w;
        const ty = tb.y + tb.h / 2;
        const dx = Math.max(42, Math.abs(tx - sx) * 0.48);
        const cp1x = leftToRight ? sx + dx : sx - dx;
        const cp2x = leftToRight ? tx - dx : tx + dx;

        ctx.save();
        ctx.globalAlpha = isActive ? 1 : 0.2;
        ctx.strokeStyle = e.type === 'tcp' ? (focusId && isActive ? pal.edgeTcpActive : pal.edgeTcp) : pal.edgeParent;
        ctx.lineWidth = e.type === 'tcp' ? (focusId && isActive ? 2.1 : 1.5) : 1.2;
        if (e.type !== 'tcp') ctx.setLineDash([4, 4]);
        ctx.beginPath();
        ctx.moveTo(sx, sy);
        ctx.bezierCurveTo(cp1x, sy, cp2x, ty, tx, ty);
        ctx.stroke();
        ctx.setLineDash([]);

        // Animated flow particle on live TCP edges
        if (e.type === 'tcp') {
          const pCount = Math.min(3, Math.max(1, e.count || 1));
          for (let k = 0; k < pCount; k++) {
            const u = (t * 0.42 + k / pCount) % 1;
            const inv = 1 - u;
            const px =
              inv * inv * inv * sx +
              3 * inv * inv * u * cp1x +
              3 * inv * u * u * cp2x +
              u * u * u * tx;
            const py =
              inv * inv * inv * sy +
              3 * inv * inv * u * sy +
              3 * inv * u * u * ty +
              u * u * u * ty;
            ctx.fillStyle = pal.particle;
            ctx.beginPath();
            ctx.arc(px, py, 2.7, 0, Math.PI * 2);
            ctx.fill();
          }

          // Midpoint connection count pill when count > 1 or focused
          if (e.count > 1 || (focusId && isActive)) {
            const mx = 0.125 * sx + 0.375 * cp1x + 0.375 * cp2x + 0.125 * tx;
            const my = 0.5 * sy + 0.5 * ty;
            const txt = `×${e.count}`;
            ctx.font = '600 9.5px ui-monospace, Menlo, monospace';
            const tw = ctx.measureText(txt).width + 8;
            ctx.fillStyle = pal.pillBg;
            ctx.strokeStyle = pal.edgeTcpActive;
            ctx.lineWidth = 1;
            ctx.beginPath();
            ctx.roundRect(mx - tw / 2, my - 7.5, tw, 15, 7);
            ctx.fill();
            ctx.stroke();
            ctx.fillStyle = pal.portText;
            ctx.fillText(txt, mx, my + 0.5);
          }
        }
        ctx.restore();
      }

      // Draw service nodes
      for (const n of this.nodes) {
        const b = this.layoutMap.get(n.id);
        if (!b) continue;
        const accent = pal.tiers[n.tier] || pal.tiers.backend;
        const isSel = n.id === this.selectedId;
        const isHov = n.id === this.hoveredId;
        const dimmed = focusId && !neighborIds.has(n.id);

        ctx.save();
        ctx.globalAlpha = dimmed ? 0.36 : 1;

        // Card container
        ctx.fillStyle = pal.cardBg;
        ctx.strokeStyle = isSel || isHov ? accent : pal.cardBorder;
        ctx.lineWidth = isSel || isHov ? 1.8 : 1;
        ctx.beginPath();
        ctx.roundRect(b.x, b.y, b.w, b.h, 10);
        ctx.fill();
        ctx.stroke();

        // Left tier accent strip
        ctx.fillStyle = accent;
        ctx.beginPath();
        ctx.roundRect(b.x + 1, b.y + 8, 3.5, b.h - 16, 2);
        ctx.fill();

        // Live LED dot
        ctx.fillStyle = n.exposed ? '#f59e0b' : '#34d399';
        ctx.beginPath();
        ctx.arc(b.x + 14, b.y + 21, 3.2, 0, Math.PI * 2);
        ctx.fill();

        // Port pill (top right)
        const portTxt = `:${n.port}`;
        ctx.font = '600 11px ui-monospace, Menlo, monospace';
        const pw = ctx.measureText(portTxt).width + 10;
        ctx.fillStyle = pal.portBg;
        ctx.beginPath();
        ctx.roundRect(b.x + b.w - pw - 8, b.y + 11, pw, 19, 5);
        ctx.fill();
        ctx.fillStyle = pal.portText;
        ctx.textAlign = 'center';
        ctx.textBaseline = 'middle';
        ctx.fillText(portTxt, b.x + b.w - pw / 2 - 8, b.y + 20.5);

        // Service name (top left, clipped)
        const maxTitleW = b.w - pw - 32;
        ctx.font = '600 12.5px system-ui, -apple-system, sans-serif';
        ctx.fillStyle = pal.text;
        ctx.textAlign = 'left';
        let title = n.label || n.proc_name;
        while (title.length > 3 && ctx.measureText(title).width > maxTitleW) {
          title = title.slice(0, -2) + '…';
        }
        ctx.fillText(title, b.x + 23, b.y + 21);

        // Bottom row: project + memory
        ctx.font = '500 10.5px ui-monospace, Menlo, monospace';
        ctx.fillStyle = pal.muted;
        const memTxt = `${Math.round(n.mem_mb || 0)}MB`;
        ctx.textAlign = 'right';
        ctx.fillText(memTxt, b.x + b.w - 9, b.y + 44);

        const maxSubW = b.w - ctx.measureText(memTxt).width - 26;
        let sub = n.project || n.proc_name;
        while (sub.length > 3 && ctx.measureText(sub).width > maxSubW) {
          sub = sub.slice(0, -2) + '…';
        }
        ctx.textAlign = 'left';
        ctx.fillText(sub, b.x + 12, b.y + 44);

        ctx.restore();
      }
    }
  }

  window.DevTopologyCanvas = DevTopologyCanvas;
})();
