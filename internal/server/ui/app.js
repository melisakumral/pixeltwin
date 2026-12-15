/* pixeltwin dashboard: hash routing, live state over server-sent events,
   and one render function per page. No framework, no build step. */
(() => {
  'use strict';

  // ---------- token, theme ----------
  const params = new URLSearchParams(location.search);
  let token = params.get('token') || sessionStorage.getItem('pixeltwin-token') || '';
  if (params.get('token')) sessionStorage.setItem('pixeltwin-token', token);

  const root = document.documentElement;
  const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const setTheme = (t) => {
    root.dataset.theme = t;
    localStorage.setItem('pixeltwin-theme', t);
    document.getElementById('theme-label').textContent = t === 'light' ? 'Dawn' : 'Night';
    if (map) map.draw();
  };

  // ---------- helpers ----------
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const fmtBytes = (n) => {
    if (n < 1024) return n + ' B';
    const u = ['KiB', 'MiB', 'GiB', 'TiB'];
    let i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
    return n.toFixed(n < 10 ? 1 : 0) + ' ' + u[i];
  };
  const fmtNum = (n) => n.toLocaleString('en-US');
  const base = (p) => p.split('/').pop();
  const folder = (p) => (p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '.');
  const plural = (n, w) => `${fmtNum(n)} ${n === 1 ? w : w.endsWith('y') ? w.slice(0, -1) + 'ies' : w + 's'}`;
  const algoName = { phash: 'pHash', dhash: 'dHash', ahash: 'aHash', combined: 'Combined' };
  const fmtName = { png: 'PNG', jpeg: 'JPEG', gif: 'GIF' };
  const fmtColor = { png: 'var(--violet)', jpeg: 'var(--pink)', gif: 'var(--blue)' };

  async function api(path, opts = {}) {
    const res = await fetch(path, { ...opts, headers: { 'X-Pixeltwin-Token': token, 'Content-Type': 'application/json', ...(opts.headers || {}) } });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body.error || res.statusText);
    return body;
  }
  let stamp = '';
  const thumb = (id) => `/api/thumb?id=${id}&token=${encodeURIComponent(token)}&v=${encodeURIComponent(stamp)}`;

  // 64-bit hashes arrive as 16 hex digits; split them into two 32-bit
  // halves so distances can be counted with plain integer operations.
  const pc32 = (x) => {
    x -= (x >>> 1) & 0x55555555;
    x = (x & 0x33333333) + ((x >>> 2) & 0x33333333);
    return (Math.imul((x + (x >>> 4)) & 0x0f0f0f0f, 0x01010101) >>> 24);
  };
  const split = (h) => [parseInt(h.slice(0, 8), 16) >>> 0, parseInt(h.slice(8), 16) >>> 0];
  const ham = (a, b) => pc32((a[0] ^ b[0]) >>> 0) + pc32((a[1] ^ b[1]) >>> 0);
  function distance(x, y, algo) {
    if (algo === 'combined') return ham(x.h.a, y.h.a) + ham(x.h.d, y.h.d) + ham(x.h.p, y.h.p);
    const k = algo[0];
    return ham(x.h[k], y.h[k]);
  }
  const bitsOf = (hex) => {
    const out = [];
    for (const ch of hex) {
      const v = parseInt(ch, 16);
      for (let b = 3; b >= 0; b--) out.push((v >> b) & 1);
    }
    return out;
  };

  // ---------- state ----------
  let state = null;
  let images = [];
  let map = null;
  let route = { name: 'overview', q: new URLSearchParams() };
  let draft = null; // settings page selection before it is applied

  async function load() {
    try {
      const st = await api('/api/state');
      state = st;
      stamp = st.indexedAt || String(st.version);
      images = st.result.images.map((im) => ({ ...im, h: { a: split(im.hash.a), d: split(im.hash.d), p: split(im.hash.p) } }));
      if (!draft || draft.synced) draft = { algo: st.settings.algo, threshold: st.settings.threshold, synced: true };
      chrome();
      render();
    } catch (err) {
      showError('Cannot load the dashboard state: ' + err.message + (token ? '' : ' (open the link printed by pixeltwin serve, it carries the token)'));
    }
  }

  function showError(msg) {
    const b = $('error-banner');
    b.textContent = msg;
    b.hidden = !msg;
  }

  function chrome() {
    const r = state.result;
    $('side-root').textContent = state.root;
    $('app-version').textContent = state.app;
    $('nav-groups').textContent = r.stats.groups;
    showError(state.error ? 'Last scan failed: ' + state.error : '');
    progress(state.scanning, state.progress.done, state.progress.total);
  }

  function progress(scanning, done, total) {
    const text = $('scan-text');
    const fill = $('scan-fill');
    if (scanning) {
      text.textContent = total ? `Hashing ${fmtNum(done)} of ${fmtNum(total)}` : 'Walking the folders';
      fill.style.width = total ? (100 * done / total).toFixed(1) + '%' : '8%';
      return;
    }
    const when = state && state.indexedAt ? new Date(state.indexedAt).toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' }) : '';
    text.textContent = state ? `${plural(state.result.stats.images, 'image')} indexed${when ? ' at ' + when : ''}` : 'Loading';
    fill.style.width = state ? '100%' : '0';
  }

  // ---------- events ----------
  function connect() {
    const es = new EventSource('/api/events?token=' + encodeURIComponent(token));
    const dot = $('live-dot');
    const txt = $('live-text');
    es.onopen = () => { dot.className = 'dot live'; txt.textContent = 'live, watching for changes'; };
    es.onerror = () => { dot.className = 'dot down'; txt.textContent = 'reconnecting'; };
    es.addEventListener('state', (e) => {
      const v = JSON.parse(e.data).version;
      if (!state || v !== state.version) load();
    });
    es.addEventListener('progress', (e) => {
      const p = JSON.parse(e.data);
      progress(p.done < p.total, p.done, p.total);
    });
  }

  // ---------- routing ----------
  const titles = {
    overview: ['Overview', 'Visual fingerprints of every picture, grouped by likeness.'],
    starmap: ['Star map', 'Every image is a star; look-alikes pull each other into constellations.'],
    groups: ['Groups', 'Each constellation is one picture saved several times. The gold copy is the one to keep.'],
    compare: ['Compare', 'Two fingerprints side by side, bit by bit.'],
    settings: ['Settings', 'Choose the fingerprint and how close two images must be to count as twins.'],
    about: ['About', 'How pixeltwin sees a picture.'],
  };

  function parseRoute() {
    const h = location.hash.replace(/^#\/?/, '');
    const [name, query] = h.split('?');
    route = { name: titles[name] ? name : 'overview', q: new URLSearchParams(query || '') };
  }

  function render() {
    parseRoute();
    document.querySelectorAll('.nav a').forEach((a) => a.classList.toggle('active', a.dataset.route === route.name));
    document.querySelectorAll('.page').forEach((p) => p.classList.toggle('active', p.dataset.page === route.name));
    const [t, s] = titles[route.name];
    $('page-title').textContent = t;
    $('page-sub').textContent = s;
    document.title = `${t} · pixeltwin`;
    if (map && route.name !== 'starmap') map.stop();
    if (!state) return;
    ({ overview: renderOverview, starmap: renderStarmap, groups: renderGroups, compare: renderCompare, settings: renderSettings, about: renderAbout })[route.name]();
  }

  // ---------- shared drawings ----------
  const emptyArt = (kind) => `
    <svg viewBox="0 0 180 130" aria-hidden="true">
      <defs><radialGradient id="pl-${kind}" cx="35%" cy="35%"><stop offset="0" stop-color="#ffb3ec"/><stop offset="1" stop-color="#6b46d8"/></radialGradient></defs>
      <circle cx="30" cy="22" r="1.4" fill="currentColor" opacity=".6"/><circle cx="150" cy="30" r="1.8" fill="currentColor" opacity=".5"/>
      <circle cx="160" cy="100" r="1.2" fill="currentColor" opacity=".5"/><circle cx="20" cy="105" r="1.6" fill="currentColor" opacity=".4"/>
      <ellipse cx="90" cy="68" rx="62" ry="15" fill="none" stroke="var(--violet)" stroke-opacity=".5" stroke-dasharray="3 5"/>
      <circle cx="90" cy="64" r="30" fill="url(#pl-${kind})"/>
      <path d="M28 68a62 15 0 0 0 124 0" fill="none" stroke="var(--pink)" stroke-width="2" stroke-opacity=".8"/>
      <path d="M140 18l2 6 6 2-6 2-2 6-2-6-6-2 6-2z" fill="var(--gold)"/>
    </svg>`;

  function empty(kind, title, text) {
    return `<div class="empty">${emptyArt(kind)}<h3>${esc(title)}</h3><p>${text}</p></div>`;
  }

  function sparkline(values, w = 220, h = 44) {
    if (values.length < 2) return '';
    const max = Math.max(...values, 1);
    const step = w / (values.length - 1);
    const pts = values.map((v, i) => [i * step, h - 4 - (v / max) * (h - 8)]);
    const line = pts.map((p, i) => (i ? 'L' : 'M') + p[0].toFixed(1) + ' ' + p[1].toFixed(1)).join(' ');
    return `<svg class="mini" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none">
      <defs><linearGradient id="spk" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--pink)" stop-opacity=".45"/><stop offset="1" stop-color="var(--pink)" stop-opacity="0"/></linearGradient></defs>
      <path d="${line} L${w} ${h} L0 ${h} Z" fill="url(#spk)"/>
      <path d="${line}" fill="none" stroke="var(--pink)" stroke-width="1.8" vector-effect="non-scaling-stroke"/></svg>`;
  }

  function donut(parts, size = 58) {
    const r = size / 2 - 6;
    const c = 2 * Math.PI * r;
    const total = parts.reduce((s, p) => s + p.v, 0) || 1;
    let off = 0;
    const arcs = parts.map((p) => {
      const len = (p.v / total) * c;
      const a = `<circle cx="${size / 2}" cy="${size / 2}" r="${r}" fill="none" stroke="${p.c}" stroke-width="8" stroke-dasharray="${len} ${c - len}" stroke-dashoffset="${-off}" stroke-linecap="butt"/>`;
      off += len;
      return a;
    }).join('');
    return `<svg class="donut" viewBox="0 0 ${size} ${size}" style="transform:rotate(-90deg)"><circle cx="${size / 2}" cy="${size / 2}" r="${r}" fill="none" stroke="var(--line)" stroke-width="8"/>${arcs}</svg>`;
  }

  function orbitArt() {
    return `<svg class="orbit" viewBox="0 0 300 200" aria-hidden="true">
      <defs>
        <radialGradient id="core" cx="40%" cy="38%"><stop offset="0" stop-color="#fff2fb"/><stop offset=".45" stop-color="#ff8be0"/><stop offset="1" stop-color="#5b2bd6"/></radialGradient>
        <radialGradient id="halo"><stop offset="0" stop-color="#ff7ad9" stop-opacity=".45"/><stop offset="1" stop-color="#ff7ad9" stop-opacity="0"/></radialGradient>
      </defs>
      <circle cx="150" cy="100" r="92" fill="url(#halo)"/>
      <ellipse class="ring" cx="150" cy="100" rx="128" ry="74"/>
      <ellipse class="ring" cx="150" cy="100" rx="84" ry="50"/>
      <g class="spin"><circle cx="234" cy="100" r="9" fill="#ffd47e"/><circle cx="244" cy="92" r="5" fill="#ffd47e" opacity=".7"/></g>
      <g class="spin slow"><circle cx="22" cy="100" r="7" fill="#86d2ff"/><circle cx="32" cy="108" r="4" fill="#86d2ff" opacity=".7"/><circle cx="150" cy="26" r="5" fill="#a78bff"/></g>
      <circle cx="150" cy="100" r="34" fill="url(#core)"/>
      <circle cx="166" cy="100" r="34" fill="none" stroke="#fff" stroke-opacity=".5" stroke-width="1.5"/>
      <path d="M262 30l2.4 7.2 7.2 2.4-7.2 2.4-2.4 7.2-2.4-7.2-7.2-2.4 7.2-2.4z" fill="#fffaf0"/>
    </svg>`;
  }

  // ---------- overview ----------
  function renderOverview() {
    const r = state.result;
    const st = r.stats;
    const page = $('page-overview');
    if (!st.images && !state.scanning) {
      page.innerHTML = `<div class="card">${empty('ov', 'No images yet', 'pixeltwin found no PNG, JPEG or GIF files in this folder. Add some, or run <code>pixeltwin serve -demo</code> for the procedural demo set.')}</div>`;
      return;
    }
    const sizes = images.map((im) => im.bytes).sort((a, b) => b - a);
    const fmts = Object.entries(st.formats).sort((a, b) => b[1] - a[1]);
    const pctReclaim = st.totalBytes ? (100 * st.reclaimBytes / st.totalBytes) : 0;
    const top = [...r.groups].sort((a, b) => b.reclaim - a.reclaim).slice(0, 5);
    page.innerHTML = `
      <div class="card hero">
        <div>
          <div class="eyebrow">Constellation report</div>
          <h2>${plural(st.images, 'image')},<br><span class="grad">${plural(st.groups, 'twin group')}</span></h2>
          <p>${st.duplicates ? `${plural(st.duplicates, 'copy')} of ${plural(st.groups, 'picture')} could go. Keeping the best of each frees <b>${fmtBytes(st.reclaimBytes)}</b>.` : 'Every picture here is one of a kind.'} pixeltwin only suggests; it never deletes or moves a file.</p>
          <div class="chips">
            <span class="pill">fingerprint <b>${algoName[r.algo]}</b></span>
            <span class="pill">threshold <b>${r.threshold}</b> of ${state.algos.find((a) => a.algo === r.algo).maxDistance}</span>
            <span class="pill"><b>${fmtNum(st.unique)}</b> unique</span>
            ${st.failed ? `<span class="pill" style="color:var(--danger)"><b>${st.failed}</b> unreadable</span>` : ''}
          </div>
        </div>
        ${orbitArt()}
      </div>

      <div class="grid kpis">
        <div class="card kpi">
          <div class="label">Images indexed</div>
          <div class="value">${fmtNum(st.images)}</div>
          <div class="sub">${fmtBytes(st.totalBytes)} on disk</div>
          ${sparkline(sizes)}
        </div>
        <div class="card kpi">
          <div class="label">Twin groups</div>
          <div class="value">${fmtNum(st.groups)}</div>
          <div class="sub">${fmtNum(st.grouped)} in groups · ${fmtNum(st.unique)} unique</div>
          ${donut([{ v: st.grouped, c: 'var(--pink)' }, { v: st.unique, c: 'var(--violet)' }])}
          <div class="seg-legend" style="margin-top:18px"><span style="--c:var(--pink)">grouped</span><span style="--c:var(--violet)">unique</span></div>
        </div>
        <div class="card kpi">
          <div class="label">Reclaimable</div>
          <div class="value">${fmtBytes(st.reclaimBytes)}</div>
          <div class="sub">${pctReclaim.toFixed(1)}% of the library · ${plural(st.duplicates, 'duplicate')}</div>
          <div class="meter"><i style="width:${Math.min(100, pctReclaim).toFixed(1)}%"></i></div>
        </div>
        <div class="card kpi">
          <div class="label">Formats</div>
          <div class="value">${fmts.length ? fmtName[fmts[0][0]] || fmts[0][0] : '-'}</div>
          <div class="sub">${fmts.length ? `most common · ${fmts.length} formats` : 'none'}</div>
          <div class="seg">${fmts.map(([f, n]) => `<i style="flex:${n};background:${fmtColor[f] || 'var(--ink3)'}"></i>`).join('')}</div>
          <div class="seg-legend">${fmts.map(([f, n]) => `<span style="--c:${fmtColor[f] || 'var(--ink3)'}">${fmtName[f] || f} ${n}</span>`).join('')}</div>
        </div>
      </div>

      <div class="grid two">
        <div class="card spectrum">
          <h2>Distance spectrum</h2>
          <p class="hint">How far each image is from its closest look-alike. Everything left of the gold line has a twin.</p>
          ${spectrum()}
        </div>
        <div class="card">
          <h2>Brightest constellations</h2>
          <p class="hint">Groups that free the most space.</p>
          <div class="top-groups">${top.length ? top.map(topGroup).join('') : empty('tg', 'No twins', 'Nothing here looks alike at this threshold.')}</div>
        </div>
      </div>`;
  }

  function spectrum() {
    const r = state.result;
    const max = state.algos.find((a) => a.algo === r.algo).maxDistance;
    const bins = 32;
    const width = Math.max(1, Math.ceil((max + 1) / bins));
    const counts = new Array(Math.ceil((max + 1) / width)).fill(0);
    images.forEach((im) => { if (im.nearest >= 0) counts[Math.min(counts.length - 1, Math.floor(im.nearest / width))]++; });
    const W = 640, H = 190, pad = 24;
    const bw = (W - pad) / counts.length;
    const top = Math.max(...counts, 1);
    const bars = counts.map((n, i) => {
      const h = n ? Math.max(3, (n / top) * (H - 40)) : 0;
      const twin = i * width <= r.threshold;
      return `<rect x="${(pad + i * bw + 1.5).toFixed(1)}" y="${(H - 18 - h).toFixed(1)}" width="${Math.max(1, bw - 3).toFixed(1)}" height="${h.toFixed(1)}" rx="3" fill="${twin ? 'url(#bar-twin)' : 'url(#bar-far)'}"><title>${i * width}-${i * width + width - 1}: ${n}</title></rect>`;
    }).join('');
    const tx = pad + ((r.threshold + 1) / width) * bw;
    const ticks = [0, Math.round(max / 4), Math.round(max / 2), Math.round(3 * max / 4), max]
      .map((v) => `<text class="axis" x="${pad + (v / width) * bw}" y="${H}" text-anchor="middle">${v}</text>`).join('');
    return `<svg viewBox="0 0 ${W} ${H + 4}" preserveAspectRatio="none">
      <defs>
        <linearGradient id="bar-twin" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--pink)"/><stop offset="1" stop-color="var(--pink2)" stop-opacity=".55"/></linearGradient>
        <linearGradient id="bar-far" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="var(--violet)"/><stop offset="1" stop-color="var(--violet)" stop-opacity=".35"/></linearGradient>
      </defs>
      <text class="axis" x="0" y="12">${top}</text>
      <line x1="${pad}" x2="${W}" y1="${H - 18}" y2="${H - 18}" stroke="var(--line2)"/>
      ${bars}
      <line class="thr" x1="${tx}" x2="${tx}" y1="6" y2="${H - 18}"/>
      <text class="thr-label" x="${tx + 6}" y="18">threshold ${r.threshold}</text>
      ${ticks}
    </svg>`;
  }

  function topGroup(g) {
    const keep = images[g.keep];
    return `<a class="tg" href="#/groups?focus=${g.id}">
      <span class="strip">${g.members.slice(0, 5).map((id) => `<img src="${thumb(id)}" alt="" loading="lazy">`).join('')}</span>
      <span><div class="name">${esc(base(keep.path))}</div><div class="meta">${plural(g.members.length, 'copy')} · spread ${g.spread}</div></span>
      <span class="save">-${fmtBytes(g.reclaim)}</span></a>`;
  }

  // ---------- star map ----------
  let selected = null;
  function renderStarmap() {
    const r = state.result;
    const canvas = $('starmap');
    if (!map) {
      map = new window.StarMap(canvas, {
        reduced,
        thumb,
        onHover: (n, x, y) => tooltip(n, x, y),
        onSelect: (id) => { selected = id; mapSide(); },
      });
      $('map-reheat').onclick = () => map.reheat();
      $('map-fit').onclick = () => map.fit();
      $('map-labels').onchange = (e) => map.set({ labels: e.target.checked });
      $('map-faint').onchange = (e) => map.set({ faint: e.target.checked });
    }
    const emptyBox = $('map-empty');
    emptyBox.hidden = images.length > 0;
    emptyBox.innerHTML = images.length ? '' : empty('map', 'An empty sky', 'No images to place yet.');
    map.setData({ images, edges: r.edges, groups: r.groups, threshold: r.threshold, stamp });
    map.start();
    if (selected !== null && !images[selected]) selected = null;
    mapSide();
  }

  function tooltip(n, x, y) {
    const t = $('tooltip');
    if (!n) { t.hidden = true; return; }
    const im = images[n.id];
    t.innerHTML = `<div class="path">${esc(im.path)}</div><div>${im.width}×${im.height} · ${fmtName[im.format] || im.format} · ${fmtBytes(im.bytes)}</div>${im.group ? `<div style="color:${im.keep ? 'var(--gold)' : 'var(--pink)'}">${im.keep ? 'keep' : 'duplicate'} in group ${im.group}</div>` : '<div style="opacity:.7">no twin</div>'}`;
    t.hidden = false;
    t.style.left = Math.min(innerWidth - 270, x + 16) + 'px';
    t.style.top = (y + 14) + 'px';
  }

  function mapSide() {
    const side = $('map-side');
    const r = state.result;
    if (selected === null || !images[selected]) {
      const lone = images.filter((im) => !im.group).length;
      side.innerHTML = `
        <h2>Reading the sky</h2>
        <p class="hint">Each star is a thumbnail. Lines join images whose fingerprints are close; the closer they are, the stronger the pull. Nebulae mark twin groups.</p>
        <dl class="kv">
          <dt>Stars</dt><dd>${fmtNum(images.length)}</dd>
          <dt>Constellations</dt><dd>${fmtNum(r.groups.length)}</dd>
          <dt>Lone stars</dt><dd>${fmtNum(lone)}</dd>
          <dt>Links drawn</dt><dd>${fmtNum(r.edges.length)}</dd>
          <dt>Fingerprint</dt><dd>${algoName[r.algo]} ≤ ${r.threshold}</dd>
        </dl>
        <p class="hint">Hover a star for details, click to pin it, drag to move it. Scroll to zoom, drag the sky to pan.</p>`;
      return;
    }
    const im = images[selected];
    const g = im.group ? r.groups.find((x) => x.id === im.group) : null;
    side.innerHTML = `
      <img class="big" src="${thumb(im.id)}" alt="">
      <div class="path" style="margin-top:12px">${esc(im.path)}</div>
      <dl class="kv">
        <dt>Size</dt><dd>${im.width}×${im.height}</dd>
        <dt>Format</dt><dd>${fmtName[im.format] || im.format}</dd>
        <dt>File</dt><dd>${fmtBytes(im.bytes)}</dd>
        <dt>Closest twin</dt><dd>${im.nearest >= 0 ? 'distance ' + im.nearest : '-'}</dd>
        <dt>Role</dt><dd style="color:${im.keep ? 'var(--gold)' : im.group ? 'var(--pink)' : 'var(--ink2)'}">${im.keep ? 'keep' : im.group ? 'duplicate' : 'unique'}</dd>
        ${im.group ? `<dt>Keep score</dt><dd>${im.score.toFixed(1)}</dd>` : ''}
      </dl>
      <div class="actions">
        ${g ? `<a class="btn" href="#/groups?focus=${g.id}">Open group ${g.id}</a>` : ''}
        ${g && !im.keep ? `<a class="btn ghost" href="#/compare?a=${g.keep}&b=${im.id}">Compare</a>` : ''}
        <button class="btn ghost" type="button" id="map-clear">Clear</button>
      </div>`;
    $('map-clear').onclick = () => { selected = null; map.select(null); mapSide(); };
  }

  // ---------- groups ----------
  function renderGroups() {
    const r = state.result;
    const list = $('group-list');
    const search = $('group-search');
    const sort = $('group-sort');
    const draw = () => {
      const q = search.value.trim().toLowerCase();
      let gs = r.groups.filter((g) => !q || g.members.some((id) => images[id].path.toLowerCase().includes(q)));
      const by = {
        size: (a, b) => b.members.length - a.members.length || b.reclaim - a.reclaim,
        reclaim: (a, b) => b.reclaim - a.reclaim,
        spread: (a, b) => b.spread - a.spread,
        tight: (a, b) => a.spread - b.spread,
      }[sort.value];
      gs = gs.sort(by);
      $('group-note').textContent = `${plural(gs.length, 'group')} · ${fmtBytes(gs.reduce((s, g) => s + g.reclaim, 0))} reclaimable`;
      if (!r.groups.length) {
        list.innerHTML = `<div class="card">${empty('gr', 'No twins at this threshold', `Every image is at least ${r.threshold + 1} bits away from all the others. Raise the threshold in <a href="#/settings">Settings</a> to look for looser matches.`)}</div>`;
        return;
      }
      if (!gs.length) {
        list.innerHTML = `<div class="card">${empty('gs', 'Nothing matches', 'No group has a file with that name.')}</div>`;
        return;
      }
      list.innerHTML = gs.map(groupCard).join('');
      const focus = Number(route.q.get('focus'));
      if (focus) {
        const el = document.getElementById('group-' + focus);
        if (el) {
          el.scrollIntoView({ block: 'start', behavior: reduced ? 'auto' : 'smooth' });
          el.style.boxShadow = '0 0 0 2px var(--pink), var(--shadow)';
        }
      }
    };
    search.oninput = draw;
    sort.onchange = draw;
    draw();
  }

  function groupCard(g) {
    const keep = images[g.keep];
    const fmts = [...new Set(g.members.map((id) => fmtName[images[id].format] || images[id].format))].join(', ');
    return `<article class="card group" id="group-${g.id}">
      <header class="group-head">
        <span class="badge">${g.id}</span>
        <div><h3>${esc(base(keep.path).replace(/\.[^.]+$/, ''))}</h3><div class="meta">${plural(g.members.length, 'copy')} · ${fmts} · spread ${g.spread}</div></div>
        <div class="right"><div class="save">-${fmtBytes(g.reclaim)}</div><div class="meta">reclaimable of ${fmtBytes(g.bytes)}</div></div>
      </header>
      <div class="tiles">${g.members.map((id) => tile(images[id], g)).join('')}</div>
    </article>`;
  }

  function tile(im, g) {
    return `<div class="tile${im.keep ? ' keep' : ''}">
      <img src="${thumb(im.id)}" alt="${esc(base(im.path))}" loading="lazy">
      <span class="tag">${im.keep ? 'keep' : 'duplicate'}</span>
      ${im.keep ? '' : `<span class="dist" title="distance to the keep">d ${im.distance}</span>`}
      <div class="name" title="${esc(im.path)}">${esc(im.path)}</div>
      <div class="facts"><span>${im.width}×${im.height}</span><span>${fmtName[im.format] || im.format}</span><span>${fmtBytes(im.bytes)}</span></div>
      <div class="score" title="keep score ${im.score}"><i style="width:${Math.max(4, im.score)}%"></i></div>
      <div class="why">${esc((im.reasons || []).join(' · '))}</div>
      ${im.keep ? '' : `<a class="cmp" href="#/compare?a=${g.keep}&b=${im.id}">Compare with keep</a>`}
    </div>`;
  }

  // ---------- compare ----------
  let cmpSeq = 0;
  function renderCompare() {
    const r = state.result;
    const a = $('cmp-a');
    const b = $('cmp-b');
    const body = $('cmp-body');
    if (images.length < 2) {
      a.innerHTML = b.innerHTML = '';
      body.innerHTML = `<div class="card">${empty('cmp', 'Two images needed', 'Comparing needs at least two indexed images.')}</div>`;
      return;
    }
    const opts = [...images].sort((x, y) => x.path.localeCompare(y.path)).map((im) => `<option value="${im.id}">${esc(im.path)}</option>`).join('');
    a.innerHTML = opts;
    b.innerHTML = opts;
    let ia = Number(route.q.get('a'));
    let ib = Number(route.q.get('b'));
    if (!route.q.has('a') || !images[ia] || !images[ib]) {
      const g = r.groups[0];
      ia = g ? g.keep : 0;
      ib = g ? g.members[g.members.length - 1] : 1;
    }
    a.value = ia;
    b.value = ib;
    const go = () => { location.hash = `#/compare?a=${a.value}&b=${b.value}`; };
    a.onchange = go;
    b.onchange = go;
    $('cmp-swap').onclick = () => { location.hash = `#/compare?a=${b.value}&b=${a.value}`; };
    $('cmp-random').onclick = () => {
      if (!r.groups.length) return;
      const g = r.groups[Math.floor(Math.random() * r.groups.length)];
      const other = g.members[1 + Math.floor(Math.random() * (g.members.length - 1))];
      location.hash = `#/compare?a=${g.keep}&b=${other}`;
    };
    $('cmp-random').disabled = !r.groups.length;
    const seq = ++cmpSeq;
    api(`/api/compare?a=${ia}&b=${ib}`).then((c) => { if (seq === cmpSeq) body.innerHTML = compareView(c, images[ia], images[ib]); })
      .catch((err) => { body.innerHTML = `<div class="banner">${esc(err.message)}</div>`; });
  }

  function gauge(name, d, max, thr) {
    const R = 46, cx = 60, cy = 58;
    const pt = (f) => [cx - R * Math.cos(Math.PI * f), cy - R * Math.sin(Math.PI * f)];
    const arc = (f) => { const [x, y] = pt(f); return `M${cx - R} ${cy} A${R} ${R} 0 0 1 ${x.toFixed(1)} ${y.toFixed(1)}`; };
    const f = Math.min(1, d / max);
    const tf = Math.min(1, thr / max);
    const [tx, ty] = pt(tf);
    const color = d <= thr ? 'var(--pink)' : 'var(--violet)';
    return `<div class="gauge"><svg viewBox="0 0 120 66">
      <path d="${arc(1)}" fill="none" stroke="var(--line2)" stroke-width="9" stroke-linecap="round"/>
      ${f > 0 ? `<path d="${arc(f)}" fill="none" stroke="${color}" stroke-width="9" stroke-linecap="round"/>` : ''}
      ${thr >= 0 ? `<circle cx="${tx.toFixed(1)}" cy="${ty.toFixed(1)}" r="3.5" fill="var(--gold)"/>` : ''}
      <text x="60" y="56" text-anchor="middle" font-size="17" font-weight="800" fill="var(--ink)">${d}</text></svg>
      <div class="g-name">${name}</div><div class="g-val">of ${max}</div></div>`;
  }

  function compareView(c, A, B) {
    const r = state.result;
    const d = c.distances[r.algo];
    const word = d === 0 ? 'Identical' : c.twins ? 'Twins' : d <= 2 * r.threshold ? 'Related' : 'Different';
    const side = (im, which) => `<div class="card cmp-side">
      <div class="which">IMAGE ${which}</div>
      <img src="${thumb(im.id)}" alt="">
      <div class="path" style="margin-top:10px">${esc(im.path)}</div>
      <dl class="kv"><dt>Size</dt><dd>${im.width}×${im.height}</dd><dt>Format</dt><dd>${fmtName[im.format] || im.format}</dd><dt>File</dt><dd>${fmtBytes(im.bytes)}</dd>
      <dt>Role</dt><dd style="color:${im.keep ? 'var(--gold)' : im.group ? 'var(--pink)' : 'var(--ink2)'}">${im.keep ? 'keep' : im.group ? 'duplicate in group ' + im.group : 'unique'}</dd></dl></div>`;
    const maxOf = (a) => state.algos.find((x) => x.algo === a).maxDistance;
    const thrFor = (a) => (a === r.algo ? r.threshold : state.algos.find((x) => x.algo === a).defaultThreshold);
    const rows = [['ahash', 'aHash', 'brighter than the mean'], ['dhash', 'dHash', 'brighter than the right neighbour'], ['phash', 'pHash', 'DCT coefficient above the median']].map(([k, n, s]) => {
      const ba = bitsOf(c.a.hash[k[0]]);
      const bb = bitsOf(c.b.hash[k[0]]);
      const grid = (bits, cls = '') => `<div><div class="bitgrid ${cls}">${bits.map((v) => `<i class="${v ? 'on' : ''}"></i>`).join('')}</div>`;
      return `<div class="bit-row">
        <div class="algo">${n}<small>${s}</small></div>
        ${grid(ba)}<div class="bitcap">A</div></div>
        ${grid(ba.map((v, i) => v ^ bb[i]), 'xor')}<div class="bitcap">A xor B</div></div>
        ${grid(bb)}<div class="bitcap">B</div></div>
        <div class="hex">${c.a.hash[k[0]]}<br>${c.b.hash[k[0]]}<br><b style="color:${c.distances[k] <= thrFor(k) ? 'var(--pink)' : 'var(--ink)'}">${c.distances[k]} bits differ</b></div>
      </div>`;
    }).join('');
    return `<div class="cmp-grid">
        ${side(A, 'A')}
        <div class="card verdict">
          <div class="word ${c.twins ? 'twin' : ''}">${word}</div>
          <div class="line">${esc(c.verdict)}</div>
          <div class="gauges">${['phash', 'dhash', 'ahash', 'combined'].map((a) => gauge(algoName[a], c.distances[a], maxOf(a), thrFor(a))).join('')}</div>
          <div class="line">Gold dot: twin threshold</div>
        </div>
        ${side(B, 'B')}
      </div>
      <div class="card bits"><h2>Fingerprints, bit by bit</h2><p class="hint">Each hash is an 8×8 grid of yes/no answers about the picture. Pink cells in the middle grid are the bits that differ.</p>${rows}</div>`;
  }

  // ---------- settings ----------
  const algoText = {
    phash: 'DCT of a 32×32 grid, keeping the 8×8 lowest frequencies. Survives resizing, recompression and light crops. The default.',
    dhash: 'Asks whether each cell is brighter than its right neighbour. Robust to brightness changes; less so to crops.',
    ahash: 'Marks the cells brighter than the mean. The simplest; good for plain resizes, loose on smooth gradients.',
    combined: 'Adds the three distances (0 to 192), so all three fingerprints must agree.',
  };

  function previewGroups(algo, thr) {
    const n = images.length;
    const parent = images.map((_, i) => i);
    const find = (x) => { while (parent[x] !== x) { parent[x] = parent[parent[x]]; x = parent[x]; } return x; };
    for (let i = 0; i < n; i++) {
      for (let j = i + 1; j < n; j++) {
        if (distance(images[i], images[j], algo) <= thr) { const a = find(i), b = find(j); if (a !== b) parent[b] = a; }
      }
    }
    const groups = new Map();
    images.forEach((im, i) => { const k = find(i); if (!groups.has(k)) groups.set(k, []); groups.get(k).push(im); });
    let count = 0, grouped = 0, reclaim = 0;
    groups.forEach((g) => {
      if (g.length < 2) return;
      count++;
      grouped += g.length;
      const best = g.reduce((m, x) => (x.width * x.height > m.width * m.height ? x : m), g[0]);
      reclaim += g.reduce((s, x) => s + (x === best ? 0 : x.bytes), 0);
    });
    return { count, grouped, reclaim };
  }

  const previewHTML = (pv) => `
          <div class="pv"><b>${fmtNum(pv.count)}</b><span>groups</span></div>
          <div class="pv"><b>${fmtNum(pv.grouped)}</b><span>images in groups</span></div>
          <div class="pv"><b>${fmtBytes(pv.reclaim)}</b><span>reclaimable (estimate)</span></div>`;

  function renderSettings() {
    const page = $('page-settings');
    const info = state.algos.find((a) => a.algo === draft.algo);
    const pv = previewGroups(draft.algo, draft.threshold);
    const applied = draft.algo === state.settings.algo && draft.threshold === state.settings.threshold;
    page.innerHTML = `
      <div class="card">
        <h2>Fingerprint</h2>
        <p class="hint">All three hashes are stored for every image, so switching only regroups; nothing is decoded again.</p>
        <div class="algos">${state.algos.map((a) => `
          <label class="algo-card${a.algo === draft.algo ? ' on' : ''}">
            <input type="radio" name="algo" value="${a.algo}"${a.algo === draft.algo ? ' checked' : ''}>
            <div class="t">${algoName[a.algo]}</div>
            <div class="d">${algoText[a.algo]}</div>
            <div class="m">0-${a.maxDistance} · default ${a.defaultThreshold}</div>
          </label>`).join('')}</div>
        <h2>Twin threshold</h2>
        <p class="hint">The largest distance at which two images still count as the same picture. Lower is stricter.</p>
        <div class="slider-row">
          <input type="range" id="thr" min="0" max="${Math.round(info.maxDistance / 2)}" value="${draft.threshold}">
          <div class="thr-value"><span id="thr-num">${draft.threshold}</span><small> / ${info.maxDistance}</small></div>
        </div>
        <div class="preview" id="preview">${previewHTML(pv)}</div>
        <div class="actions">
          <button class="btn" id="apply"${applied ? ' disabled' : ''}>Apply</button>
          <button class="btn ghost" id="reset">Default for ${algoName[draft.algo]}</button>
          <span class="saved" id="saved">${applied ? 'Applied' : 'Preview only, not applied yet'}</span>
        </div>
      </div>
      <div class="grid two" style="margin-top:16px">
        <div class="card">
          <h2>Safety</h2>
          <p class="hint">pixeltwin is a read-only advisor.</p>
          <ul class="facts-list">
            ${['It never deletes, moves or rewrites an image.', 'Thumbnails are made on this machine by the server; originals never leave it.', 'The dashboard listens on 127.0.0.1 only unless started with -allow-remote.', 'Every API call needs the access token printed at start.'].map((t) => `<li><svg viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>${t}</li>`).join('')}
          </ul>
        </div>
        <div class="card">
          <h2>Library</h2>
          <dl class="kv">
            <dt>Folder</dt><dd class="path">${esc(state.root)}</dd>
            <dt>Index file</dt><dd class="path">${esc(state.indexFile || 'none (in memory)')}</dd>
            <dt>Indexed</dt><dd>${state.indexedAt ? new Date(state.indexedAt).toLocaleString('en-US') : '-'}</dd>
            <dt>Theme</dt><dd>${root.dataset.theme === 'light' ? 'Dawn' : 'Night'}</dd>
            <dt>Version</dt><dd>${esc(state.app)}</dd>
          </dl>
        </div>
      </div>`;
    page.querySelectorAll('input[name=algo]').forEach((el) => {
      el.onchange = () => {
        const a = state.algos.find((x) => x.algo === el.value);
        draft = { algo: a.algo, threshold: a.algo === state.settings.algo ? state.settings.threshold : a.defaultThreshold, synced: false };
        renderSettings();
      };
    });
    const thr = $('thr');
    thr.oninput = () => {
      draft = { ...draft, threshold: Number(thr.value), synced: false };
      const same = draft.algo === state.settings.algo && draft.threshold === state.settings.threshold;
      $('thr-num').textContent = draft.threshold;
      $('preview').innerHTML = previewHTML(previewGroups(draft.algo, draft.threshold));
      $('apply').disabled = same;
      $('saved').textContent = same ? 'Applied' : 'Preview only, not applied yet';
    };
    $('reset').onclick = () => { draft = { ...draft, threshold: info.defaultThreshold, synced: false }; renderSettings(); };
    $('apply').onclick = async () => {
      try {
        await api('/api/settings', { method: 'POST', body: JSON.stringify({ algo: draft.algo, threshold: draft.threshold }) });
        draft.synced = true;
        await load();
      } catch (err) { $('saved').textContent = err.message; }
    };
  }

  // ---------- about ----------
  function renderAbout() {
    const grid = (f) => {
      let s = '';
      for (let y = 0; y < 8; y++) for (let x = 0; x < 8; x++) s += `<rect x="${x * 13}" y="${y * 13}" width="11" height="11" rx="2.5" fill="${f(x, y)}"/>`;
      return s;
    };
    const ahash = grid((x, y) => ((Math.sin(x * 0.9) + Math.cos(y * 0.7)) > 0.4 ? 'var(--violet)' : 'var(--line2)'));
    const dhash = grid((x, y) => (((x * 3 + y * 5) % 7) < 3 ? 'var(--pink)' : 'var(--line2)'));
    const phash = grid((x, y) => {
      const v = Math.cos(Math.PI * (2 * x + 1) * 2 / 16) * Math.cos(Math.PI * (2 * y + 1) * 1 / 16);
      return `rgba(167,139,255,${(0.15 + 0.85 * Math.abs(v)).toFixed(2)})`;
    });
    $('page-about').innerHTML = `
      <div class="card about-hero">
        <div>
          <div class="eyebrow">pixeltwin ${esc(state.app)}</div>
          <h2 style="font-size:26px;margin:4px 0 0">Find the copies of a picture that pile up.</h2>
          <p>The same photo ends up on a disk several times: a smaller export for the web, a recompressed copy from a chat, a lightly cropped edit. The files differ byte for byte, so checksums miss them. pixeltwin computes a visual fingerprint of each image and groups the ones that look the same.</p>
        </div>
        ${orbitArt()}
      </div>
      <div class="grid three">
        <div class="card fp"><span class="tag">aHash · average</span><h2>Brighter than average?</h2>
          <svg viewBox="0 0 104 104" preserveAspectRatio="xMidYMid meet">${ahash}</svg>
          <p>Shrink to 8×8 grey cells and set a bit for each cell brighter than the mean. Cheap and intuitive.</p></div>
        <div class="card fp"><span class="tag">dHash · difference</span><h2>Brighter than its neighbour?</h2>
          <svg viewBox="0 0 104 104" preserveAspectRatio="xMidYMid meet">${dhash}</svg>
          <p>Shrink to 9×8 and compare each cell with the one to its right. Follows gradients, ignores overall brightness.</p></div>
        <div class="card fp"><span class="tag">pHash · perceptual</span><h2>What shapes are there?</h2>
          <svg viewBox="0 0 104 104" preserveAspectRatio="xMidYMid meet">${phash}</svg>
          <p>Shrink to 32×32, run a discrete cosine transform and keep the 8×8 lowest frequencies. Each bit says whether a coefficient is above the median.</p></div>
      </div>
      <div class="grid two">
        <div class="card">
          <h2>Grouping</h2>
          <p class="prose">Two fingerprints are compared by Hamming distance: how many of their 64 bits differ. A BK-tree finds every image within the threshold without comparing all pairs, and a union-find joins them transitively, so a chain of edits (original, resized, recompressed resize) lands in one group.</p>
          <h2 style="margin-top:14px">The keep score</h2>
          <p class="prose">Within a group the best copy is suggested for keeping:</p>
          <div class="weights">
            <div style="flex:60;background:linear-gradient(90deg,#ffd47e,#ffb36b)">Resolution 60</div>
            <div style="flex:25;background:linear-gradient(90deg,#ff8be0,#d86bff)">Format 25</div>
            <div style="flex:15;background:linear-gradient(90deg,#a78bff,#86d2ff)">Size 15</div>
          </div>
          <p class="prose">More pixels win; then lossless PNG over JPEG over 256-color GIF; then, between files of the same format and size, the larger file, which was saved at a higher quality.</p>
        </div>
        <div class="card">
          <h2>Built to be trusted</h2>
          <ul class="facts-list" style="margin-top:10px">
            ${['Go standard library only: image, image/png, image/jpeg, image/gif. The DCT is written out by hand.', 'Read-only: no file is ever deleted, moved or rewritten.', 'Local: the dashboard binds to 127.0.0.1 and asks for a token.', 'The demo set is drawn by code: gradients, shapes and patterns, never photographs.'].map((t) => `<li><svg viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>${t}</li>`).join('')}
          </ul>
          <p class="prose" style="margin-top:16px">MIT licensed · © 2026 Melisa</p>
        </div>
      </div>`;
  }

  // ---------- boot ----------
  setTheme(params.get('theme') === 'light' || params.get('theme') === 'dark' ? params.get('theme') : localStorage.getItem('pixeltwin-theme') || 'dark');
  $('theme-toggle').onclick = () => { setTheme(root.dataset.theme === 'light' ? 'dark' : 'light'); if (state && route.name === 'settings') renderSettings(); };
  $('rescan').onclick = async () => {
    try { await api('/api/rescan', { method: 'POST' }); progress(true, 0, 0); } catch (err) { showError(err.message); }
  };
  window.addEventListener('hashchange', render);
  if (!location.hash) history.replaceState(null, '', '#/overview');
  render();
  load();
  connect();
})();
