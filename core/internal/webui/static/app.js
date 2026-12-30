(() => {
  'use strict';

  const state = {
    authenticated: false,
    cluster: null,
    nodes: [],
    appliances: [],
    tasks: [],
    pairing: null,
    selected: { type: 'datacenter', nodeId: null, guestId: null },
    guestTab: 'summary',
    snapshots: [],
    logs: '',
    logsAuto: true,
    consoleWS: null,
    consoleBuffer: '',
    refreshTimer: null,
    logsTimer: null,
  };

  const $ = (id) => document.getElementById(id);

  function esc(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function showToast(msg, isErr = false) {
    const t = $('toast');
    t.textContent = msg;
    t.style.borderColor = isErr ? 'var(--red)' : 'var(--accent)';
    t.classList.remove('hidden');
    clearTimeout(t._timer);
    t._timer = setTimeout(() => t.classList.add('hidden'), 3200);
  }

  async function api(method, path, body) {
    const opts = {
      method,
      credentials: 'same-origin',
      headers: {},
    };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(path, opts);
    if (res.status === 401) {
      showLogin();
      throw new Error('Unauthorized');
    }
    const text = await res.text();
    let data = {};
    if (text) {
      try { data = JSON.parse(text); } catch { data = { raw: text }; }
    }
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  function showLogin() {
    state.authenticated = false;
    closeConsoleWS();
    $('login-overlay').classList.remove('hidden');
    setTimeout(() => $('login-pass').focus(), 50);
  }

  function hideLogin() {
    state.authenticated = true;
    $('login-overlay').classList.add('hidden');
  }

  function formatMB(mb) {
    if (!mb || mb <= 0) return '0 MiB';
    if (mb >= 1024) return (mb / 1024).toFixed(1) + ' GiB';
    return mb + ' MiB';
  }

  function formatBytes(b) {
    if (!b || b <= 0) return '0 B';
    const units = ['B', 'KiB', 'MiB', 'GiB'];
    let i = 0, v = b;
    while (v >= 1024 && i < units.length - 1) { v /= 1024; i++; }
    return v.toFixed(i === 0 ? 0 : 1) + ' ' + units[i];
  }

  function formatTime(iso) {
    if (!iso) return '-';
    const d = new Date(iso);
    if (isNaN(d)) return iso;
    return d.toLocaleTimeString([], { hour12: false });
  }

  function pct(used, total) {
    if (!total || total <= 0) return 0;
    return Math.min(100, Math.round((used / total) * 100));
  }

  function findNode(nodeId) {
    return state.nodes.find((n) => n.id === nodeId) || null;
  }

  function findGuest(nodeId, guestId) {
    const n = findNode(nodeId);
    if (!n || !n.instances) return null;
    return n.instances.find((g) => g.id === guestId) || null;
  }

  async function refreshAll(render = true) {
    if (!state.authenticated) return;
    try {
      const [clusterRes, appsRes, tasksRes] = await Promise.all([
        api('GET', '/api/v1/cluster/resources'),
        api('GET', '/api/v1/appliances'),
        api('GET', '/api/v1/tasks?limit=50'),
      ]);
      state.cluster = clusterRes;
      state.nodes = clusterRes.nodes || [];
      state.appliances = appsRes.appliances || [];
      state.tasks = tasksRes.tasks || [];

      updateTopBar();
      renderTree();
      renderTasks();

      if (render) {
        // Avoid nuking active terminal DOM on background polling!
        if (state.selected.type === 'guest' && state.guestTab === 'console' && $('console-screen')) {
          updateGuestHeaderOnly();
        } else {
          renderMain();
        }
      }
    } catch (err) {
      if (err.message !== 'Unauthorized') {
        console.error('Refresh error:', err);
      }
    }
  }

  function updateTopBar() {
    if (!state.cluster) return;
    const sum = state.cluster.summary || {};
    $('cluster-version').textContent = state.cluster.version || 'MVP';
    const pill = $('cluster-status-pill');
    const online = sum.nodes_online || 0;
    const total = sum.nodes_total || 0;
    const running = sum.guests_running || 0;
    pill.textContent = `${online}/${total} Nodes Online · ${running} Running Guests`;
    pill.classList.toggle('warn', total === 0 || online < total);
  }

  function renderTree() {
    const el = $('resource-tree');
    const isDC = state.selected.type === 'datacenter';
    let html = `
      <div class="tree-item ${isDC ? 'active' : ''}" data-select="datacenter">
        <span>&#9635;</span>
        <span class="tree-label">Datacenter</span>
        <span class="tree-badge">${state.nodes.length}</span>
      </div>
    `;

    for (const node of state.nodes) {
      const activeNode = state.selected.type === 'node' && state.selected.nodeId === node.id;
      const dotClass = !node.approved ? 'dot-amber' : (node.online ? 'dot-green' : 'dot-red');
      const ramPct = pct(node.ram_used_mb, node.ram_total_mb);
      const badgeText = !node.approved ? 'pending' : (node.online ? `${ramPct}%` : 'offline');

      html += `
        <div class="tree-item tree-node ${activeNode ? 'active' : ''}" data-select="node" data-node="${esc(node.id)}">
          <span class="dot ${dotClass}"></span>
          <span class="tree-label" title="${esc(node.name)} (${esc(node.id)})">${esc(node.name)}</span>
          <span class="tree-badge">${esc(badgeText)}</span>
        </div>
      `;

      const instances = node.instances || [];
      for (const g of instances) {
        const activeGuest = state.selected.type === 'guest' && state.selected.nodeId === node.id && state.selected.guestId === g.id;
        const gDot = g.status === 'RUNNING' ? 'dot-green' : (g.status === 'FAILED' ? 'dot-red' : 'dot-gray');
        const shortAdapter = (g.adapter || 'linux').replace('linux-', '');
        html += `
          <div class="tree-item tree-guest ${activeGuest ? 'active' : ''}" data-select="guest" data-node="${esc(node.id)}" data-guest="${esc(g.id)}">
            <span class="dot ${gDot}"></span>
            <span class="tree-label" title="${esc(g.name)} (${esc(g.id)})">${esc(g.name)}</span>
            <span class="tree-badge">${esc(shortAdapter)}</span>
          </div>
        `;
      }
    }
    el.innerHTML = html;

    el.querySelectorAll('.tree-item').forEach((item) => {
      item.addEventListener('click', () => {
        const type = item.dataset.select;
        selectView(type, item.dataset.node || null, item.dataset.guest || null);
      });
    });
  }

  function selectView(type, nodeId = null, guestId = null) {
    const switchingGuest = state.selected.type !== type || state.selected.nodeId !== nodeId || state.selected.guestId !== guestId;
    if (switchingGuest) {
      closeConsoleWS();
      clearLogsTimer();
      state.consoleBuffer = '';
    }
    state.selected = { type, nodeId, guestId };
    if (type !== 'guest') {
      state.guestTab = 'summary';
    }
    renderTree();
    renderMain();
  }

  function renderTasks() {
    const tbody = $('tasks-tbody');
    const tasks = state.tasks || [];
    $('tasks-count').textContent = String(tasks.length);
    if (tasks.length === 0) {
      $('tasks-summary').textContent = 'No recent tasks';
      tbody.innerHTML = `<tr><td colspan="8" class="muted">No tasks recorded yet.</td></tr>`;
      return;
    }
    const latest = tasks[0];
    $('tasks-summary').textContent = `${latest.action} (${latest.node_name || latest.node_id || 'cluster'}) — ${latest.status}`;

    tbody.innerHTML = tasks.map((t) => {
      const cls = t.status === 'ok' ? 'chip-ok' : (t.status === 'error' ? 'chip-err' : 'chip-warn');
      return `
        <tr>
          <td class="mono">${esc(formatTime(t.started_at))}</td>
          <td>${esc(t.node_name || t.node_id || '-')}</td>
          <td class="mono">${esc(t.instance_id || '-')}</td>
          <td class="mono">${esc(t.action)}</td>
          <td>${esc(t.user || '-')}</td>
          <td><span class="chip ${cls}">${esc(t.status)}</span></td>
          <td class="mono">${t.duration_ms ? t.duration_ms + ' ms' : '-'}</td>
          <td>${esc(t.message || '')}</td>
        </tr>
      `;
    }).join('');
  }

  function renderMain() {
    if (state.selected.type === 'datacenter') {
      renderDatacenterView();
    } else if (state.selected.type === 'node') {
      renderNodeView();
    } else if (state.selected.type === 'guest') {
      renderGuestView();
    }
  }

  // --- Datacenter View ---
  function renderDatacenterView() {
    const sum = state.cluster?.summary || {};
    const ramPct = pct(sum.ram_used_mb, sum.ram_total_mb);
    const pendingNodes = state.nodes.filter((n) => !n.approved);

    let pendingHTML = '';
    if (pendingNodes.length > 0) {
      pendingHTML = pendingNodes.map((n) => `
        <div class="alert-warn">
          <div>
            <strong>Pending Node Approval:</strong> ${esc(n.name)} (<span class="mono">${esc(n.id)}</span> · ${esc(n.os)}/${esc(n.arch)}) wants to join the cluster.
          </div>
          <div class="toolbar">
            <button class="btn btn-success btn-sm" data-approve-node="${esc(n.id)}">Approve</button>
            <button class="btn btn-danger btn-sm" data-delete-node="${esc(n.id)}">Reject</button>
          </div>
        </div>
      `).join('');
    }

    const appsHTML = state.appliances.map((a) => {
      const ports = (a.ports || []).map((p) => `${p.guest}${p.lan ? '→' + p.lan : ''}`).join(', ') || 'none';
      return `
        <div class="appliance-card">
          <div class="appliance-head">
            <div>
              <div class="appliance-name">${esc(a.metadata.displayName || a.metadata.name)}</div>
              <div class="muted mono" style="font-size:11px">${esc(a.metadata.name)} · v${esc(a.metadata.version)}</div>
            </div>
            <span class="chip">${esc(a.metadata.category || 'Appliance')}</span>
          </div>
          <div class="appliance-desc">${esc(a.metadata.description || '')}</div>
          <div class="appliance-meta">
            <span class="chip">${esc(a.runtime.adapter)}</span>
            <span class="chip">RAM: ${a.resources.memoryTargetMiB} MiB</span>
            <span class="chip">Ports: ${esc(ports)}</span>
          </div>
          <div style="margin-top:6px;display:flex;justify-content:flex-end;">
            <button class="btn btn-primary btn-sm" data-deploy-app="${esc(a.metadata.name)}">Deploy</button>
          </div>
        </div>
      `;
    }).join('');

    const pairingHTML = state.pairing ? renderPairingBlock(state.pairing) : `
      <p class="muted">Generate a short-lived QR code and 6-digit pairing code to onboard Android or Linux worker nodes.</p>
      <button class="btn btn-primary" id="dc-gen-pairing">Generate Onboarding QR Code</button>
    `;

    $('main-content').innerHTML = `
      <div class="view-header">
        <div class="view-title">
          <h2>Datacenter Summary</h2>
          <span class="chip">${esc(state.cluster?.cluster_name || 'DroidVE Cluster')}</span>
        </div>
        <div class="toolbar">
          <button class="btn btn-primary" id="dc-create-guest">+ Create Guest</button>
          <button class="btn btn-secondary" id="dc-add-node">+ Add Node (QR)</button>
        </div>
      </div>

      ${pendingHTML}

      <div class="card-grid">
        <div class="stat-card">
          <div class="stat-label">Nodes Online</div>
          <div class="stat-value">${sum.nodes_online || 0} / ${sum.nodes_total || 0}</div>
          <div class="stat-sub">${sum.nodes_pending || 0} pending approval</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Running Guests</div>
          <div class="stat-value">${sum.guests_running || 0} / ${sum.guests_total || 0}</div>
          <div class="stat-sub">Rootless userspace systems</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Cluster RAM</div>
          <div class="stat-value">${ramPct}%</div>
          <div class="progress"><div class="progress-fill ${ramPct > 85 ? 'crit' : ramPct > 70 ? 'high' : ''}" style="width:${ramPct}%"></div></div>
          <div class="stat-sub">${formatMB(sum.ram_used_mb)} / ${formatMB(sum.ram_total_mb)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Appliance Catalog</div>
          <div class="stat-value">${sum.appliances || state.appliances.length}</div>
          <div class="stat-sub">1-click deploy templates</div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header">
          <span>Appliance Catalog</span>
          <span class="muted" style="font-weight:400;font-size:12px">droidve/v1 manifests</span>
        </div>
        <div class="panel-body">
          <div class="appliance-grid">${appsHTML}</div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header">
          <span>Cluster Onboarding (QR / 6-Digit Pairing Code)</span>
          <button class="btn btn-secondary btn-sm" id="dc-regen-pairing">New Code</button>
        </div>
        <div class="panel-body" id="dc-pairing-body">${pairingHTML}</div>
      </div>
    `;

    $('dc-create-guest')?.addEventListener('click', () => openCreateGuestModal());
    $('dc-add-node')?.addEventListener('click', () => openPairingModal());
    $('dc-gen-pairing')?.addEventListener('click', () => generatePairing(false, true));
    $('dc-regen-pairing')?.addEventListener('click', () => generatePairing(false, true));

    document.querySelectorAll('[data-deploy-app]').forEach((btn) => {
      btn.addEventListener('click', () => openCreateGuestModal(null, btn.dataset.deployApp));
    });
    document.querySelectorAll('[data-approve-node]').forEach((btn) => {
      btn.addEventListener('click', () => approveNode(btn.dataset.approveNode));
    });
    document.querySelectorAll('[data-delete-node]').forEach((btn) => {
      btn.addEventListener('click', () => deleteNode(btn.dataset.deleteNode));
    });
    bindCopyButtons();
  }

  function renderPairingBlock(p) {
    const cmd = `droidve agent --controller "${p.controller_url}" --pairing-code ${p.code} --node-name worker-1 --insecure-tls`;
    return `
      <div class="pairing-layout">
        <div class="qr-box">${p.qr_svg}</div>
        <div class="pairing-details">
          <div class="stat-label">6-Digit Pairing Code</div>
          <div class="pairing-code">${esc(p.code)}</div>
          <div class="kv-row"><span class="kv-k">Controller URL</span><span class="kv-v mono">${esc(p.controller_url)}</span></div>
          <div class="kv-row"><span class="kv-k">CA Fingerprint</span><span class="kv-v mono">${esc(p.fingerprint || 'Plain HTTP mode')}</span></div>
          <div class="kv-row"><span class="kv-k">Expires</span><span class="kv-v">${esc(formatTime(p.expires_at))}</span></div>
          <div style="margin-top:10px">
            <div style="display:flex;justify-content:space-between;align-items:center">
              <span class="stat-label">CLI Join Command</span>
              <button class="btn btn-sm btn-secondary" data-copy="${esc(cmd)}">Copy Command</button>
            </div>
            <div class="code-block">${esc(cmd)}</div>
          </div>
          <div style="margin-top:8px">
            <div style="display:flex;justify-content:space-between;align-items:center">
              <span class="stat-label">Android Join URI</span>
              <button class="btn btn-sm btn-secondary" data-copy="${esc(p.join_uri)}">Copy URI</button>
            </div>
            <div class="code-block">${esc(p.join_uri)}</div>
          </div>
        </div>
      </div>
    `;
  }

  function bindCopyButtons() {
    document.querySelectorAll('[data-copy]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        try {
          await navigator.clipboard.writeText(btn.dataset.copy);
          showToast('Copied to clipboard');
        } catch {
          showToast('Copy failed', true);
        }
      });
    });
  }

  function resolveServiceURL(node, guest, p) {
    const fallback = `/proxy/${encodeURIComponent(node.id)}/${encodeURIComponent(guest.id)}/${p.guest}/`;
    const urls = guest.service_urls || {};
    const name = p.name || 'http';
    const dedicated = urls[name] || urls[`${name}-${p.guest}`] || (Object.keys(urls).length === 1 ? Object.values(urls)[0] : '');
    return {
      url: dedicated || fallback,
      dedicated: Boolean(dedicated),
      fallback,
    };
  }

  // --- Node View ---
  function renderNodeView() {
    const node = findNode(state.selected.nodeId);
    if (!node) {
      selectView('datacenter');
      return;
    }
    const ramPct = pct(node.ram_used_mb, node.ram_total_mb);
    const statusChip = !node.approved
      ? '<span class="chip chip-warn">Pending Approval</span>'
      : (node.online ? '<span class="chip chip-ok">Online</span>' : '<span class="chip chip-err">Offline</span>');

    const guests = node.instances || [];
    const guestRows = guests.length === 0
      ? `<tr><td colspan="7" class="muted">No guests on this node yet. Click "+ Create Guest" to deploy one.</td></tr>`
      : guests.map((g) => {
          const stCls = g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : '');
          const ports = (g.ports || []).map((p) => {
            const svc = resolveServiceURL(node, g, p);
            return g.status === 'RUNNING'
              ? `<a href="${esc(svc.url)}" target="_blank" rel="noopener" class="chip chip-ok" style="text-decoration:none" title="${esc(svc.url)}">${esc(p.name || 'port')}:${p.guest} &#8599;</a>`
              : `<span class="chip">${esc(p.name || 'port')}:${p.guest}</span>`;
          }).join(' ') || '<span class="muted">-</span>';
          return `
            <tr>
              <td><a href="#" data-open-guest="${esc(g.id)}" style="color:var(--text);font-weight:600;text-decoration:none">${esc(g.name)}</a><div class="muted mono" style="font-size:11px">${esc(g.id)}</div></td>
              <td><span class="chip ${stCls}">${esc(g.status)}</span></td>
              <td class="mono">${esc(g.adapter)}</td>
              <td class="mono">${g.pid || '-'}</td>
              <td class="mono">${formatMB(g.ram_mb)}</td>
              <td>${ports}</td>
              <td>
                <div class="toolbar">
                  ${g.status !== 'RUNNING'
                    ? `<button class="btn btn-success btn-sm" data-gact="start" data-gid="${esc(g.id)}">Start</button>`
                    : `<button class="btn btn-secondary btn-sm" data-gact="stop" data-gid="${esc(g.id)}">Stop</button>`}
                  <button class="btn btn-secondary btn-sm" data-open-console="${esc(g.id)}">Console</button>
                  <button class="btn btn-danger btn-sm" data-gact="delete" data-gid="${esc(g.id)}">Delete</button>
                </div>
              </td>
            </tr>
          `;
        }).join('');

    const androidCard = (node.android_version || node.battery_pct >= 0 || node.temp_c > 0) ? `
      <div class="stat-card">
        <div class="stat-label">Device Telemetry</div>
        <div class="stat-value">${node.battery_pct >= 0 ? node.battery_pct + '%' : 'AC'}</div>
        <div class="stat-sub">
          ${node.charging ? 'Charging' : 'On Battery'}
          ${node.temp_c > 0 ? ` · ${node.temp_c.toFixed(1)} °C` : ''}
          ${node.android_version ? ` · Android ${esc(node.android_version)}` : ''}
        </div>
      </div>
    ` : '';

    $('main-content').innerHTML = `
      <div class="view-header">
        <div class="view-title">
          <h2>Node: ${esc(node.name)}</h2>
          ${statusChip}
          <span class="chip mono">${esc(node.os || '?')}/${esc(node.arch || '?')}</span>
        </div>
        <div class="toolbar">
          ${!node.approved ? `<button class="btn btn-success" id="node-approve">Approve Node</button>` : ''}
          <button class="btn btn-primary" id="node-create-guest" ${!node.online ? 'disabled' : ''}>+ Create Guest</button>
          <button class="btn btn-danger" id="node-remove">Remove Node</button>
        </div>
      </div>

      <div class="card-grid">
        <div class="stat-card">
          <div class="stat-label">Memory Usage</div>
          <div class="stat-value">${ramPct}%</div>
          <div class="progress"><div class="progress-fill ${ramPct > 85 ? 'crit' : ramPct > 70 ? 'high' : ''}" style="width:${ramPct}%"></div></div>
          <div class="stat-sub">${formatMB(node.ram_used_mb)} / ${formatMB(node.ram_total_mb)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Free Storage</div>
          <div class="stat-value">${formatMB(node.disk_free_mb)}</div>
          <div class="stat-sub">Total: ${formatMB(node.disk_total_mb)}</div>
        </div>
        <div class="stat-card">
          <div class="stat-label">Host Details</div>
          <div class="stat-value" style="font-size:17px">${esc(node.hostname || node.name)}</div>
          <div class="stat-sub mono">${esc(node.lan_ip || 'outbound-ws')} · Page ${node.page_size || 4096}B</div>
        </div>
        ${androidCard}
      </div>

      <div class="panel">
        <div class="panel-header"><span>Capabilities &amp; Runtime Adapters</span></div>
        <div class="panel-body">
          <div class="appliance-meta">
            ${(node.adapters || []).map((a) => `<span class="chip chip-ok">adapter:${esc(a)}</span>`).join('')}
            ${(node.capabilities || []).map((c) => `<span class="chip">${esc(c)}</span>`).join('') || '<span class="muted">Awaiting heartbeat...</span>'}
          </div>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header">
          <span>Guests on ${esc(node.name)} (${guests.length})</span>
        </div>
        <div class="panel-body" style="padding:0">
          <table class="data-table">
            <thead>
              <tr>
                <th>Name / ID</th>
                <th>Status</th>
                <th>Adapter</th>
                <th>PID</th>
                <th>RAM</th>
                <th>Ports (Proxy)</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>${guestRows}</tbody>
          </table>
        </div>
      </div>
    `;

    $('node-create-guest')?.addEventListener('click', () => openCreateGuestModal(node.id));
    $('node-approve')?.addEventListener('click', () => approveNode(node.id));
    $('node-remove')?.addEventListener('click', () => deleteNode(node.id));

    document.querySelectorAll('[data-open-guest]').forEach((el) => {
      el.addEventListener('click', (e) => {
        e.preventDefault();
        state.guestTab = 'summary';
        selectView('guest', node.id, el.dataset.openGuest);
      });
    });
    document.querySelectorAll('[data-open-console]').forEach((el) => {
      el.addEventListener('click', () => {
        state.guestTab = 'console';
        selectView('guest', node.id, el.dataset.openConsole);
      });
    });
    document.querySelectorAll('[data-gact]').forEach((el) => {
      el.addEventListener('click', () => runGuestAction(node.id, el.dataset.gid, el.dataset.gact));
    });
  }

  // --- Guest View ---
  function updateGuestHeaderOnly() {
    const g = findGuest(state.selected.nodeId, state.selected.guestId);
    const badge = $('guest-status-badge');
    if (g && badge) {
      badge.textContent = g.status;
      badge.className = 'chip ' + (g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : ''));
    }
  }

  function renderGuestView() {
    const node = findNode(state.selected.nodeId);
    const g = findGuest(state.selected.nodeId, state.selected.guestId);
    if (!node || !g) {
      selectView(node ? 'node' : 'datacenter', node?.id || null);
      return;
    }

    const stCls = g.status === 'RUNNING' ? 'chip-ok' : (g.status === 'FAILED' ? 'chip-err' : '');
    const isRunning = g.status === 'RUNNING';

    let tabBody = '';
    if (state.guestTab === 'summary') {
      tabBody = renderGuestSummaryTab(node, g);
    } else if (state.guestTab === 'console') {
      tabBody = renderGuestConsoleTab(node, g);
    } else if (state.guestTab === 'logs') {
      tabBody = renderGuestLogsTab();
    } else if (state.guestTab === 'snapshots') {
      tabBody = renderGuestSnapshotsTab(node, g);
    }

    $('main-content').innerHTML = `
      <div class="view-header">
        <div class="view-title">
          <h2>${esc(g.name)}</h2>
          <span id="guest-status-badge" class="chip ${stCls}">${esc(g.status)}</span>
          <span class="chip mono">${esc(g.adapter)}</span>
          <span class="muted mono" style="font-size:12px">on ${esc(node.name)}</span>
        </div>
        <div class="toolbar">
          <button class="btn btn-success" id="g-start" ${isRunning || !node.online ? 'disabled' : ''}>Start</button>
          <button class="btn btn-secondary" id="g-stop" ${!isRunning || !node.online ? 'disabled' : ''}>Stop</button>
          <button class="btn btn-secondary" id="g-restart" ${!node.online ? 'disabled' : ''}>Restart</button>
          <button class="btn btn-secondary" id="g-clone" ${!node.online ? 'disabled' : ''}>Clone</button>
          <button class="btn btn-danger" id="g-delete" ${!node.online ? 'disabled' : ''}>Delete</button>
        </div>
      </div>

      <div class="tabs">
        <div class="tab ${state.guestTab === 'summary' ? 'active' : ''}" data-tab="summary">Summary</div>
        <div class="tab ${state.guestTab === 'console' ? 'active' : ''}" data-tab="console">Console</div>
        <div class="tab ${state.guestTab === 'logs' ? 'active' : ''}" data-tab="logs">Logs</div>
        <div class="tab ${state.guestTab === 'snapshots' ? 'active' : ''}" data-tab="snapshots">Snapshots</div>
      </div>

      <div id="guest-tab-body">${tabBody}</div>
    `;

    $('g-start')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'start'));
    $('g-stop')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'stop'));
    $('g-restart')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'restart'));
    $('g-clone')?.addEventListener('click', () => cloneGuest(node.id, g));
    $('g-delete')?.addEventListener('click', () => runGuestAction(node.id, g.id, 'delete'));

    document.querySelectorAll('.tab').forEach((tab) => {
      tab.addEventListener('click', () => {
        const next = tab.dataset.tab;
        if (next === state.guestTab) return;
        closeConsoleWS();
        clearLogsTimer();
        state.guestTab = next;
        renderGuestView();
      });
    });

    if (state.guestTab === 'console') {
      initConsoleTab(node.id, g.id);
    } else if (state.guestTab === 'logs') {
      initLogsTab(node.id, g.id);
    } else if (state.guestTab === 'snapshots') {
      initSnapshotsTab(node.id, g);
    }
  }

  function renderGuestSummaryTab(node, g) {
    const portsHTML = (g.ports && g.ports.length > 0)
      ? g.ports.map((p) => {
          const svc = resolveServiceURL(node, g, p);
          const urlHint = svc.dedicated
            ? `<div class="muted mono" style="font-size:11px;margin-top:2px">${esc(svc.url)}</div>`
            : '';
          return `
            <div class="kv-row">
              <span class="kv-k">${esc(p.name || 'http')} (guest :${p.guest}${p.lan ? ` / LAN :${p.lan}` : ''})${urlHint}</span>
              <span class="kv-v">
                <a class="btn btn-primary btn-sm" href="${esc(svc.url)}" target="_blank" rel="noopener">Open Service &#8599;</a>
              </span>
            </div>
          `;
        }).join('')
      : '<p class="muted">No service ports configured for this guest.</p>';

    return `
      <div class="kv-grid">
        <div class="panel">
          <div class="panel-header"><span>Guest Status</span></div>
          <div class="panel-body">
            <div class="kv-row"><span class="kv-k">Instance ID</span><span class="kv-v mono">${esc(g.id)}</span></div>
            <div class="kv-row"><span class="kv-k">Appliance</span><span class="kv-v">${esc(g.appliance || 'custom')}</span></div>
            <div class="kv-row"><span class="kv-k">Runtime Adapter</span><span class="kv-v mono">${esc(g.adapter)}</span></div>
            <div class="kv-row"><span class="kv-k">Status</span><span class="kv-v">${esc(g.status)}</span></div>
            <div class="kv-row"><span class="kv-k">PID</span><span class="kv-v mono">${g.pid || '-'}</span></div>
            <div class="kv-row"><span class="kv-k">Memory Usage</span><span class="kv-v mono">${formatMB(g.ram_mb)} (target ${formatMB(g.memory_target_mib)})</span></div>
            ${g.last_error ? `<div class="kv-row"><span class="kv-k">Last Error</span><span class="kv-v" style="color:var(--red)">${esc(g.last_error)}</span></div>` : ''}
          </div>
        </div>
        <div class="panel">
          <div class="panel-header"><span>Configuration &amp; Service Proxy</span></div>
          <div class="panel-body">
            <div class="kv-row"><span class="kv-k">Rootfs Path</span><span class="kv-v mono">${esc(g.rootfs_path || '-')}</span></div>
            <div class="kv-row"><span class="kv-k">Command</span><span class="kv-v mono">${esc((g.command || []).join(' '))}</span></div>
            <div style="margin-top:12px">
              <div class="stat-label" style="margin-bottom:6px">Exposed Services</div>
              ${portsHTML}
            </div>
          </div>
        </div>
      </div>
    `;
  }

  // --- Interactive PTY Console ---
  function renderGuestConsoleTab(node, g) {
    return `
      <div class="console-wrap">
        <div class="console-toolbar">
          <div>
            <span class="chip" id="console-state">Connecting...</span>
            <span class="muted mono" style="margin-left:8px;font-size:11.5px">${esc(node.name)} / ${esc(g.name)} (PTY WebSocket)</span>
          </div>
          <div class="toolbar">
            <button class="btn btn-sm btn-secondary" id="con-ctrlc">Send Ctrl+C</button>
            <button class="btn btn-sm btn-secondary" id="con-clear">Clear</button>
            <button class="btn btn-sm btn-secondary" id="con-reconnect">Reconnect</button>
          </div>
        </div>
        <div id="console-screen" class="console-screen" tabindex="0"></div>
        <form id="console-line-form" class="console-input-bar">
          <input id="console-line-input" type="text" placeholder="Type directly in terminal above, or enter a line here and press Enter..." autocomplete="off">
          <button type="submit" class="btn btn-primary btn-sm">Send Line</button>
        </form>
      </div>
    `;
  }

  function stripAnsi(str) {
    return str.replace(/\x1b\[[0-9;?]*[ -/]*[@-~]/g, '').replace(/\x1b\][^\x07]*\x07/g, '');
  }

  function appendConsoleOutput(chunk) {
    const screen = $('console-screen');
    if (!screen) return;
    // Normalize CRLF and handle basic backspace visually while keeping readable ANSI-stripped text
    let clean = stripAnsi(chunk).replace(/\r\n/g, '\n');
    state.consoleBuffer += clean;
    if (state.consoleBuffer.length > 120000) {
      state.consoleBuffer = state.consoleBuffer.slice(-100000);
    }
    screen.textContent = state.consoleBuffer;
    screen.scrollTop = screen.scrollHeight;
  }

  function closeConsoleWS() {
    if (state.consoleWS) {
      try { state.consoleWS.close(); } catch {}
      state.consoleWS = null;
    }
  }

  function initConsoleTab(nodeId, guestId) {
    const screen = $('console-screen');
    const badge = $('console-state');
    if (!screen) return;

    const connect = () => {
      closeConsoleWS();
      const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
      const url = `${proto}//${location.host}/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/console`;
      badge.textContent = 'Connecting...';
      badge.className = 'chip chip-warn';

      const ws = new WebSocket(url);
      state.consoleWS = ws;

      ws.onopen = () => {
        badge.textContent = 'Connected';
        badge.className = 'chip chip-ok';
        ws.send(JSON.stringify({ type: 'resize', cols: 120, rows: 32 }));
        screen.focus();
      };
      ws.onmessage = (ev) => {
        if (typeof ev.data === 'string') {
          appendConsoleOutput(ev.data);
        }
      };
      ws.onclose = () => {
        if (badge) {
          badge.textContent = 'Disconnected';
          badge.className = 'chip chip-err';
        }
      };
      ws.onerror = () => {
        if (badge) {
          badge.textContent = 'Error';
          badge.className = 'chip chip-err';
        }
      };
    };

    const sendRaw = (data) => {
      if (state.consoleWS && state.consoleWS.readyState === WebSocket.OPEN) {
        state.consoleWS.send(JSON.stringify({ type: 'input', data }));
      }
    };

    screen.addEventListener('keydown', (e) => {
      if (!state.consoleWS || state.consoleWS.readyState !== WebSocket.OPEN) return;
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'c' && window.getSelection()?.toString()) {
        return; // allow copy when text selected
      }
      let seq = null;
      if (e.ctrlKey && e.key.length === 1) {
        const code = e.key.toUpperCase().charCodeAt(0) - 64;
        if (code >= 1 && code <= 26) seq = String.fromCharCode(code);
      } else if (e.key === 'Enter') seq = '\r';
      else if (e.key === 'Backspace') seq = '\x7f';
      else if (e.key === 'Tab') seq = '\t';
      else if (e.key === 'Escape') seq = '\x1b';
      else if (e.key === 'ArrowUp') seq = '\x1b[A';
      else if (e.key === 'ArrowDown') seq = '\x1b[B';
      else if (e.key === 'ArrowRight') seq = '\x1b[C';
      else if (e.key === 'ArrowLeft') seq = '\x1b[D';
      else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) seq = e.key;

      if (seq !== null) {
        e.preventDefault();
        sendRaw(seq);
      }
    });

    screen.addEventListener('paste', (e) => {
      const txt = e.clipboardData?.getData('text');
      if (txt) {
        e.preventDefault();
        sendRaw(txt);
      }
    });

    $('console-line-form')?.addEventListener('submit', (e) => {
      e.preventDefault();
      const inp = $('console-line-input');
      sendRaw(inp.value + '\n');
      inp.value = '';
    });
    $('con-ctrlc')?.addEventListener('click', () => sendRaw('\x03'));
    $('con-clear')?.addEventListener('click', () => { state.consoleBuffer = ''; screen.textContent = ''; });
    $('con-reconnect')?.addEventListener('click', connect);

    connect();
  }

  // --- Logs Tab ---
  function renderGuestLogsTab() {
    return `
      <div class="panel">
        <div class="panel-header">
          <span>Guest Console Logs</span>
          <div class="toolbar">
            <label class="checkbox-inline" style="font-size:12px">
              <input id="logs-auto-toggle" type="checkbox" ${state.logsAuto ? 'checked' : ''}> Auto-refresh
            </label>
            <button class="btn btn-sm btn-secondary" id="logs-refresh">Refresh</button>
          </div>
        </div>
        <div class="panel-body">
          <div id="guest-log-box" class="log-box">${esc(state.logs || 'Loading logs...')}</div>
        </div>
      </div>
    `;
  }

  function clearLogsTimer() {
    if (state.logsTimer) {
      clearInterval(state.logsTimer);
      state.logsTimer = null;
    }
  }

  function initLogsTab(nodeId, guestId) {
    const fetchLogs = async () => {
      try {
        const res = await api('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/logs?tail=300`);
        state.logs = stripAnsi(res.logs || '(no logs yet)');
        const box = $('guest-log-box');
        if (box) {
          box.textContent = state.logs;
          box.scrollTop = box.scrollHeight;
        }
      } catch (err) {
        const box = $('guest-log-box');
        if (box) box.textContent = 'Error loading logs: ' + err.message;
      }
    };

    $('logs-refresh')?.addEventListener('click', fetchLogs);
    $('logs-auto-toggle')?.addEventListener('change', (e) => {
      state.logsAuto = e.target.checked;
      clearLogsTimer();
      if (state.logsAuto) state.logsTimer = setInterval(fetchLogs, 2500);
    });

    fetchLogs();
    clearLogsTimer();
    if (state.logsAuto) {
      state.logsTimer = setInterval(fetchLogs, 2500);
    }
  }

  // --- Snapshots Tab ---
  function renderGuestSnapshotsTab(node, g) {
    const rows = state.snapshots.length === 0
      ? `<tr><td colspan="5" class="muted">No snapshots created yet. Creating a snapshot cleanly stops the guest and archives rootfs + data with SHA-256 verification.</td></tr>`
      : state.snapshots.map((s) => `
          <tr>
            <td><strong>${esc(s.name)}</strong><div class="muted mono" style="font-size:11px">${esc(s.id)}</div></td>
            <td>${esc(s.description || '-')}</td>
            <td class="mono">${formatBytes(s.size_bytes)}</td>
            <td class="mono" title="${esc(s.sha256)}">${esc((s.sha256 || '').slice(0, 16))}…</td>
            <td>
              <button class="btn btn-primary btn-sm" data-restore-snap="${esc(s.id)}">Restore</button>
            </td>
          </tr>
        `).join('');

    return `
      <div class="panel">
        <div class="panel-header">
          <span>Create Snapshot or Clone</span>
          <button class="btn btn-secondary btn-sm" id="snap-clone-btn">Clone Guest</button>
        </div>
        <div class="panel-body">
          <form id="form-create-snap" class="form-row" style="align-items:end">
            <div class="form-group" style="margin:0">
              <label for="snap-name">Snapshot Name</label>
              <input id="snap-name" type="text" placeholder="before-upgrade" required>
            </div>
            <div class="form-group" style="margin:0;display:flex;gap:8px;align-items:end">
              <div style="flex:1">
                <label for="snap-desc">Description (optional)</label>
                <input id="snap-desc" type="text" placeholder="Clean baseline">
              </div>
              <button type="submit" class="btn btn-primary">Take Snapshot</button>
            </div>
          </form>
        </div>
      </div>

      <div class="panel">
        <div class="panel-header"><span>Snapshots (${state.snapshots.length})</span></div>
        <div class="panel-body" style="padding:0">
          <table class="data-table">
            <thead>
              <tr><th>Name / ID</th><th>Description</th><th>Size</th><th>SHA-256</th><th>Action</th></tr>
            </thead>
            <tbody id="snapshots-tbody">${rows}</tbody>
          </table>
        </div>
      </div>
    `;
  }

  function initSnapshotsTab(nodeId, guest) {
    const loadSnaps = async () => {
      try {
        const res = await api('GET', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots`);
        state.snapshots = res.snapshots || [];
        if (state.selected.type === 'guest' && state.guestTab === 'snapshots') {
          $('guest-tab-body').innerHTML = renderGuestSnapshotsTab(findNode(nodeId), guest);
          bindSnapEvents();
        }
      } catch (err) {
        showToast('Failed to list snapshots: ' + err.message, true);
      }
    };

    const bindSnapEvents = () => {
      $('snap-clone-btn')?.addEventListener('click', () => cloneGuest(nodeId, guest));
      $('form-create-snap')?.addEventListener('submit', async (e) => {
        e.preventDefault();
        const name = $('snap-name').value.trim();
        const description = $('snap-desc').value.trim();
        try {
          showToast('Creating snapshot...');
          await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots`, { name, description });
          showToast('Snapshot created');
          await refreshAll(false);
          loadSnaps();
        } catch (err) {
          showToast('Snapshot failed: ' + err.message, true);
        }
      });
      document.querySelectorAll('[data-restore-snap]').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const snapId = btn.dataset.restoreSnap;
          if (!confirm(`Restore snapshot ${snapId}? Current guest filesystem will be replaced.`)) return;
          try {
            showToast('Restoring snapshot...');
            await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/snapshots/${encodeURIComponent(snapId)}/restore`);
            showToast('Snapshot restored');
            await refreshAll(true);
          } catch (err) {
            showToast('Restore failed: ' + err.message, true);
          }
        });
      });
    };

    bindSnapEvents();
    loadSnaps();
  }

  // --- Actions ---
  async function approveNode(nodeId) {
    try {
      await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/approve`);
      showToast('Node approved');
      await refreshAll(true);
    } catch (err) {
      showToast(err.message, true);
    }
  }

  async function deleteNode(nodeId) {
    if (!confirm(`Remove node ${nodeId} from cluster?`)) return;
    try {
      await api('DELETE', `/api/v1/nodes/${encodeURIComponent(nodeId)}`);
      showToast('Node removed');
      if (state.selected.nodeId === nodeId) selectView('datacenter');
      await refreshAll(true);
    } catch (err) {
      showToast(err.message, true);
    }
  }

  async function runGuestAction(nodeId, guestId, action) {
    if (action === 'delete' && !confirm(`Permanently delete guest ${guestId}?`)) return;
    try {
      if (action === 'delete') {
        await api('DELETE', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}`);
        showToast('Guest deleted');
        if (state.selected.guestId === guestId) {
          selectView('node', nodeId);
        }
      } else {
        await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guestId)}/${action}`);
        showToast(`Guest ${action} succeeded`);
      }
      await refreshAll(true);
    } catch (err) {
      showToast(`${action} failed: ${err.message}`, true);
    }
  }

  async function cloneGuest(nodeId, guest) {
    const newName = prompt('Name for cloned guest:', guest.name + '-clone');
    if (!newName) return;
    try {
      showToast('Cloning guest...');
      const cloned = await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances/${encodeURIComponent(guest.id)}/clone`, { new_name: newName });
      showToast(`Cloned to ${cloned.name}`);
      await refreshAll(true);
    } catch (err) {
      showToast('Clone failed: ' + err.message, true);
    }
  }

  // --- Modals ---
  function openCreateGuestModal(defaultNodeId = null, defaultAppliance = '') {
    const onlineNodes = state.nodes.filter((n) => n.online && n.approved);
    const nodeSel = $('cg-node');
    nodeSel.innerHTML = onlineNodes.length === 0
      ? '<option value="">No online nodes available</option>'
      : onlineNodes.map((n) => `<option value="${esc(n.id)}">${esc(n.name)} (${esc(n.arch)} · ${formatMB(n.ram_total_mb - n.ram_used_mb)} free)</option>`).join('');
    if (defaultNodeId && onlineNodes.some((n) => n.id === defaultNodeId)) {
      nodeSel.value = defaultNodeId;
    }

    const appSel = $('cg-appliance');
    appSel.innerHTML = '<option value="">Custom Guest</option>' +
      state.appliances.map((a) => `<option value="${esc(a.metadata.name)}">${esc(a.metadata.displayName || a.metadata.name)} (${esc(a.metadata.name)})</option>`).join('');

    const applyAppliance = (name) => {
      const a = state.appliances.find((x) => x.metadata.name === name);
      if (!a) {
        $('cg-name').value = 'guest-' + Math.floor(100 + Math.random() * 900);
        $('cg-command').value = '/bin/sh -i';
        $('cg-rootfs').value = '';
        $('cg-mem').value = 512;
        $('cg-guest-port').value = '';
        $('cg-lan-port').value = '';
        return;
      }
      $('cg-name').value = `${a.metadata.name}-${Math.floor(10 + Math.random() * 89)}`;
      $('cg-adapter').value = a.runtime.adapter || 'linux-pocketlinux';
      $('cg-command').value = (a.start.command || []).join(' ');
      $('cg-rootfs').value = a.image.url || a.image.local || '';
      $('cg-mem').value = a.resources.memoryTargetMiB || 512;
      const p0 = (a.ports && a.ports[0]) || null;
      $('cg-guest-port').value = p0 ? p0.guest : '';
      $('cg-lan-port').value = p0 && p0.lan ? p0.lan : '';
    };

    appSel.onchange = () => applyAppliance(appSel.value);
    appSel.value = defaultAppliance || '';
    applyAppliance(appSel.value);

    $('cg-error').classList.add('hidden');
    $('modal-create-guest').classList.remove('hidden');
  }

  async function generatePairing(requireApproval = false, updateDC = false) {
    try {
      const res = await api('POST', '/api/v1/cluster/pairing', { require_approval: requireApproval });
      state.pairing = res;
      if (!$('modal-pairing').classList.contains('hidden')) {
        $('modal-pairing-body').innerHTML = renderPairingBlock(res);
        bindCopyButtons();
      }
      if (updateDC && state.selected.type === 'datacenter') {
        const dcBody = $('dc-pairing-body');
        if (dcBody) {
          dcBody.innerHTML = renderPairingBlock(res);
          bindCopyButtons();
        }
      }
    } catch (err) {
      showToast('Failed to generate pairing code: ' + err.message, true);
    }
  }

  function openPairingModal() {
    $('modal-pairing').classList.remove('hidden');
    const reqApproval = $('pairing-require-approval').checked;
    generatePairing(reqApproval, true);
  }

  // --- Event Wiring & Boot ---
  function bindGlobalEvents() {
    $('login-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      $('login-error').classList.add('hidden');
      try {
        await api('POST', '/api/v1/auth/login', {
          username: $('login-user').value.trim(),
          password: $('login-pass').value,
        });
        $('login-pass').value = '';
        hideLogin();
        await refreshAll(true);
        generatePairing(false, true);
      } catch (err) {
        $('login-error').textContent = err.message;
        $('login-error').classList.remove('hidden');
      }
    });

    $('btn-logout').addEventListener('click', async () => {
      await fetch('/api/v1/auth/logout', { method: 'POST', credentials: 'same-origin' });
      showLogin();
    });

    $('btn-theme').addEventListener('click', () => {
      const html = document.documentElement;
      const next = html.dataset.theme === 'dark' ? 'light' : 'dark';
      html.dataset.theme = next;
      localStorage.setItem('droidve_theme', next);
    });

    const savedTheme = localStorage.getItem('droidve_theme');
    if (savedTheme) document.documentElement.dataset.theme = savedTheme;

    $('brand-home').addEventListener('click', () => selectView('datacenter'));
    $('btn-refresh').addEventListener('click', () => refreshAll(true));
    $('btn-create-guest').addEventListener('click', () => openCreateGuestModal());
    $('btn-add-node').addEventListener('click', () => openPairingModal());
    $('btn-regen-pairing').addEventListener('click', () => generatePairing($('pairing-require-approval').checked, true));
    $('pairing-require-approval').addEventListener('change', () => generatePairing($('pairing-require-approval').checked, true));

    $('tasks-toggle').addEventListener('click', () => {
      $('tasks-drawer').classList.toggle('collapsed');
    });

    document.querySelectorAll('.modal-close').forEach((btn) => {
      btn.addEventListener('click', () => {
        $(btn.dataset.close)?.classList.add('hidden');
      });
    });

    $('form-create-guest').addEventListener('submit', async (e) => {
      e.preventDefault();
      const errBox = $('cg-error');
      errBox.classList.add('hidden');

      const nodeId = $('cg-node').value;
      if (!nodeId) {
        errBox.textContent = 'No online node selected. Onboard a node first.';
        errBox.classList.remove('hidden');
        return;
      }

      const cmdRaw = $('cg-command').value.trim();
      const cmd = cmdRaw ? cmdRaw.match(/(?:[^\s"]+|"[^"]*")+/g).map((s) => s.replace(/^"|"$/g, '')) : [];
      const ports = [];
      const gPort = parseInt($('cg-guest-port').value, 10);
      const lPort = parseInt($('cg-lan-port').value, 10);
      if (gPort > 0) {
        ports.push({ name: 'http', guest: gPort, lan: lPort > 0 ? lPort : 0 });
      }

      const payload = {
        name: $('cg-name').value.trim(),
        appliance: $('cg-appliance').value,
        adapter: $('cg-adapter').value,
        command: cmd,
        rootfs_source: $('cg-rootfs').value.trim(),
        memory_target_mib: parseInt($('cg-mem').value, 10) || 512,
        ports,
        start: $('cg-start').checked,
      };

      try {
        const inst = await api('POST', `/api/v1/nodes/${encodeURIComponent(nodeId)}/instances`, payload);
        $('modal-create-guest').classList.add('hidden');
        showToast(`Created guest ${inst.name || payload.name}`);
        await refreshAll(false);
        state.guestTab = 'summary';
        selectView('guest', nodeId, inst.id || inst.instance?.id);
      } catch (err) {
        errBox.textContent = err.message;
        errBox.classList.remove('hidden');
      }
    });
  }

  async function boot() {
    bindGlobalEvents();
    try {
      await api('GET', '/api/v1/auth/me');
      hideLogin();
      await refreshAll(true);
      generatePairing(false, true);
    } catch {
      showLogin();
    }
    state.refreshTimer = setInterval(() => {
      if (state.authenticated) refreshAll(true);
    }, 4000);
  }

  boot();
})();
