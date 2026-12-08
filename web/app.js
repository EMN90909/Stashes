(function () {
  let state = { packages: [], selected: null, category: 'All', user: null };

  async function loadMe() {
    const res = await fetch('/api/v1/me');
    const data = await res.json();
    state.user = data.authenticated ? data.user : null;
    renderAuth();
  }

  function renderAuth() {
    const navAuth = document.getElementById('nav-auth');
    const gate = document.getElementById('auth-gate');
    if (navAuth) {
      if (state.user) {
        navAuth.innerHTML = `<span class="stashes-tag">@${esc(state.user.username)}</span><button id="btn-logout" class="btn-secondary">Sign out</button>`;
        document.getElementById('btn-logout').onclick = async () => {
          await fetch('/api/v1/auth/logout', { method: 'POST' });
          await loadMe();
        };
      } else {
        navAuth.innerHTML = `<a href="/auth/github" class="btn-gh">Sign in with GitHub</a>`;
      }
    }
    if (gate) {
      const submit = document.getElementById('publish-submit');
      if (state.user) {
        gate.innerHTML = `<div><strong>Signed in as @${esc(state.user.username)}</strong><div style="font-size:12px;color:#526a70">Ready to import public repos and publish .stash archives to Neonbase.</div></div><span class="stashes-tag">GITHUB VERIFIED</span>`;
        if (submit) submit.disabled = false;
      } else {
        gate.innerHTML = `<div><strong>GitHub sign-in required</strong><div style="font-size:12px;color:#526a70">Sign in with GitHub before publishing a .stash package.</div></div><a href="/auth/github" id="btn-signin-gh" class="btn-gh">Sign in with GitHub</a>`;
        if (submit) submit.disabled = true;
      }
    }
  }

  function esc(s) {
    return String(s || '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  async function loadPackages() {
    const q = (document.getElementById('registry-search')?.value || '').trim();
    const sort = document.getElementById('registry-sort')?.value || 'name';
    const cat = state.category === 'All' ? '' : state.category;
    const res = await fetch(`/api/v1/packages?q=${encodeURIComponent(q)}&category=${encodeURIComponent(cat)}&sort=${encodeURIComponent(sort)}`);
    const data = await res.json();
    state.packages = data.packages || [];
    renderDirectory();
  }

  function renderDirectory() {
    const results = document.getElementById('registry-results');
    const count = document.getElementById('registry-count');
    const resCount = document.getElementById('registry-result-count');
    const filters = document.getElementById('registry-filters');
    if (!results) return;

    if (count) count.textContent = `${state.packages.length} STASHES INDEXED (.STASH)`;
    if (resCount) resCount.textContent = `${state.packages.length} package${state.packages.length === 1 ? '' : 's'}`;

    if (filters && filters.childElementCount === 0) {
      const cats = ['All', 'Data & Formats', 'AI & Compute', 'Web & Network', 'Security', 'Tooling', 'Libraries'];
      filters.innerHTML = cats.map(c => `<button class="registry-filter" data-cat="${esc(c)}" aria-pressed="${state.category === c}">${esc(c)}</button>`).join('');
      filters.querySelectorAll('.registry-filter').forEach(btn => {
        btn.onclick = () => {
          state.category = btn.dataset.cat;
          filters.querySelectorAll('.registry-filter').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.cat === state.category)));
          loadPackages();
        };
      });
    }

    if (state.packages.length === 0) {
      results.innerHTML = `<div class="registry-empty"><strong>No matching stashes</strong><p>Try another query or <a href="/publish">publish a .stash package</a>.</p></div>`;
      return;
    }

    if (!state.selected || !state.packages.some(p => `${p.namespace}/${p.name}` === state.selected)) {
      state.selected = `${state.packages[0].namespace}/${state.packages[0].name}`;
    }

    results.innerHTML = state.packages.map(p => {
      const id = `${p.namespace}/${p.name}`;
      const sel = id === state.selected;
      return `<button class="registry-item" data-id="${esc(id)}" aria-pressed="${sel}">
        <div class="registry-item-main">
          <div class="registry-item-title"><strong>${esc(p.name)}</strong><span class="registry-item-scope">${esc(p.namespace)}/${esc(p.name)} · ${esc(p.license)}</span></div>
          <div class="registry-item-description">${esc(p.description)}</div>
        </div>
        <div class="registry-item-meta">
          <span class="registry-item-version">v${esc(p.latest_version)}</span>
          <span class="registry-item-scope">${esc(p.provider)}</span>
        </div>
      </button>`;
    }).join('');

    results.querySelectorAll('.registry-item').forEach(btn => {
      btn.onclick = () => {
        state.selected = btn.dataset.id;
        renderDirectory();
      };
    });

    const pkg = state.packages.find(p => `${p.namespace}/${p.name}` === state.selected);
    if (pkg) renderDetails(pkg);
  }

  function renderDetails(pkg) {
    const el = document.getElementById('registry-details');
    if (!el) return;
    const rel = (pkg.releases && pkg.releases[0]) || {};
    const dl = `/api/v1/packages/${encodeURIComponent(pkg.namespace)}/${encodeURIComponent(pkg.name)}/${encodeURIComponent(pkg.latest_version)}/download`;
    el.innerHTML = `
      <div class="registry-detail-overline"><span>${esc(pkg.category)}</span><span>${esc(pkg.license)}</span></div>
      <h3 class="registry-detail-name">${esc(pkg.name)}</h3>
      <p class="registry-detail-namespace">${esc(pkg.namespace)}/${esc(pkg.name)} @ v${esc(pkg.latest_version)}</p>
      <p class="registry-detail-description">${esc(pkg.description)}</p>
      <div class="registry-command">
        <div class="registry-command-head"><span class="registry-command-title">INSTALL VIA CLI</span></div>
        <pre class="registry-command-code">cli add ${esc(pkg.namespace)}/${esc(pkg.name)}</pre>
      </div>
      <div class="registry-command">
        <div class="registry-command-head"><span class="registry-command-title">PROJECT.NQON (LATEST)</span></div>
        <pre class="registry-command-code">packages {\n  ${esc(pkg.name)} = ">"\n}</pre>
      </div>
      <div class="registry-command">
        <div class="registry-command-head"><span class="registry-command-title">.STASH INTEGRITY</span></div>
        <pre class="registry-command-code">${esc(rel.archive_integrity || '')}\n${rel.bytes || 0} bytes · ${rel.files || 0} files</pre>
      </div>
      <div class="registry-detail-links">
        <a href="${dl}">Download .stash ↓</a>
        ${pkg.repository_url ? `<a href="${esc(pkg.repository_url)}" target="_blank" rel="noopener noreferrer">Source Repo ↗</a>` : ''}
      </div>`;
  }

  function initPublishForm() {
    const form = document.getElementById('publish-form');
    if (!form) return;
    form.onsubmit = async (e) => {
      e.preventDefault();
      const status = document.getElementById('publish-status');
      status.className = 'publish-status';
      status.textContent = 'Importing repository and packing .stash archive…';
      const payload = {
        name: document.getElementById('pkg-name').value.trim(),
        version: document.getElementById('pkg-version').value.trim(),
        license: document.getElementById('pkg-license').value,
        description: document.getElementById('pkg-desc').value.trim(),
        repository_url: document.getElementById('pkg-repo').value.trim(),
        category: document.getElementById('pkg-category').value,
      };
      const res = await fetch('/api/v1/publish', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await res.json();
      if (!res.ok) {
        status.className = 'publish-status err';
        status.textContent = data.error || 'Publish failed';
        return;
      }
      status.className = 'publish-status ok';
      status.innerHTML = `Published <strong>${esc(data.package.namespace)}/${esc(data.package.name)}@${esc(data.package.latest_version)}</strong> (.stash). <a href="/">View in Directory →</a>`;
    };
  }

  async function navigate(url, push = true) {
    if (!url || url.startsWith('http') || url.startsWith('#')) return;
    const res = await fetch(url, { headers: { 'X-Stashes-Partial': '1' } });
    if (!res.ok) { window.location.href = url; return; }
    const html = await res.text();
    const next = new DOMParser().parseFromString(html, 'text/html');
    const shell = next.querySelector('.stashes-shell');
    if (!shell) { window.location.href = url; return; }
    document.querySelector('.stashes-shell')?.replaceWith(shell);
    document.title = next.title || document.title;
    if (push) history.pushState({}, '', url);
    state.selected = null;
    await loadMe();
    if (document.getElementById('registry-results')) {
      document.getElementById('registry-search')?.addEventListener('input', loadPackages);
      document.getElementById('registry-sort')?.addEventListener('change', loadPackages);
      await loadPackages();
    }
    initPublishForm();
    window.scrollTo({ top: 0, behavior: 'instant' });
  }

  document.addEventListener('click', (event) => {
    const link = event.target.closest('a[href]');
    if (!link || link.target === '_blank' || link.origin !== location.origin) return;
    const url = new URL(link.href);
    if (url.pathname === location.pathname && !url.search) return;
    event.preventDefault();
    navigate(url.pathname + url.search);
  });
  window.addEventListener('popstate', () => navigate(location.pathname + location.search, false));

  document.addEventListener('DOMContentLoaded', async () => {
    await loadMe();
    if (document.getElementById('registry-results')) {
      document.getElementById('registry-search')?.addEventListener('input', loadPackages);
      document.getElementById('registry-sort')?.addEventListener('change', loadPackages);
      await loadPackages();
    }
    initPublishForm();
  });
})();
