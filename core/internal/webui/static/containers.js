(() => {
  const esc = (str) => String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');

  function nodeId() {
    const nodes = window.dveState?.nodes || [];
    return window.dveState?.selected?.nodeId || nodes[0]?.id || '';
  }

  async function api(method, path, body) {
    const opts = { method, credentials: 'same-origin', headers: {} };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(path, opts);
    const text = await res.text();
    let data = {};
    if (text) {
      try { data = JSON.parse(text); } catch { data = { raw: text }; }
    }
    if (!res.ok) throw new Error(data.error || `HTTP ${res.status}`);
    return data;
  }

  window.dveRenderContainers = async function () {
    const main = document.getElementById('main-content');
    const node = nodeId();
    if (!node) {
      main.innerHTML = '<div class="view-header"><h2>Containers</h2></div><p class="muted">Connect a worker before managing containers.</p>';
      return;
    }
    main.innerHTML = '<div class="view-header"><h2>Containers</h2></div><p class="muted">Loading container state…</p>';
    try {
      const base = '/api/v1/nodes/' + encodeURIComponent(node) + '/containers';
      const [backends, images, list, volumes] = await Promise.all([
        api('GET', base + '/backends'),
        api('GET', base + '/images'),
        api('GET', base),
        api('GET', base + '/volumes'),
      ]);
      const backendRows = (backends || []).map(b => `<tr><td>${esc(b.title)}</td><td>${b.available ? 'Ready' : 'Unavailable'}</td><td>${esc(b.detail)}</td></tr>`).join('');
      const imageRows = (images || []).map(img => `<tr><td>${esc(img.reference)}</td><td class="mono">${esc(img.digest || img.id)}</td><td>${esc(img.backend)}</td></tr>`).join('') || '<tr><td colspan="3">No images pulled.</td></tr>';
      const containerRows = (list || []).map(c => `<tr>
        <td>${esc(c.name)}</td><td>${esc(c.image)}</td><td>${esc(c.status)}</td><td>${esc(c.backend)}</td>
        <td>
          <button class="btn btn-sm" data-ctr-start="${esc(c.id)}">Start</button>
          <button class="btn btn-sm" data-ctr-stop="${esc(c.id)}">Stop</button>
          <button class="btn btn-sm" data-ctr-logs="${esc(c.id)}">Logs</button>
          <button class="btn btn-sm" data-ctr-remove="${esc(c.id)}">Remove</button>
        </td></tr>`).join('') || '<tr><td colspan="5">No containers.</td></tr>';
      const volumeRows = (volumes || []).map(v => `<tr><td>${esc(v.name)}</td><td class="mono">${esc(v.path || '')}</td></tr>`).join('') || '<tr><td colspan="2">No volumes.</td></tr>';
      main.innerHTML = `<div class="view-header"><div class="view-title"><h2>Containers</h2></div><span class="muted">Experimental</span></div>
        <p class="muted">Containers are separate from App Store guests. The userspace backend shares the worker identity and is not a security boundary. Podroid, Rosetta and Linxr stay listed until those engines can ship.</p>
        <h3>Backends</h3><table class="data-table"><thead><tr><th>Backend</th><th>Status</th><th>Detail</th></tr></thead><tbody>${backendRows}</tbody></table>
        <h3>Images</h3>
        <form id="ctr-pull" class="inline-form"><input name="reference" placeholder="alpine:3.21 or /path/rootfs.tar" required> <button class="btn btn-primary">Pull</button></form>
        <table class="data-table"><thead><tr><th>Reference</th><th>Digest</th><th>Backend</th></tr></thead><tbody>${imageRows}</tbody></table>
        <h3>Run</h3>
        <form id="ctr-run" class="inline-form">
          <input name="name" placeholder="name" required>
          <input name="image" placeholder="image" required>
          <input name="command" placeholder="command, optional">
          <input name="port" placeholder="host:guest, optional">
          <button class="btn btn-primary">Run</button>
        </form>
        <table class="data-table"><thead><tr><th>Name</th><th>Image</th><th>Status</th><th>Backend</th><th></th></tr></thead><tbody>${containerRows}</tbody></table>
        <h3>Volumes</h3>
        <form id="ctr-volume" class="inline-form"><input name="name" placeholder="volume name" required> <button class="btn">Create volume</button></form>
        <table class="data-table"><thead><tr><th>Name</th><th>Path</th></tr></thead><tbody>${volumeRows}</tbody></table>
        <h3>Compose</h3>
        <form id="ctr-compose"><textarea name="yaml" rows="8" placeholder="services:\\n  web:\\n    image: alpine:3.21"></textarea><div><button class="btn btn-primary">Apply compose</button></div></form>
        <pre id="ctr-logs" class="muted" hidden></pre>`;
      const reload = () => window.dveRenderContainers();
      main.querySelector('#ctr-pull').onsubmit = async (e) => {
        e.preventDefault();
        await api('POST', base + '/images/pull', { reference: e.target.reference.value.trim() });
        reload();
      };
      main.querySelector('#ctr-run').onsubmit = async (e) => {
        e.preventDefault();
        const command = e.target.command.value.trim();
        const port = e.target.port.value.trim();
        const body = { name: e.target.name.value.trim(), image: e.target.image.value.trim() };
        if (command) body.command = command.split(/\s+/);
        if (port.includes(':')) {
          const [host, guest] = port.split(':');
          body.ports = [{ host: Number(host), guest: Number(guest), protocol: 'tcp' }];
        }
        await api('POST', base, body);
        reload();
      };
      main.querySelector('#ctr-volume').onsubmit = async (e) => {
        e.preventDefault();
        await api('POST', base + '/volumes', { name: e.target.name.value.trim() });
        reload();
      };
      main.querySelector('#ctr-compose').onsubmit = async (e) => {
        e.preventDefault();
        await api('POST', base + '/compose', { yaml: e.target.yaml.value });
        reload();
      };
      main.querySelectorAll('[data-ctr-start]').forEach(btn => btn.onclick = async () => { await api('POST', base + '/' + btn.dataset.ctrStart + '/start'); reload(); });
      main.querySelectorAll('[data-ctr-stop]').forEach(btn => btn.onclick = async () => { await api('POST', base + '/' + btn.dataset.ctrStop + '/stop'); reload(); });
      main.querySelectorAll('[data-ctr-remove]').forEach(btn => btn.onclick = async () => { await api('DELETE', base + '/' + btn.dataset.ctrRemove); reload(); });
      main.querySelectorAll('[data-ctr-logs]').forEach(btn => btn.onclick = async () => {
        const data = await api('GET', base + '/' + btn.dataset.ctrLogs + '/logs');
        const pre = document.getElementById('ctr-logs');
        pre.hidden = false;
        pre.textContent = data.logs || '';
      });
    } catch (err) {
      main.innerHTML = `<div class="view-header"><h2>Containers</h2></div><p class="muted">${esc(err.message)}</p>`;
    }
  };
})();
