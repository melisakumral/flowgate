// The signature view: four buckets filling and draining as the replayed
// crowd arrives. Accepted requests drop into the water and leave through
// the outlet; rejected ones turn coral and spill over the rim.
(function () {
  "use strict";

  const ORDER = ["token-bucket", "leaky-bucket", "fixed-window", "sliding-window"];
  const SHORT = { "token-bucket": "Token", "leaky-bucket": "Leaky", "fixed-window": "Fixed", "sliding-window": "Sliding" };
  const TITLE = { "token-bucket": "Token bucket", "leaky-bucket": "Leaky bucket", "fixed-window": "Fixed window", "sliding-window": "Sliding window" };
  const COLOR_VAR = { "token-bucket": "--aqua", "leaky-bucket": "--cyan", "fixed-window": "--sand", "sliding-window": "--lilac" };

  function rng(seed) {
    let s = seed >>> 0 || 1;
    return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 4294967296);
  }

  function palette() {
    const cs = getComputedStyle(document.documentElement);
    const v = (n) => cs.getPropertyValue(n).trim();
    const p = { text: v("--text"), muted: v("--muted"), line: v("--line-hi"), foam: v("--foam"), aqua: v("--aqua"),
      coral: v("--coral"), top: v("--water-top"), bot: v("--water-bot"), algo: {} };
    ORDER.forEach((a) => { p.algo[a] = v(COLOR_VAR[a]); });
    return p;
  }

  function create(canvas, opts) {
    opts = opts || {};
    const compact = !!opts.compact;
    const ctx = canvas.getContext("2d");
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    let W = 0, H = 0, dpr = 1, pal = palette();
    let particles = [], pending = [], ripples = [];
    let levels = {}, targets = {}, totals = {}, lastFrame = null, running = false, t0 = performance.now();

    function resize() {
      const r = canvas.getBoundingClientRect();
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      W = Math.max(r.width, 10); H = Math.max(r.height, 10);
      canvas.width = Math.round(W * dpr); canvas.height = Math.round(H * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      if (reduce && lastFrame) drawStatic(lastFrame);
    }

    // geometry of bucket i
    function geo(i) {
      const col = W / 4, cx = col * i + col / 2;
      const topW = Math.min(col * (compact ? 0.62 : 0.56), compact ? 120 : 190);
      const botW = topW * 0.7;
      const top = H * (compact ? 0.30 : 0.27), bot = H * (compact ? 0.74 : 0.70);
      return { cx, col, topW, botW, top, bot, pipe: H * (compact ? 0.92 : 0.9) };
    }

    function bucketPath(g) {
      ctx.beginPath();
      ctx.moveTo(g.cx - g.topW / 2, g.top);
      ctx.lineTo(g.cx - g.botW / 2, g.bot);
      ctx.lineTo(g.cx + g.botW / 2, g.bot);
      ctx.lineTo(g.cx + g.topW / 2, g.top);
    }

    function widthAt(g, y) {
      const f = (y - g.top) / (g.bot - g.top);
      return g.topW + (g.botW - g.topW) * f;
    }

    function drawBucket(a, i, time) {
      const g = geo(i), color = pal.algo[a];
      const lvl = Math.max(0, Math.min(1, levels[a] || 0));
      // water
      const surface = g.bot - (g.bot - g.top - 6) * lvl;
      if (lvl > 0.003) {
        ctx.save();
        bucketPath(g); ctx.closePath(); ctx.clip();
        const grad = ctx.createLinearGradient(0, surface, 0, g.bot);
        grad.addColorStop(0, pal.top); grad.addColorStop(1, pal.bot);
        ctx.fillStyle = grad;
        ctx.beginPath();
        const half = widthAt(g, surface) / 2 + 4;
        ctx.moveTo(g.cx - half, g.bot + 2);
        for (let x = -half; x <= half; x += 4) {
          const y = surface + Math.sin(x / 13 + time * 2.4 + i) * (compact ? 1.6 : 2.6) + Math.sin(x / 7 - time * 1.7) * 1.1;
          ctx.lineTo(g.cx + x, y);
        }
        ctx.lineTo(g.cx + half, g.bot + 2);
        ctx.closePath(); ctx.fill();
        // light sparkles; tokens read as glints in the token bucket
        const r = rng(i * 97 + 3);
        const count = a === "token-bucket" ? 16 : 7;
        ctx.fillStyle = "rgba(255,255,255,.35)";
        for (let k = 0; k < count; k++) {
          const yy = surface + 6 + r() * (g.bot - surface - 8);
          if (yy >= g.bot - 2) continue;
          const ww = widthAt(g, yy) / 2 - 6;
          const xx = g.cx + (r() * 2 - 1) * ww;
          const rad = a === "token-bucket" ? 2.2 : 1.3;
          ctx.beginPath(); ctx.arc(xx, yy + Math.sin(time * 1.3 + k) * 1.5, rad, 0, Math.PI * 2); ctx.fill();
        }
        ctx.restore();
      }
      // outline with a soft glow in the algorithm colour
      ctx.save();
      ctx.lineWidth = compact ? 2.2 : 3;
      ctx.strokeStyle = color;
      ctx.shadowColor = color; ctx.shadowBlur = compact ? 8 : 16;
      bucketPath(g); ctx.stroke();
      ctx.restore();
      // rim
      ctx.fillStyle = color;
      ctx.fillRect(g.cx - g.topW / 2 - 6, g.top - 2, 12, 4);
      ctx.fillRect(g.cx + g.topW / 2 - 6, g.top - 2, 12, 4);
      // outlet and pipe to the backend
      ctx.strokeStyle = pal.line; ctx.lineWidth = 2;
      ctx.beginPath(); ctx.moveTo(g.cx, g.bot); ctx.lineTo(g.cx, g.bot + 8); ctx.stroke();
      ctx.save();
      ctx.strokeStyle = color; ctx.globalAlpha = 0.45; ctx.lineWidth = compact ? 3 : 4; ctx.lineCap = "round";
      ctx.beginPath(); ctx.moveTo(g.cx - g.col * 0.32, g.pipe); ctx.lineTo(g.cx + g.col * 0.32, g.pipe); ctx.stroke();
      ctx.restore();
      // labels
      ctx.textAlign = "center";
      if (compact) {
        ctx.fillStyle = pal.muted; ctx.font = "600 11px " + getComputedStyle(document.body).fontFamily;
        ctx.fillText(SHORT[a], g.cx, g.top - 12);
      } else {
        ctx.fillStyle = pal.text; ctx.font = "600 15px " + getComputedStyle(document.body).fontFamily;
        ctx.fillText(TITLE[a], g.cx, g.top - 40);
        ctx.fillStyle = pal.muted; ctx.font = "12px ui-monospace, Consolas, monospace";
        const tot = totals[a] || { accepted: 0, rejected: 0 };
        ctx.fillText(Math.round(lvl * 100) + "%  ·  " + tot.accepted + " passed  ·  " + tot.rejected + " spilled", g.cx, g.top - 22);
        ctx.fillText("backend", g.cx, g.pipe + 20);
      }
    }

    function spawn(a, i, kind, r) {
      const g = geo(i);
      if (kind === "out") {
        particles.push({ a, kind, x: g.cx + (r() - 0.5) * 3, y: g.bot + 6, vx: 0, vy: 30 + r() * 20, life: 1 });
        return;
      }
      const spread = g.topW * 0.42;
      particles.push({
        a, kind, x: g.cx + (r() * 2 - 1) * spread, y: -6 - r() * 20,
        vx: (r() - 0.5) * 6, vy: 60 + r() * 40, life: 1, hit: false,
      });
    }

    // setFrame queues the particles of one replay frame over tickMs.
    function setFrame(frame, tickMs) {
      lastFrame = frame;
      (frame.algos || []).forEach((x, k) => {
        targets[x.algorithm] = x.level;
        if (frame.totals && frame.totals[k]) totals[x.algorithm] = frame.totals[k];
      });
      if (reduce) { drawStatic(frame); return; }
      const now = performance.now();
      const r = rng(frame.index * 31 + 7);
      (frame.algos || []).forEach((x) => {
        const i = ORDER.indexOf(x.algorithm);
        if (i < 0) return;
        const cap = compact ? 10 : 40;
        const scaleDown = x.arrived > cap ? cap / x.arrived : 1;
        const acc = Math.round(x.accepted * scaleDown), rej = Math.round(x.rejected * scaleDown);
        const kinds = [];
        for (let k = 0; k < acc; k++) kinds.push("ok");
        for (let k = 0; k < rej; k++) kinds.push("no");
        kinds.sort(() => r() - 0.5);
        kinds.forEach((kind) => pending.push({ at: now + r() * tickMs, a: x.algorithm, i, kind }));
        const out = Math.round((x.served || 0) * scaleDown);
        for (let k = 0; k < out; k++) pending.push({ at: now + 500 + r() * tickMs, a: x.algorithm, i, kind: "out" });
      });
      if (!running) { running = true; requestAnimationFrame(loop); }
    }

    function step(dt) {
      const now = performance.now();
      const r = Math.random;
      pending = pending.filter((p) => {
        if (p.at > now) return true;
        spawn(p.a, p.i, p.kind, r);
        return false;
      });
      ORDER.forEach((a) => {
        const tgt = targets[a] || 0;
        levels[a] = (levels[a] || 0) + (tgt - (levels[a] || 0)) * Math.min(1, dt * 4);
      });
      particles.forEach((p) => {
        const i = ORDER.indexOf(p.a), g = geo(i);
        p.vy += 260 * dt;
        p.x += p.vx * dt; p.y += p.vy * dt;
        if (p.kind === "ok" && p.y > g.top + 4) {
          const surface = g.bot - (g.bot - g.top - 6) * (levels[p.a] || 0);
          if (p.y >= surface - 2) {
            p.life = 0;
            ripples.push({ x: p.x, y: surface, r: 1, a: p.a, life: 1 });
          }
        }
        if (p.kind === "no" && !p.hit && p.y > g.top - 4) {
          // bounce off the rim and spill sideways
          p.hit = true;
          const side = p.x < g.cx ? -1 : 1;
          p.x = g.cx + side * (g.topW / 2 + 2);
          p.vx = side * (70 + Math.random() * 60);
          p.vy = -90 - Math.random() * 50;
        }
        if (p.kind === "no" && p.hit) p.life -= dt * 0.7;
        if (p.kind === "out") {
          if (p.y >= g.pipe - 3) { p.life = 0; ripples.push({ x: p.x, y: g.pipe, r: 1, a: p.a, life: 0.7, flat: true }); }
        }
        if (p.y > H + 20) p.life = 0;
      });
      particles = particles.filter((p) => p.life > 0);
      ripples.forEach((rp) => { rp.r += dt * 26; rp.life -= dt * 1.6; });
      ripples = ripples.filter((rp) => rp.life > 0);
    }

    function drawParticle(p) {
      const color = p.kind === "no" && p.hit ? pal.coral : p.kind === "out" ? pal.aqua : pal.foam;
      ctx.save();
      ctx.globalAlpha = Math.max(0, Math.min(1, p.life));
      ctx.fillStyle = color;
      ctx.shadowColor = p.kind === "no" && p.hit ? pal.coral : pal.aqua;
      ctx.shadowBlur = compact ? 4 : 8;
      ctx.beginPath();
      const rad = compact ? 2 : 3;
      if (p.kind === "out") ctx.ellipse(p.x, p.y, rad * 0.8, rad * 1.4, 0, 0, Math.PI * 2);
      else ctx.arc(p.x, p.y, rad, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    }

    function drawRipples() {
      ripples.forEach((rp) => {
        ctx.save();
        ctx.globalAlpha = Math.max(0, rp.life) * 0.8;
        ctx.strokeStyle = pal.foam; ctx.lineWidth = 1.2;
        ctx.beginPath(); ctx.ellipse(rp.x, rp.y, rp.r, rp.r * (rp.flat ? 0.25 : 0.35), 0, 0, Math.PI * 2); ctx.stroke();
        ctx.restore();
      });
    }

    function drawCrowd(time) {
      // a faint band of waiting requests at the top edge
      const r = rng(11);
      ctx.save();
      ctx.fillStyle = pal.foam;
      for (let k = 0; k < (compact ? 40 : 90); k++) {
        const x = r() * W, y = 4 + r() * (compact ? 10 : 18);
        ctx.globalAlpha = 0.08 + r() * 0.18;
        ctx.beginPath(); ctx.arc(x + Math.sin(time * 0.8 + k) * 2, y, 1.2 + r(), 0, Math.PI * 2); ctx.fill();
      }
      ctx.restore();
    }

    function draw(time) {
      ctx.clearRect(0, 0, W, H);
      drawCrowd(time);
      ORDER.forEach((a, i) => drawBucket(a, i, time));
      drawRipples();
      particles.forEach(drawParticle);
    }

    function loop() {
      const now = performance.now();
      const dt = Math.min(0.05, (now - (loop.last || now)) / 1000);
      loop.last = now;
      step(dt);
      if (canvas.offsetParent !== null) draw((now - t0) / 1000);
      if (particles.length || pending.length || document.visibilityState === "visible") requestAnimationFrame(loop);
      else running = false;
    }

    // drawStatic renders one balanced frame with frozen particles, for
    // reduced motion and screenshots.
    function drawStatic(frame) {
      lastFrame = frame;
      (frame.algos || []).forEach((x, k) => {
        levels[x.algorithm] = x.level;
        if (frame.totals && frame.totals[k]) totals[x.algorithm] = frame.totals[k];
      });
      particles = [];
      ripples = [];
      const r = rng(frame.index * 13 + 5);
      (frame.algos || []).forEach((x) => {
        const i = ORDER.indexOf(x.algorithm);
        if (i < 0) return;
        const g = geo(i);
        const cap = compact ? 6 : 16;
        const sd = x.arrived > cap ? cap / x.arrived : 1;
        const acc = Math.max(x.accepted ? 1 : 0, Math.round(x.accepted * sd));
        const rej = Math.max(x.rejected ? 1 : 0, Math.round(x.rejected * sd));
        const surface = g.bot - (g.bot - g.top - 6) * (x.level || 0);
        for (let k = 0; k < acc; k++) {
          // keep frozen drops clear of the labels: above them, or inside
          // the bucket between the rim and the water
          const labelTop = compact ? g.top - 26 : g.top - 58;
          const inside = surface - g.top - 14;
          const y = inside > 12 && r() < 0.5 ? g.top + 6 + r() * inside : 22 + r() * Math.max(labelTop - 30, 4);
          particles.push({ a: x.algorithm, kind: "ok", x: g.cx + (r() * 2 - 1) * g.topW * 0.36, y, life: 1 });
        }
        for (let k = 0; k < rej; k++) {
          const side = r() < 0.5 ? -1 : 1;
          const f = r();
          particles.push({ a: x.algorithm, kind: "no", hit: true,
            x: g.cx + side * (g.topW / 2 + 8 + f * g.col * 0.16), y: g.top - 10 + f * f * (g.bot - g.top) * 0.9, life: 1 - f * 0.5 });
        }
        const out = Math.round((x.served || 0) * sd);
        for (let k = 0; k < out; k++) {
          particles.push({ a: x.algorithm, kind: "out", x: g.cx, y: g.bot + 12 + (k / Math.max(out, 1)) * (g.pipe - g.bot - 20), life: 1 });
        }
        ripples.push({ x: g.cx - g.botW * 0.1, y: surface, r: 9, a: x.algorithm, life: 0.6 });
      });
      draw(1.3);
    }

    window.addEventListener("resize", resize);
    resize();
    return {
      setFrame, drawStatic, resize,
      refreshTheme() { pal = palette(); if (reduce && lastFrame) drawStatic(lastFrame); },
      reduce,
    };
  }

  window.FGBuckets = { create, ORDER, TITLE, COLOR_VAR };
})();
