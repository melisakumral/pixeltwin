/* Star map: a force-directed canvas where every image is a star drawn
   from its server-side thumbnail. Similar images are joined by springs
   whose rest length grows with their hash distance, so twins pull into
   tight constellations and unrelated pictures drift apart. */
(() => {
  'use strict';

  // mulberry32: a tiny seeded generator, so the first layout and the
  // background sky look the same on every load.
  function rng(seed) {
    return () => {
      seed |= 0; seed = (seed + 0x6d2b79f5) | 0;
      let t = Math.imul(seed ^ (seed >>> 15), 1 | seed);
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
      return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
  }

  const TAU = Math.PI * 2;
  const GOLDEN = Math.PI * (3 - Math.sqrt(5));

  class StarMap {
    constructor(canvas, opts) {
      this.c = canvas;
      this.ctx = canvas.getContext('2d');
      this.o = opts;
      this.nodes = [];
      this.links = [];
      this.groups = [];
      this.view = { x: 0, y: 0, k: 1 };
      this.alpha = 0;
      this.labels = false;
      this.faint = true;
      this.hover = null;
      this.selected = null;
      this.images = new Map();
      this.key = '';
      this.raf = 0;
      this.t0 = performance.now();
      const r = rng(42);
      this.sky = Array.from({ length: 260 }, () => ({ x: r(), y: r(), s: 0.3 + r() * 1.3, p: r() * TAU, w: 0.5 + r() * 1.5 }));
      this.bind();
      new ResizeObserver(() => { if (this.c.offsetWidth) { this.draw(); } }).observe(canvas);
    }

    set(o) { Object.assign(this, o); this.draw(); }

    setData({ images, edges, groups, threshold, stamp }) {
      const key = stamp + '|' + images.length + '|' + edges.length + '|' + threshold + '|' + groups.length;
      if (key === this.key) return;
      const old = new Map(this.nodes.map((n) => [n.path, n]));
      this.key = key;
      this.threshold = threshold;
      const maxPx = Math.max(1, ...images.map((im) => im.width * im.height));
      const r = rng(7);
      const order = new Map(groups.map((g, i) => [g.id, i]));
      const lone = images.filter((im) => !im.group);
      this.nodes = images.map((im) => {
        const prev = old.get(im.path);
        let x, y;
        if (prev) {
          ({ x, y } = prev);
        } else if (im.group) {
          // each group starts on a golden-angle spiral, members around it
          const gi = order.get(im.group);
          const a = gi * GOLDEN * 2.3;
          const d = 90 + 70 * Math.sqrt(gi);
          x = Math.cos(a) * d + (r() - 0.5) * 30;
          y = Math.sin(a) * d + (r() - 0.5) * 30;
        } else {
          const li = lone.indexOf(im);
          const a = li * GOLDEN + 0.6;
          const d = 260 + 40 * Math.sqrt(li);
          x = Math.cos(a) * d;
          y = Math.sin(a) * d;
        }
        const rad = 10 + 9 * Math.sqrt(im.width * im.height / maxPx) + (im.keep ? 2 : 0);
        return { id: im.id, path: im.path, name: im.path.split('/').pop(), group: im.group, keep: im.keep, x, y, vx: 0, vy: 0, r: rad, fixed: false };
      });
      this.links = edges.map((e) => ({ a: this.nodes[e.a], b: this.nodes[e.b], d: e.d, twin: e.d <= threshold }));
      this.groups = groups.map((g) => ({ id: g.id, members: g.members.map((id) => this.nodes[id]) }));
      for (const n of this.nodes) this.image(n.id, stamp);
      this.alpha = 1;
      if (this.o.reduced) {
        // no animation: settle the layout at once and draw the final frame
        while (this.alpha > 0.004) this.tick();
        this.fit();
      } else {
        for (let i = 0; i < 60; i++) this.tick();
        this.fit();
      }
      this.draw();
    }

    image(id, stamp) {
      const k = id + '|' + stamp;
      if (this.images.has(k)) return;
      const img = new Image();
      img.decoding = 'async';
      img.onload = () => this.draw();
      img.src = this.o.thumb(id);
      this.images.set(k, img);
      this.stampNow = stamp;
    }

    imgFor(n) { return this.images.get(n.id + '|' + this.stampNow); }

    tick() {
      const a = this.alpha;
      const ns = this.nodes;
      const n = ns.length;
      // repulsion and collision between every pair
      for (let i = 0; i < n; i++) {
        const p = ns[i];
        for (let j = i + 1; j < n; j++) {
          const q = ns[j];
          let dx = q.x - p.x, dy = q.y - p.y;
          let d2 = dx * dx + dy * dy;
          if (d2 < 0.01) { dx = 0.1 * (i - j); dy = 0.1; d2 = dx * dx + dy * dy; }
          if (d2 > 360000) continue;
          const d = Math.sqrt(d2);
          let f = (1600 * a) / d2;
          const min = p.r + q.r + 6;
          if (d < min) f += (min - d) * 0.25;
          const fx = (dx / d) * f, fy = (dy / d) * f;
          p.vx -= fx; p.vy -= fy;
          q.vx += fx; q.vy += fy;
        }
      }
      // springs: twins short and stiff, neighbours long and soft
      for (const l of this.links) {
        const rest = l.twin ? 16 + l.a.r + l.b.r + l.d * 3 : 150 + l.d * 4;
        const k = l.twin ? 0.06 : 0.004;
        const dx = l.b.x - l.a.x, dy = l.b.y - l.a.y;
        const d = Math.sqrt(dx * dx + dy * dy) || 0.01;
        const f = (d - rest) * k * a;
        const fx = (dx / d) * f, fy = (dy / d) * f;
        l.a.vx += fx; l.a.vy += fy;
        l.b.vx -= fx; l.b.vy -= fy;
      }
      // constellations hold together around their centre
      for (const g of this.groups) {
        let cx = 0, cy = 0;
        for (const m of g.members) { cx += m.x; cy += m.y; }
        cx /= g.members.length; cy /= g.members.length;
        for (const m of g.members) { m.vx += (cx - m.x) * 0.02 * a; m.vy += (cy - m.y) * 0.02 * a; }
      }
      for (const p of ns) {
        const pull = p.group ? 0.006 : 0.012;
        p.vx -= p.x * pull * a;
        p.vy -= p.y * pull * a;
        if (p.fixed) { p.vx = p.vy = 0; continue; }
        p.vx *= 0.78; p.vy *= 0.78;
        p.x += Math.max(-30, Math.min(30, p.vx));
        p.y += Math.max(-30, Math.min(30, p.vy));
      }
      this.alpha *= 0.982;
    }

    fit() {
      if (!this.nodes.length) return;
      const w = this.c.clientWidth || 800, h = this.c.clientHeight || 600;
      let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
      for (const n of this.nodes) {
        x0 = Math.min(x0, n.x - n.r); y0 = Math.min(y0, n.y - n.r);
        x1 = Math.max(x1, n.x + n.r); y1 = Math.max(y1, n.y + n.r);
      }
      const k = Math.min((w - 80) / (x1 - x0 || 1), (h - 120) / (y1 - y0 || 1), 2.4);
      this.view = { k, x: w / 2 - ((x0 + x1) / 2) * k, y: h / 2 - ((y0 + y1) / 2) * k + 6 };
      this.draw();
    }

    reheat() {
      this.alpha = 1;
      for (const n of this.nodes) n.fixed = false;
      if (this.o.reduced) {
        while (this.alpha > 0.004) this.tick();
        this.fit();
      } else {
        this.start();
      }
    }

    start() {
      if (this.o.reduced) { this.draw(); return; }
      if (this.raf) return;
      const loop = () => {
        if (this.alpha > 0.004) this.tick();
        this.draw();
        this.raf = requestAnimationFrame(loop);
      };
      this.raf = requestAnimationFrame(loop);
    }

    stop() {
      if (this.raf) cancelAnimationFrame(this.raf);
      this.raf = 0;
    }

    select(id) { this.selected = id; this.draw(); }

    colors() {
      const cs = getComputedStyle(document.documentElement);
      const v = (k) => cs.getPropertyValue(k).trim();
      return { light: document.documentElement.dataset.theme === 'light', pink: v('--pink'), violet: v('--violet'), gold: v('--gold'), ink: v('--ink'), ink3: v('--ink3'), star: v('--star'), bg: v('--bg1') };
    }

    draw() {
      const c = this.c, ctx = this.ctx;
      const dpr = window.devicePixelRatio || 1;
      const w = c.clientWidth, h = c.clientHeight;
      if (!w || !h) return;
      if (c.width !== Math.round(w * dpr) || c.height !== Math.round(h * dpr)) {
        c.width = Math.round(w * dpr);
        c.height = Math.round(h * dpr);
      }
      const col = this.colors();
      const time = this.o.reduced ? 0 : (performance.now() - this.t0) / 1000;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);

      // background sky
      for (const s of this.sky) {
        const tw = this.o.reduced ? 0.7 : 0.45 + 0.55 * Math.abs(Math.sin(s.p + time * s.w));
        ctx.globalAlpha = (col.light ? 0.25 : 0.75) * tw;
        ctx.fillStyle = col.star;
        ctx.beginPath();
        ctx.arc(s.x * w, s.y * h, s.s, 0, TAU);
        ctx.fill();
      }
      ctx.globalAlpha = 1;

      const { x: vx, y: vy, k } = this.view;
      ctx.setTransform(dpr * k, 0, 0, dpr * k, dpr * vx, dpr * vy);

      // nebulae behind each constellation
      for (const g of this.groups) {
        let cx = 0, cy = 0;
        for (const m of g.members) { cx += m.x; cy += m.y; }
        cx /= g.members.length; cy /= g.members.length;
        let rad = 0;
        for (const m of g.members) rad = Math.max(rad, Math.hypot(m.x - cx, m.y - cy) + m.r);
        rad += 46;
        const hue = 285 + ((g.id * 53) % 70) - 20;
        const grd = ctx.createRadialGradient(cx, cy, 0, cx, cy, rad);
        grd.addColorStop(0, `hsla(${hue}, 95%, ${col.light ? 70 : 62}%, ${col.light ? 0.28 : 0.30})`);
        grd.addColorStop(0.55, `hsla(${hue + 25}, 90%, ${col.light ? 75 : 50}%, ${col.light ? 0.12 : 0.13})`);
        grd.addColorStop(1, `hsla(${hue}, 90%, 50%, 0)`);
        ctx.fillStyle = grd;
        ctx.beginPath();
        ctx.arc(cx, cy, rad, 0, TAU);
        ctx.fill();
      }

      // links
      ctx.lineCap = 'round';
      for (const l of this.links) {
        if (!l.twin && !this.faint) continue;
        ctx.beginPath();
        ctx.moveTo(l.a.x, l.a.y);
        ctx.lineTo(l.b.x, l.b.y);
        if (l.twin) {
          const s = 1 - l.d / (this.threshold + 1);
          ctx.strokeStyle = col.pink;
          ctx.globalAlpha = 0.35 + 0.5 * s;
          ctx.lineWidth = (1.2 + 1.6 * s) / Math.sqrt(k);
          ctx.setLineDash([]);
        } else {
          ctx.strokeStyle = col.violet;
          ctx.globalAlpha = col.light ? 0.3 : 0.22;
          ctx.lineWidth = 1 / k;
          ctx.setLineDash([3 / k, 5 / k]);
        }
        ctx.stroke();
      }
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;

      // stars
      const focus = new Set([this.hover && this.hover.id, this.selected]);
      for (const n of this.nodes) {
        const ring = n.keep ? col.gold : n.group ? col.pink : col.ink3;
        ctx.save();
        ctx.shadowColor = n.keep ? col.gold : n.group ? col.pink : col.violet;
        ctx.shadowBlur = (n.keep ? 22 : n.group ? 14 : 8) * k;
        ctx.fillStyle = col.bg;
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r, 0, TAU);
        ctx.fill();
        ctx.restore();
        const img = this.imgFor(n);
        if (img && img.complete && img.naturalWidth) {
          ctx.save();
          ctx.beginPath();
          ctx.arc(n.x, n.y, n.r - 1, 0, TAU);
          ctx.clip();
          const s = Math.max((2 * n.r) / img.naturalWidth, (2 * n.r) / img.naturalHeight);
          const iw = img.naturalWidth * s, ih = img.naturalHeight * s;
          ctx.drawImage(img, n.x - iw / 2, n.y - ih / 2, iw, ih);
          ctx.restore();
        }
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r, 0, TAU);
        ctx.strokeStyle = ring;
        ctx.lineWidth = (n.keep ? 3 : n.group ? 2.2 : 1.4) / Math.sqrt(k);
        ctx.stroke();
        if (n.keep) this.sparkle(n.x + n.r * 0.78, n.y - n.r * 0.78, 6, col.gold);
        if (focus.has(n.id)) {
          ctx.beginPath();
          ctx.arc(n.x, n.y, n.r + 6, 0, TAU);
          ctx.strokeStyle = col.ink;
          ctx.globalAlpha = 0.8;
          ctx.lineWidth = 1.5 / k;
          ctx.setLineDash([4 / k, 4 / k]);
          ctx.stroke();
          ctx.setLineDash([]);
          ctx.globalAlpha = 1;
        }
      }

      // labels
      ctx.font = `${11 / Math.sqrt(k)}px ui-sans-serif, system-ui, sans-serif`;
      ctx.textAlign = 'center';
      for (const n of this.nodes) {
        if (!this.labels && !focus.has(n.id)) continue;
        ctx.fillStyle = col.ink;
        ctx.globalAlpha = focus.has(n.id) ? 1 : 0.75;
        ctx.fillText(n.name, n.x, n.y + n.r + 14 / Math.sqrt(k));
      }
      ctx.globalAlpha = 1;
    }

    sparkle(x, y, s, color) {
      const ctx = this.ctx;
      ctx.save();
      ctx.fillStyle = color;
      ctx.shadowColor = color;
      ctx.shadowBlur = 8;
      ctx.beginPath();
      ctx.moveTo(x, y - s);
      ctx.quadraticCurveTo(x, y, x + s, y);
      ctx.quadraticCurveTo(x, y, x, y + s);
      ctx.quadraticCurveTo(x, y, x - s, y);
      ctx.quadraticCurveTo(x, y, x, y - s);
      ctx.fill();
      ctx.restore();
    }

    // ---------- interaction ----------
    toWorld(cx, cy) {
      const r = this.c.getBoundingClientRect();
      return [(cx - r.left - this.view.x) / this.view.k, (cy - r.top - this.view.y) / this.view.k];
    }

    nodeAt(cx, cy) {
      const [x, y] = this.toWorld(cx, cy);
      let best = null, bd = Infinity;
      for (const n of this.nodes) {
        const d = Math.hypot(n.x - x, n.y - y);
        if (d <= n.r + 3 && d < bd) { best = n; bd = d; }
      }
      return best;
    }

    bind() {
      const c = this.c;
      let drag = null;
      c.addEventListener('pointerdown', (e) => {
        const n = this.nodeAt(e.clientX, e.clientY);
        drag = { n, x: e.clientX, y: e.clientY, vx: this.view.x, vy: this.view.y, moved: 0 };
        if (n) n.fixed = true;
        c.setPointerCapture(e.pointerId);
        c.classList.add('dragging');
      });
      c.addEventListener('pointermove', (e) => {
        if (drag) {
          drag.moved = Math.max(drag.moved, Math.hypot(e.clientX - drag.x, e.clientY - drag.y));
          if (drag.n) {
            const [x, y] = this.toWorld(e.clientX, e.clientY);
            drag.n.x = x; drag.n.y = y;
            if (!this.o.reduced) { this.alpha = Math.max(this.alpha, 0.25); }
          } else {
            this.view.x = drag.vx + e.clientX - drag.x;
            this.view.y = drag.vy + e.clientY - drag.y;
          }
          this.draw();
          return;
        }
        const n = this.nodeAt(e.clientX, e.clientY);
        if (n !== this.hover) { this.hover = n; this.draw(); }
        c.style.cursor = n ? 'pointer' : '';
        this.o.onHover(n, e.clientX, e.clientY);
      });
      const end = (e) => {
        if (!drag) return;
        if (drag.moved < 4) {
          const id = drag.n ? drag.n.id : null;
          this.selected = id === this.selected ? null : id;
          this.o.onSelect(this.selected);
          this.draw();
        }
        if (drag.n && !this.o.reduced) drag.n.fixed = false;
        drag = null;
        c.classList.remove('dragging');
        if (e.pointerId !== undefined && c.hasPointerCapture(e.pointerId)) c.releasePointerCapture(e.pointerId);
      };
      c.addEventListener('pointerup', end);
      c.addEventListener('pointercancel', end);
      c.addEventListener('pointerleave', () => { this.hover = null; this.o.onHover(null); this.draw(); });
      c.addEventListener('wheel', (e) => {
        e.preventDefault();
        const r = c.getBoundingClientRect();
        const mx = e.clientX - r.left, my = e.clientY - r.top;
        const f = Math.exp(-e.deltaY * 0.0015);
        const k = Math.max(0.2, Math.min(6, this.view.k * f));
        this.view.x = mx - ((mx - this.view.x) * k) / this.view.k;
        this.view.y = my - ((my - this.view.y) * k) / this.view.k;
        this.view.k = k;
        this.draw();
      }, { passive: false });
    }
  }

  window.StarMap = StarMap;
})();
