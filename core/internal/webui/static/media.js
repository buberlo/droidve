(() => {
  const open = document.getElementById('open-user-media');
  if (!open) return;
  open.onclick = async () => {
    const main = document.getElementById('main-content');
    main.innerHTML = '<div class="view-header"><h2>User media</h2></div><p class="muted">Loading…</p>';
    try {
      const res = await fetch('/api/v1/media', { credentials: 'same-origin' });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || 'Could not list media');
      const rows = (data.media || []).map(m => `<tr><td>${m.kind}</td><td>${m.name}</td><td class="mono">${m.sha256}</td><td><button class="btn btn-sm" data-del="${m.id}">Delete</button></td></tr>`).join('') || '<tr><td colspan="4">No user media imported.</td></tr>';
      const kinds = Object.keys(data.kinds || {}).map(k => `<option value="${k}">${k}</option>`).join('');
      main.innerHTML = `<div class="view-header"><h2>User media</h2></div>
        <p class="muted">${data.note || ''}</p>
        <form id="media-import">
          <select name="kind">${kinds}</select>
          <input name="sha256" placeholder="SHA-256" required>
          <input name="file" type="file" required>
          <button class="btn btn-primary">Import</button>
        </form>
        <table class="data-table"><thead><tr><th>Kind</th><th>Name</th><th>SHA-256</th><th></th></tr></thead><tbody>${rows}</tbody></table>`;
      main.querySelector('#media-import').onsubmit = async (e) => {
        e.preventDefault();
        const body = new FormData(e.target);
        const up = await fetch('/api/v1/media', { method: 'POST', credentials: 'same-origin', body });
        const out = await up.json();
        if (!up.ok) { alert(out.error || 'Import failed'); return; }
        open.onclick();
      };
      main.querySelectorAll('[data-del]').forEach(btn => btn.onclick = async () => {
        await fetch('/api/v1/media/' + btn.dataset.del, { method: 'DELETE', credentials: 'same-origin' });
        open.onclick();
      });
    } catch (err) {
      main.innerHTML = `<div class="view-header"><h2>User media</h2></div><p>${err.message}</p>`;
    }
  };
})();
