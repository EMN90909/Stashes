(function () {
  let state = { packages: [], selected: null, category: 'All', user: null, page: 1, perPage: 50, total: 0, totalPages: 1 };

  async function loadMe() {
    try {
      const res = await fetch('/api/v1/me');
      if (!res.ok) throw new Error('Session unavailable');
      const data = await res.json();
      state.user = data.authenticated ? data.user : null;
    } catch (_) { state.user = null; }
    renderAuth();
  }

  function renderAuth() {
    const navAuth = document.getElementById('nav-auth');
    const gate = document.getElementById('auth-gate');
    if (navAuth) {
      if (state.user) {
        navAuth.innerHTML = `<a href="/packages" class="stashes-tag">Your packages</a><span class="stashes-tag">@${esc(state.user.username)}</span><button id="btn-logout" class="btn-secondary">Sign out</button>`;
        document.getElementById('btn-logout').onclick = async () => {
          await fetch('/api/v1/auth/signout', { method: 'POST' });
          await loadMe();
        };
      } else {
        navAuth.innerHTML = `<a href="/auth" class="btn-gh">Sign in</a>`;
      }
    }
    if (gate) {
      const submit = document.getElementById('publish-submit');
      if (state.user) {
        gate.innerHTML = `<div><strong>Signed in as @${esc(state.user.username)}</strong><div style="font-size:12px;color:#526a70">Ready to import public repos and publish .stash archives to Neonbase.</div></div><span class="stashes-tag">SIGNED IN</span>`;
        if (submit) submit.disabled = false;
      } else {
        gate.innerHTML = `<div><strong>Stashes sign-in required</strong><div style="font-size:12px;color:#526a70">Sign in with your Stashes account before publishing a .stash package.</div></div><a href="/auth" id="btn-signin-gh" class="btn-gh">Sign in</a>`;
        if (submit) submit.disabled = true;
      }
    }
  }

  function esc(s) {
    return String(s || '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  async function loadPackages() {
    const count = document.getElementById('registry-count');
    const results = document.getElementById('registry-results');
    const q = (document.getElementById('registry-search')?.value || '').trim();
    const sort = document.getElementById('registry-sort')?.value || 'name';
    const cat = state.category === 'All' ? '' : state.category;
    const page = state.page || 1;
    if (count) count.textContent = 'Loading the Neon catalog…';
    if (results && !state.packages.length) results.innerHTML = '<div class="registry-loading"><span class="loading-orb"></span><strong>Loading stashes</strong><p>Reading package metadata and release integrity from Neon.</p></div>';
    try {
      const res = await fetch(`/api/v1/packages?q=${encodeURIComponent(q)}&category=${encodeURIComponent(cat)}&sort=${encodeURIComponent(sort)}&page=${page}&per_page=${state.perPage}`);
      if (!res.ok) throw new Error('catalog request failed');
      const data = await res.json();
      state.packages = data.packages || [];
      state.total = data.count || 0;
      state.page = data.page || page;
      state.totalPages = data.total_pages || 1;
      renderDirectory();
    } catch (error) {
      if (count) count.textContent = 'Catalog unavailable';
      if (results) results.innerHTML = '<div class="registry-empty registry-error"><strong>We could not load the catalog.</strong><p>Stashes is recovering the Neon connection. Refresh in a moment.</p><button class="btn-secondary" id="retry-catalog">Retry catalog</button></div>';
      document.getElementById('retry-catalog')?.addEventListener('click', loadPackages);
    }
  }

  function renderDirectory() {
    const results = document.getElementById('registry-results');
    const count = document.getElementById('registry-count');
    const resCount = document.getElementById('registry-result-count');
    const filters = document.getElementById('registry-filters');
    if (!results) return;

    if (count) count.textContent = `${state.packages.length} STASHES INDEXED (.STASH)`;
    if (resCount) resCount.textContent = `${state.total} package${state.total === 1 ? '' : 's'} · page ${state.page} of ${state.totalPages}`;

    if (filters && filters.childElementCount === 0) {
      const cats = ['All', 'Data & Formats', 'AI & Compute', 'Web & Network', 'Security', 'Tooling', 'Libraries'];
      filters.innerHTML = cats.map(c => `<button class="registry-filter" data-cat="${esc(c)}" aria-pressed="${state.category === c}">${esc(c)}</button>`).join('');
      filters.querySelectorAll('.registry-filter').forEach(btn => {
        btn.onclick = () => {
          state.category = btn.dataset.cat;
          state.page = 1;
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
      btn.onclick = () => openPackageModal(btn.dataset.id);
    });

    const pkg = state.packages.find(p => `${p.namespace}/${p.name}` === state.selected);
    if (pkg) renderDetails(pkg);
    renderPagination();
  }

  function renderPagination() {
    const nav = document.getElementById('registry-pagination');
    if (!nav) return;
    if (state.totalPages <= 1) { nav.innerHTML = ''; return; }
    nav.innerHTML = '<button class="btn-secondary" data-page="prev" ' + (state.page <= 1 ? 'disabled' : '') + '>← Previous</button>' +
      '<span>PAGE ' + state.page + ' / ' + state.totalPages + '</span>' +
      '<button class="btn-secondary" data-page="next" ' + (state.page >= state.totalPages ? 'disabled' : '') + '>Next →</button>';
    nav.querySelector('[data-page="prev"]')?.addEventListener('click', () => { state.page--; loadPackages(); });
    nav.querySelector('[data-page="next"]')?.addEventListener('click', () => { state.page++; loadPackages(); });
  }

  function openPackageModal(id) {
    const pkg = state.packages.find(p => p.namespace + '/' + p.name === id);
    if (!pkg) return;
    const modal = document.getElementById('package-modal');
    const content = document.getElementById('package-modal-content');
    if (!modal || !content) return;
    const releases = (pkg.releases || []).map(rel => '<li><strong>v' + esc(rel.version) + '</strong><span>' + esc(rel.published_at || '') + '</span><small>' + esc(rel.archive_integrity || '') + ' · ' + (rel.bytes || 0) + ' bytes</small></li>').join('');
    content.innerHTML = '<p class="registry-eyebrow">' + esc(pkg.category) + ' · ' + esc(pkg.license) + '</p>' +
      '<h2 id="package-modal-title">' + esc(pkg.namespace) + '/' + esc(pkg.name) + '</h2>' +
      '<p class="package-modal-description">' + esc(pkg.description || 'No description provided.') + '</p>' +
      '<div class="package-modal-grid"><div><span class="package-modal-label">AUTHOR</span><strong>' + esc(pkg.owner_github || pkg.owner_email || pkg.provider || 'Noqeri community') + '</strong></div><div><span class="package-modal-label">LATEST</span><strong>v' + esc(pkg.latest_version) + '</strong></div><div><span class="package-modal-label">SOURCE</span><a href="' + esc(pkg.repository_url || '#') + '" target="_blank" rel="noopener noreferrer">' + esc(pkg.repository_url || 'Registry migration') + ' ↗</a></div></div>' +
      '<div class="package-modal-release-head"><span>RELEASE HISTORY</span><span>' + (pkg.releases || []).length + ' versions</span></div><ol class="package-release-list">' + (releases || '<li>No releases yet.</li>') + '</ol>' +
      '<a class="btn-primary package-modal-download" href="/api/v1/packages/' + encodeURIComponent(pkg.namespace) + '/' + encodeURIComponent(pkg.name) + '/' + encodeURIComponent(pkg.latest_version) + '/download">Download latest .stash →</a>';
    modal.hidden = false;
    document.body.classList.add('modal-open');
  }

  function closePackageModal() {
    const modal = document.getElementById('package-modal');
    if (modal) modal.hidden = true;
    document.body.classList.remove('modal-open');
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
        <a href="/package/${encodeURIComponent(pkg.namespace)}/${encodeURIComponent(pkg.name)}">Permanent package page ↗</a>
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
      const file = document.getElementById('pkg-archive')?.files?.[0];
      if (file && file.size > 20 * 1024 * 1024) { status.className = 'publish-status err'; status.textContent = 'Archive exceeds the 20 MB limit.'; return; }
      if (file) { payload.archive_base64 = await new Promise((resolve,reject)=>{ const reader=new FileReader(); reader.onload=()=>resolve(String(reader.result).split(',')[1]); reader.onerror=reject; reader.readAsDataURL(file); }); }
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


  function initAuthForm() {
    const form = document.getElementById('auth-form');
    if (!form) return;
    const signin = document.getElementById('tab-signin'), signup = document.getElementById('tab-signup');
    const title = document.getElementById('auth-title'), description = document.getElementById('auth-description');
    const submit = document.getElementById('auth-submit'), username = document.getElementById('username-wrap');
    const password = document.getElementById('auth-password'), status = document.getElementById('auth-status');
    let mode = 'signin', pending = false;
    function setMode(next) {
      if (pending) return;
      mode = next;
      const create = mode === 'signup';
      signin.classList.toggle('active', !create);
      signup.classList.toggle('active', create);
      signin.setAttribute('aria-pressed', String(!create));
      signup.setAttribute('aria-pressed', String(create));
      username.hidden = !create;
      password.autocomplete = create ? 'new-password' : 'current-password';
      title.textContent = create ? 'Create your account.' : 'Welcome back.';
      if (description) description.textContent = create ? 'Join the Noqeri ecosystem and share your work.' : 'Sign in to publish and manage your packages.';
      submit.textContent = create ? 'Create account →' : 'Sign in →';
      status.textContent = '';
      status.className = 'publish-status';
    }
    signin.addEventListener('click', () => setMode('signin'));
    signup.addEventListener('click', () => setMode('signup'));
    setMode(new URLSearchParams(location.search).get('mode') === 'signup' ? 'signup' : 'signin');
    form.onsubmit = async (e) => {
      e.preventDefault();
      if (pending) return;
      pending = true;
      const create = mode === 'signup';
      const body = {email: document.getElementById('auth-email').value.trim(), password: password.value};
      if (create) body.username = document.getElementById('auth-username').value.trim();
      submit.disabled = signin.disabled = signup.disabled = true;
      form.setAttribute('aria-busy', 'true');
      status.className = 'publish-status';
      status.textContent = create ? 'Creating your account…' : 'Signing in…';
      try {
        const res = await fetch('/api/v1/auth/' + mode, {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)});
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || 'Authentication failed. Please try again.');
        status.className = 'publish-status ok';
        status.textContent = data.message || 'Signed in.';
        password.value = '';
        if (data.authenticated) { location.assign('/publish'); return; }
      } catch (error) {
        status.className = 'publish-status err';
        status.textContent = error instanceof TypeError ? 'Unable to connect. Check your connection and try again.' : error.message;
      } finally {
        pending = false;
        submit.disabled = signin.disabled = signup.disabled = false;
        form.removeAttribute('aria-busy');
      }
    };
  }
  async function initPackages() {
    const target=document.getElementById('user-packages'); if(!target)return;
    if(!state.user){ document.getElementById('packages-gate').innerHTML='<div class="auth-gate"><strong>Sign in required</strong><a href="/auth" class="btn-gh">Sign in</a></div>'; return; }
    const res=await fetch('/api/v1/me/packages'); if(!res.ok){target.textContent='Unable to load your packages.';return;} const data=await res.json();
    target.innerHTML=(data.packages||[]).map(p=>'<form class="package-edit-card" data-ns="'+esc(p.namespace)+'" data-name="'+esc(p.name)+'"><div><strong>'+esc(p.namespace)+'/'+esc(p.name)+'</strong><span class="stashes-tag">v'+esc(p.latest_version)+'</span></div><label>Name<input name="name" value="'+esc(p.name)+'"></label><label>Version<input name="version" value="'+esc(p.latest_version)+'"></label><label>Description<textarea name="description">'+esc(p.description)+'</textarea></label><button class="btn-primary">Save metadata</button><span class="edit-status"></span></form>').join('')||'<div class="registry-empty"><strong>No packages yet.</strong><p><a href="/publish">Publish your first package →</a></p></div>';
    target.querySelectorAll('.package-edit-card').forEach(form=>form.onsubmit=async e=>{e.preventDefault();const b=new FormData(form), status=form.querySelector('.edit-status');const res=await fetch('/api/v1/me/packages/'+encodeURIComponent(form.dataset.ns)+'/'+encodeURIComponent(form.dataset.name),{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:b.get('name'),version:b.get('version'),description:b.get('description')})});const d=await res.json();status.textContent=res.ok?'Saved':'Error: '+(d.error||'update failed');});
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
    initAuthForm();
    initPackages();
    document.querySelectorAll('[data-close-package]').forEach(el => el.addEventListener('click', closePackageModal));
    document.addEventListener('keydown', e => { if (e.key === 'Escape') closePackageModal(); });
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
    initAuthForm();
    initPackages();
  });
})();
