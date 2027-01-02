/* Dev Topology Panel Controller */
(function () {
  const I18N = {
    en: {
      title: 'Dev Topology',
      subtitle: 'Live Local Service & Port Architecture',
      'tier.all': 'All',
      'tier.gateway': 'Gateway',
      'tier.frontend': 'Frontend',
      'tier.backend': 'Backend',
      'tier.ai': 'AI',
      'tier.data': 'Data',
      'view.topology': 'Topology',
      'view.ports': 'Ports',
      'action.devOnly': 'Dev Only',
      'action.allListeners': 'All Listeners',
      'action.live': 'Live 5s',
      'action.paused': 'Paused',
      'action.resetLayout': 'Reset Layout',
      'action.showSystem': 'Show System Listeners',
      'kpi.services': 'Listening Services',
      'kpi.links': 'Live Local Links',
      'kpi.tcpParent': 'TCP & Process',
      'kpi.exposed': 'LAN Exposed',
      'kpi.bindCheck': '0.0.0.0 / *',
      'kpi.memory': 'Dev Stack RAM',
      'topo.hint': 'Drag nodes to arrange · Click to inspect',
      'col.port': 'Port',
      'col.service': 'Service & Project',
      'col.bind': 'Bind',
      'col.conns': 'Connections',
      'col.resources': 'RAM / CPU',
      'col.uptime': 'Uptime',
      'col.actions': 'Actions',
      searchPlaceholder: 'Port, service, project…',
      tierTitles: { gateway: 'GATEWAY', frontend: 'FRONTEND', backend: 'BACKEND / API', ai: 'LOCAL AI', data: 'DATA / CACHE', system: 'SYSTEM' },
      sysHidden: (n) => (n > 0 ? `${n} system hidden` : 'All shown'),
      exposedOk: 'Localhost only',
      exposedWarn: (n) => `${n} bound to LAN`,
      linksSub: (n) => `${n} active edges`,
      btnOpen: 'Open',
      btnProbe: 'Probe',
      btnFinder: 'Finder',
      btnTerm: 'Terminal',
      btnStop: 'Stop (SIGTERM)',
      btnKill: 'Force Kill',
      secTelemetry: 'Process Telemetry',
      secPeers: 'Connected Peers',
      secCwd: 'Working Directory',
      secCmd: 'Command Line',
      noPeers: 'No direct local service edges detected',
      probeOk: (ms, http) => `Reachable · ${ms} ms${http ? ` · HTTP ${http}` : ''}`,
      probeErr: 'Port unreachable',
      loading: 'Probing service…',
      confirmStop: (lbl, port) => `Send SIGTERM to ${lbl} (:${port})?`,
      toastOk: (msg) => msg,
      toastErr: (msg) => `Failed: ${msg}`,
      emptyTitle: 'No listening dev services detected',
      emptySub: 'Start a local server (Vite, FastAPI, Postgres, Ollama…) or switch to All Listeners.',
    },
    'zh-CN': {
      title: '开发拓扑',
      subtitle: '本地开发服务与端口实时架构图',
      'tier.all': '全部',
      'tier.gateway': '网关',
      'tier.frontend': '前端',
      'tier.backend': '后端',
      'tier.ai': '本地 AI',
      'tier.data': '数据',
      'view.topology': '拓扑图',
      'view.ports': '端口表',
      'action.devOnly': '仅开发服务',
      'action.allListeners': '含系统进程',
      'action.live': '实时 5s',
      'action.paused': '已暂停',
      'action.resetLayout': '重置布局',
      'action.showSystem': '显示系统监听进程',
      'kpi.services': '监听服务',
      'kpi.links': '服务间活跃链路',
      'kpi.tcpParent': 'TCP 与进程树',
      'kpi.exposed': '局域网暴露',
      'kpi.bindCheck': '0.0.0.0 / *',
      'kpi.memory': '本地栈内存占用',
      'topo.hint': '拖拽节点自定义布局 · 点击查看详情与探测',
      'col.port': '端口',
      'col.service': '服务与项目',
      'col.bind': '监听范围',
      'col.conns': '活跃连接',
      'col.resources': '内存 / CPU',
      'col.uptime': '运行时长',
      'col.actions': '操作',
      searchPlaceholder: '搜索端口、服务或项目…',
      tierTitles: { gateway: '网关 / 代理', frontend: '前端 / UI', backend: '后端 / API', ai: '本地 AI', data: '数据库 / 缓存', system: '系统服务' },
      sysHidden: (n) => (n > 0 ? `已隐藏 ${n} 个系统进程` : '已显示全部'),
      exposedOk: '全部仅本机监听',
      exposedWarn: (n) => `${n} 个对外暴露`,
      linksSub: (n) => `${n} 条实时连接边`,
      btnOpen: '浏览器打开',
      btnProbe: '延迟探测',
      btnFinder: '访达',
      btnTerm: '终端',
      btnStop: '优雅停止',
      btnKill: '强制终止',
      secTelemetry: '进程指标',
      secPeers: '上下游关联服务',
      secCwd: '工作目录',
      secCmd: '完整启动命令',
      noPeers: '暂未检测到直接的本机服务间 TCP 链路',
      probeOk: (ms, http) => `端口可达 · ${ms} ms${http ? ` · HTTP ${http}` : ''}`,
      probeErr: '端口探测失败',
      loading: '正在探测服务状态…',
      confirmStop: (lbl, port) => `确定向 ${lbl} (:${port}) 发送 SIGTERM 停止信号？`,
      toastOk: (msg) => msg,
      toastErr: (msg) => `操作失败：${msg}`,
      emptyTitle: '未检测到运行中的本地开发服务',
      emptySub: '启动本地开发服务（Vite / FastAPI / Postgres / Ollama 等），或切换为显示全部监听进程。',
    },
  };

  const state = {
    lang: (navigator.language || '').toLowerCase().startsWith('zh') ? 'zh-CN' : 'en',
    theme: 'dark',
    view: 'topology',
    tier: 'all',
    includeSystem: false,
    live: true,
    search: '',
    snapshot: null,
    selectedId: '',
  };

  const $ = (id) => document.getElementById(id);
  const L = () => I18N[state.lang] || I18N.en;

  let canvasView = null;
  let liveTimer = null;
  let toastTimer = null;

  function esc(s) {
    return String(s ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function showToast(msg) {
    const el = $('toast');
    el.textContent = msg;
    el.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove('show'), 2500);
  }

  function applyTheme(theme) {
    state.theme = theme === 'light' ? 'light' : 'dark';
    document.body.classList.toggle('light', state.theme === 'light');
    if (canvasView) canvasView.setTheme(state.theme);
  }

  function applyI18n() {
    document.documentElement.lang = state.lang;
    const dict = L();
    $('tTitle').textContent = dict.title;
    document.title = dict.title;
    $('tSubtitle').textContent = dict.subtitle;
    $('searchInput').placeholder = dict.searchPlaceholder;
    document.querySelectorAll('[data-i18n]').forEach((el) => {
      const k = el.getAttribute('data-i18n');
      if (dict[k]) el.textContent = dict[k];
    });
    $('btnSystemToggle').textContent = state.includeSystem ? dict['action.allListeners'] : dict['action.devOnly'];
    $('btnLive').querySelector('span:last-child').textContent = state.live ? dict['action.live'] : dict['action.paused'];
    if (canvasView) canvasView.setTierTitles(dict.tierTitles);
  }

  function filteredGraph() {
    const allNodes = state.snapshot?.nodes || [];
    const allEdges = state.snapshot?.edges || [];
    const q = state.search.trim().toLowerCase();

    const nodes = allNodes.filter((n) => {
      if (state.tier !== 'all' && n.tier !== state.tier) return false;
      if (q) {
        const hay = `${n.port} ${n.label} ${n.proc_name} ${n.project} ${n.command}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });
    const ids = new Set(nodes.map((n) => n.id));
    const edges = allEdges.filter((e) => ids.has(e.source) && ids.has(e.target));
    return { nodes, edges };
  }

  function renderKpis() {
    const snap = state.snapshot;
    if (!snap) return;
    const s = snap.summary;
    const dict = L();

    $('kServices').textContent = String(s.services);
    $('kSysHidden').textContent = dict.sysHidden(s.system_hidden || 0);
    const tiers = s.tiers || {};
    $('kTierBreakdown').textContent = `FE ${tiers.frontend || 0} · BE ${tiers.backend || 0} · AI ${tiers.ai || 0} · DB ${tiers.data || 0}`;

    $('kLinks').textContent = String(s.edges);
    $('kLinkSub').textContent = dict.linksSub(s.edges);

    const expEl = $('kExposed');
    expEl.textContent = String(s.exposed || 0);
    expEl.className = 'kpi-val' + (s.exposed > 0 ? ' warn' : '');
    $('kExposedSub').textContent = s.exposed > 0 ? dict.exposedWarn(s.exposed) : dict.exposedOk;

    $('kMem').textContent = `${Math.round(s.total_mem_mb || 0)} MB`;
    const dt = new Date(snap.ts || Date.now());
    $('kUpdated').textContent = dt.toTimeString().slice(0, 8);
    $('kMemSub').textContent = `${s.dev_services || 0} dev`;

    $('cAll').textContent = String(s.services);
    $('cGw').textContent = String(tiers.gateway || 0);
    $('cFe').textContent = String(tiers.frontend || 0);
    $('cBe').textContent = String(tiers.backend || 0);
    $('cAi').textContent = String(tiers.ai || 0);
    $('cData').textContent = String(tiers.data || 0);
  }

  function renderPortsTable(nodes) {
    const dict = L();
    $('portsBody').innerHTML = nodes
      .map(
        (n) => `
      <tr class="port-row ${n.id === state.selectedId ? 'selected' : ''}" data-id="${esc(n.id)}">
        <td><span class="port-pill">:${n.port}</span></td>
        <td>
          <div class="svc-cell">
            <span class="tier-dot ${esc(n.tier)}"></span>
            <div>
              <div class="svc-name">${esc(n.label)} ${n.project ? `<span style="font-weight:400;color:var(--text-muted)">· ${esc(n.project)}</span>` : ''}</div>
              <div class="svc-sub">${esc(n.proc_name)} · PID ${n.pid}</div>
            </div>
          </div>
        </td>
        <td>
          <span class="badge ${n.exposed ? 'lan' : 'local'}">${esc(n.exposed ? 'LAN *' : 'localhost')}</span>
        </td>
        <td><span class="badge meta">↓${n.inbound_conns} ↑${n.outbound_conns}</span></td>
        <td style="font:11.5px var(--mono)">${Math.round(n.mem_mb)} MB · ${n.cpu_pct}%</td>
        <td style="font:11.5px var(--mono);color:var(--text-muted)">${esc(n.uptime || '—')}</td>
        <td>
          <div class="row-actions">
            ${n.http_capable ? `<button class="mini-btn" data-act="open_browser" data-id="${esc(n.id)}">${esc(dict.btnOpen)}</button>` : ''}
            <button class="mini-btn" data-act="probe" data-id="${esc(n.id)}">${esc(dict.btnProbe)}</button>
            ${n.can_stop ? `<button class="mini-btn danger" data-act="terminate" data-id="${esc(n.id)}">${esc(dict.btnStop)}</button>` : ''}
          </div>
        </td>
      </tr>`
      )
      .join('');
  }

  function renderView() {
    const { nodes, edges } = filteredGraph();
    const isEmpty = nodes.length === 0;
    $('emptyState').classList.toggle('hidden', !isEmpty);
    $('emptyTitle').textContent = L().emptyTitle;
    $('emptySub').textContent = L().emptySub;
    $('btnShowSystem').classList.toggle('hidden', state.includeSystem);

    $('topoWrap').classList.toggle('hidden', isEmpty || state.view !== 'topology');
    $('portsWrap').classList.toggle('hidden', isEmpty || state.view !== 'ports');

    if (!isEmpty) {
      if (canvasView) {
        canvasView.setGraph(nodes, edges);
        canvasView.setSelected(state.selectedId);
        if (state.view === 'topology') canvasView.resize();
      }
      renderPortsTable(nodes);
    }
  }

  function showTooltip(node, cx, cy) {
    const tt = $('tooltip');
    if (!node) {
      tt.classList.remove('show');
      return;
    }
    tt.innerHTML = `
      <div class="tt-head">
        <span class="tt-name">${esc(node.label)}${node.project ? ` · ${esc(node.project)}` : ''}</span>
        <span class="tt-port">:${node.port}</span>
      </div>
      <div class="tt-meta">PID ${node.pid} · ${Math.round(node.mem_mb)} MB · CPU ${node.cpu_pct}% · ${node.exposed ? 'LAN Exposed' : 'localhost'}</div>
      <div class="tt-cmd">${esc(node.command)}</div>`;
    tt.classList.add('show');
    const pad = 14;
    const rect = tt.getBoundingClientRect();
    tt.style.left = `${Math.max(pad, Math.min(window.innerWidth - rect.width - pad, cx + 14))}px`;
    tt.style.top = `${Math.max(pad, Math.min(window.innerHeight - rect.height - pad, cy + 14))}px`;
  }

  async function runAction(action, nodeId) {
    const node = (state.snapshot?.nodes || []).find((n) => n.id === nodeId);
    if ((action === 'terminate' || action === 'force_kill') && node) {
      if (!window.confirm(L().confirmStop(node.label, node.port))) return;
    }
    try {
      const resp = await fetch('/api/dev-topology/action', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ action, node_id: nodeId }),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) {
        showToast(L().toastErr(data.error || resp.status));
        return;
      }
      if (action === 'probe') {
        showToast(data.reachable ? L().probeOk(data.latency_ms, data.http_status) : L().probeErr);
      } else {
        showToast(L().toastOk(`${action} OK`));
      }
      if (action === 'terminate' || action === 'force_kill') {
        closeDrawer();
        setTimeout(() => loadSnapshot(true), 400);
      }
    } catch (err) {
      showToast(L().toastErr(err.message));
    }
  }

  async function openDrawer(node) {
    state.selectedId = node.id;
    if (canvasView) canvasView.setSelected(node.id);
    const dict = L();

    $('dDot').className = `tier-dot ${node.tier}`;
    $('dName').textContent = node.project ? `${node.label} · ${node.project}` : node.label;
    $('dPort').textContent = `:${node.port}`;

    const actions = [];
    if (node.http_capable) actions.push(`<button class="btn btn-primary" data-dact="open_browser">${esc(dict.btnOpen)}</button>`);
    actions.push(`<button class="btn" data-dact="probe">${esc(dict.btnProbe)}</button>`);
    if (node.cwd) {
      actions.push(`<button class="btn" data-dact="open_finder">${esc(dict.btnFinder)}</button>`);
      actions.push(`<button class="btn" data-dact="open_terminal">${esc(dict.btnTerm)}</button>`);
    }
    if (node.can_stop) {
      actions.push(`<button class="btn btn-danger" data-dact="terminate">${esc(dict.btnStop)}</button>`);
    }
    $('dActions').innerHTML = actions.join('');
    $('dActions').querySelectorAll('[data-dact]').forEach((b) => {
      b.addEventListener('click', () => runAction(b.getAttribute('data-dact'), node.id));
    });

    $('drawerBody').innerHTML = `<div style="color:var(--text-muted);font-size:12px">${esc(dict.loading)}</div>`;
    $('drawerBackdrop').classList.add('open');
    $('drawer').classList.add('open');
    $('drawer').setAttribute('aria-hidden', 'false');

    try {
      const resp = await fetch(`/api/dev-topology/inspect?node_id=${encodeURIComponent(node.id)}`);
      const detail = await resp.json();
      if (!resp.ok || !detail.ok) {
        $('drawerBody').innerHTML = `<div style="color:var(--err)">${esc(detail.error || 'Inspect failed')}</div>`;
        return;
      }

      const n = detail.node;
      const p = detail.probe || {};
      const probeCls = p.reachable ? 'ok' : 'err';
      const probeTxt = p.reachable ? dict.probeOk(p.latency_ms, p.http_status) : dict.probeErr;

      const allById = new Map((state.snapshot?.nodes || []).map((x) => [x.id, x]));
      const peers = [];
      (detail.inbound || []).forEach((e) => {
        const peer = allById.get(e.source);
        if (peer) peers.push({ dir: '←', peer, count: e.count });
      });
      (detail.outbound || []).forEach((e) => {
        const peer = allById.get(e.target);
        if (peer) peers.push({ dir: '→', peer, count: e.count });
      });

      const peersHtml = peers.length
        ? `<div class="peer-list">${peers
            .map(
              (x) =>
                `<button class="peer-chip" data-jump="${esc(x.peer.id)}">${x.dir} ${esc(x.peer.label)} :${x.peer.port} (×${x.count})</button>`
            )
            .join('')}</div>`
        : `<div style="color:var(--text-dim);font-size:12px">${esc(dict.noPeers)}</div>`;

      $('drawerBody').innerHTML = `
        <div class="probe-banner ${probeCls}">
          <span>${esc(probeTxt)}</span>
          <span class="badge ${n.exposed ? 'lan' : 'local'}">${esc((n.hosts || []).join(', '))}</span>
        </div>
        <div>
          <div class="sec-title">${esc(dict.secTelemetry)}</div>
          <div class="stat-grid">
            <div class="stat-box"><div class="stat-k">PID / PPID</div><div class="stat-v">${n.pid} / ${n.ppid}</div></div>
            <div class="stat-box"><div class="stat-k">RAM / CPU</div><div class="stat-v">${Math.round(n.mem_mb)}MB · ${n.cpu_pct}%</div></div>
            <div class="stat-box"><div class="stat-k">Uptime</div><div class="stat-v">${esc(n.uptime || '—')}</div></div>
          </div>
        </div>
        <div>
          <div class="sec-title">${esc(dict.secPeers)}</div>
          ${peersHtml}
        </div>
        <div>
          <div class="sec-title">${esc(dict.secCwd)}</div>
          <pre class="code-box">${esc(n.cwd || '—')}</pre>
        </div>
        <div>
          <div class="sec-title">${esc(dict.secCmd)}</div>
          <pre class="code-box">${esc(n.command || '—')}</pre>
        </div>`;

      $('drawerBody').querySelectorAll('[data-jump]').forEach((b) => {
        b.addEventListener('click', () => {
          const target = allById.get(b.getAttribute('data-jump'));
          if (target) openDrawer(target);
        });
      });
    } catch (err) {
      $('drawerBody').innerHTML = `<div style="color:var(--err)">${esc(err.message)}</div>`;
    }
  }

  function closeDrawer() {
    $('drawerBackdrop').classList.remove('open');
    $('drawer').classList.remove('open');
    $('drawer').setAttribute('aria-hidden', 'true');
  }

  async function syncHostSettings() {
    try {
      const resp = await fetch('/api/settings');
      if (!resp.ok) return;
      const s = await resp.json();
      // /api/settings answers { ok, settings: { ui_language, … } } — the language lives one level down.
      const settings = (s && (s.settings || s)) || {};
      const lang = String(settings.ui_language || '').toLowerCase();
      if (lang.startsWith('zh')) state.lang = 'zh-CN';
      else if (lang.startsWith('en')) state.lang = 'en';
      applyI18n();
    } catch (_) {}
  }

  async function loadSnapshot(force) {
    const btn = $('btnRefresh');
    btn.classList.add('spinning');
    try {
      const url = `/api/dev-topology/snapshot?include_system=${state.includeSystem ? 1 : 0}&refresh=${force ? 1 : 0}`;
      const resp = await fetch(url);
      const data = await resp.json();
      if (data && data.ok) {
        state.snapshot = data;
        if (data.theme && !document.body.dataset.themeLocked) applyTheme(data.theme);
        renderKpis();
        renderView();
      }
    } finally {
      btn.classList.remove('spinning');
    }
  }

  function resetLiveTimer() {
    clearInterval(liveTimer);
    if (state.live) {
      liveTimer = setInterval(() => loadSnapshot(true), 5000);
    }
  }

  function bindUI() {
    $('tierPills').addEventListener('click', (e) => {
      const btn = e.target.closest('.pill-btn');
      if (!btn) return;
      state.tier = btn.getAttribute('data-tier') || 'all';
      $('tierPills').querySelectorAll('.pill-btn').forEach((b) => b.classList.toggle('active', b === btn));
      renderView();
    });

    $('viewSwitch').addEventListener('click', (e) => {
      const btn = e.target.closest('.pill-btn');
      if (!btn) return;
      state.view = btn.getAttribute('data-view') || 'topology';
      $('viewSwitch').querySelectorAll('.pill-btn').forEach((b) => b.classList.toggle('active', b === btn));
      renderView();
    });

    $('searchInput').addEventListener('input', (e) => {
      state.search = e.target.value || '';
      renderView();
    });

    $('btnSystemToggle').addEventListener('click', () => {
      state.includeSystem = !state.includeSystem;
      applyI18n();
      loadSnapshot(true);
    });

    $('btnShowSystem').addEventListener('click', () => {
      state.includeSystem = true;
      applyI18n();
      loadSnapshot(true);
    });

    $('btnLive').addEventListener('click', () => {
      state.live = !state.live;
      $('btnLive').classList.toggle('btn-active', state.live);
      applyI18n();
      resetLiveTimer();
    });

    $('btnRefresh').addEventListener('click', () => loadSnapshot(true));
    $('btnResetLayout').addEventListener('click', () => canvasView && canvasView.resetLayout());

    $('btnCloseDrawer').addEventListener('click', closeDrawer);
    $('drawerBackdrop').addEventListener('click', closeDrawer);
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') closeDrawer();
    });

    $('portsBody').addEventListener('click', (e) => {
      const actBtn = e.target.closest('[data-act]');
      if (actBtn) {
        e.stopPropagation();
        runAction(actBtn.getAttribute('data-act'), actBtn.getAttribute('data-id'));
        return;
      }
      const row = e.target.closest('.port-row');
      if (!row) return;
      const node = (state.snapshot?.nodes || []).find((n) => n.id === row.getAttribute('data-id'));
      if (node) openDrawer(node);
    });

    window.addEventListener('message', (e) => {
      if (e.data && e.data.type === 'ihub:theme' && e.data.theme) {
        document.body.dataset.themeLocked = '1';
        applyTheme(e.data.theme);
      }
    });
  }

  async function init() {
    canvasView = new window.DevTopologyCanvas($('topoCanvas'), {
      onHover: showTooltip,
      onSelect: openDrawer,
    });
    applyI18n();
    bindUI();
    await syncHostSettings();
    await loadSnapshot(true);
    resetLiveTimer();
  }

  init();
})();
