// flowgate dashboard: hash routing, data loading, live replay and pages.
(function () {
  "use strict";

  const C = window.FGCharts, B = window.FGBuckets, esc = C.esc;
  const $ = (s) => document.querySelector(s);
  const ORDER = B.ORDER;
  const ROUTES = {
    overview: ["Overview", "Four rate limiters, one crowd."],
    buckets: ["Buckets", "The live replay: watch each gate fill, drain and turn requests away."],
    compare: ["Compare", "Change the policy and race again on the same arrivals."],
    traffic: ["Traffic profiles", "The crowds every algorithm faces. Same average load, different shapes."],
    results: ["Results", "Every algorithm against every profile."],
    about: ["About", "What flowgate measures and how to use the library."],
  };
  const PROFILE_ICON = { burst: "i-bolt", steady: "i-overview", wave: "i-wave" };

  // ---- token and api -------------------------------------------------
  const params = new URLSearchParams(location.search);
  if (params.get("token")) {
    sessionStorage.setItem("flowgate-token", params.get("token"));
    params.delete("token");
    const q = params.toString();
    history.replaceState(null, "", location.pathname + (q ? "?" + q : "") + location.hash);
  }
  const token = sessionStorage.getItem("flowgate-token") || "";

  async function api(path) {
    const res = await fetch(path, { headers: { "X-Flowgate-Token": token } });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(body.error || res.statusText);
    return body;
  }

  // ---- formatting ----------------------------------------------------
  const color = (a) => "var(" + B.COLOR_VAR[a] + ")";
  const pct = (f) => (f * 100).toFixed(1) + "%";
  function dur(ns) {
    if (!ns) return "0";
    const ms = ns / 1e6;
    if (ms < 1000) return Math.round(ms) + "ms";
    return (ms / 1000).toFixed(2) + "s";
  }
  const secs = (ns) => ns / 1e9;
  function windowLabel(ns) {
    const s = ns / 1e9;
    return s >= 60 && s % 60 === 0 ? s / 60 + "m" : s >= 1 ? s + "s" : Math.round(s * 1000) + "ms";
  }
  const icon = (id) => '<svg><use href="#' + id + '"/></svg>';

  // ---- theme ---------------------------------------------------------
  const root = document.documentElement;
  const saved = localStorage.getItem("flowgate-theme");
  const asked = params.get("theme");
  root.dataset.theme = asked === "light" || asked === "dark" ? asked : saved || (window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark");
  $("#theme").addEventListener("click", () => {
    root.dataset.theme = root.dataset.theme === "dark" ? "light" : "dark";
    localStorage.setItem("flowgate-theme", root.dataset.theme);
    views.forEach((v) => v.refreshTheme());
    if (state) renderAll();
  });

  // ---- state ---------------------------------------------------------
  let state = null;
  let views = [];
  let hero = null, stage = null;

  function race(name) { return state.races.find((r) => r.profile.name === name) || state.races[0]; }
  function result(r, a) { return r.results.find((x) => x.algorithm === a); }
  function algoInfo(a) { return state.algorithms.find((x) => x.id === a) || { title: a }; }

  // busiestFrame builds a replay frame at the moment with the most
  // arrivals: a balanced picture for reduced motion and screenshots.
  function busiestFrame(r) {
    const tl = r.results[0].timeline;
    let best = 0;
    tl.forEach((p, i) => { if (p.arrived > tl[best].arrived) best = i; });
    return frameFrom(r, best);
  }
  function frameFrom(r, i) {
    return {
      profile: r.profile.name, index: i, frames: r.results[0].timeline.length, t: r.results[0].timeline[i].t,
      algos: r.results.map((x) => Object.assign({ algorithm: x.algorithm }, x.timeline[i])),
      totals: r.results.map((x) => x.timeline.slice(0, i + 1).reduce((s, p) => ({ accepted: s.accepted + p.accepted, rejected: s.rejected + p.rejected }), { accepted: 0, rejected: 0 })),
    };
  }

  // ---- routing -------------------------------------------------------
  function route() {
    const name = (location.hash.replace(/^#\/?/, "") || "overview").split("/")[0];
    const r = ROUTES[name] ? name : "overview";
    document.querySelectorAll(".page").forEach((p) => p.classList.toggle("active", p.dataset.page === r && !!state));
    document.querySelectorAll(".nav a").forEach((a) => a.classList.toggle("active", a.dataset.route === r));
    $("#page-title").textContent = ROUTES[r][0];
    $("#page-sub").textContent = ROUTES[r][1];
    document.title = ROUTES[r][0] + " - flowgate";
    requestAnimationFrame(() => views.forEach((v) => v.resize()));
  }
  window.addEventListener("hashchange", route);

  // ---- overview ------------------------------------------------------
  function renderChips() {
    const o = state.options;
    $("#policy-chips").innerHTML =
      '<span class="chip">limit <b>' + o.limit + " / " + windowLabel(o.window) + "</b></span>" +
      '<span class="chip">burst <b>' + (o.burst || o.limit) + "</b></span>" +
      '<span class="chip">seed <b>' + esc(state.seed) + "</b></span>" +
      '<span class="chip">' + esc(state.version) + "</span>";
  }

  function renderOverview() {
    const total = state.races.reduce((s, r) => s + r.arrivals, 0);
    const burst = race("burst");
    const best = burst.best;
    const thr = result(burst, best.throughput), smo = result(burst, best.smoothness), fair = result(burst, best.fairness);
    const arrivals = burst.results[0].timeline.map((p) => p.arrived);
    $("#kpis").innerHTML = [
      ["i-traffic", "Requests simulated", total.toLocaleString("en-US"), "3 profiles, " + windowLabel(burst.profile.duration) + " each", C.sparkline(arrivals, "var(--foam)")],
      ["i-bolt", "Most accepted (burst)", pct(thr.acceptRatio), thr.title, C.sparkline(thr.timeline.map((p) => p.accepted), color(thr.algorithm))],
      ["i-scale", "Smoothest output (burst)", smo.overshoot.toFixed(2) + "x", smo.title + ", peak " + smo.peakWindow + " per window", C.sparkline(smo.timeline.map((p) => p.served), color(smo.algorithm))],
      ["i-clock", "Shortest lockout (burst)", dur(fair.longestDrought), fair.title, C.sparkline(fair.timeline.map((p) => p.rejected), "var(--coral)")],
    ].map((k) => '<div class="glass kpi"><small>' + icon(k[0]) + esc(k[1]) + "</small><strong>" + esc(k[2]) + "</strong><span>" + esc(k[3]) + "</span>" + k[4] + "</div>").join("");

    $("#algo-cards").innerHTML = burst.results.map((x) =>
      '<article class="glass algo-card">' +
      '<header><i style="background:' + color(x.algorithm) + '"></i><h4>' + esc(x.title) + "</h4></header>" +
      '<div class="algo-row">' + C.donut(x.acceptRatio, color(x.algorithm), x.title + " accept rate") +
      '<div class="algo-facts"><span>accepted</span><b>' + x.accepted + "</b><span>rejected</span><b>" + x.rejected +
      "</b><span>overshoot</span><b>" + x.overshoot.toFixed(2) + "x</b><span>p95 delay</span><b>" + dur(x.p95Delay) + "</b></div></div>" +
      C.sparkline(x.timeline.map((p) => p.served), color(x.algorithm), { w: 240, h: 42 }) +
      "</article>").join("");

    $("#mini-profiles").innerHTML = state.profiles.map((p) =>
      '<div class="mini-profile"><b>' + esc(p.name) + "</b>" + C.sparkline(p.stats.counts, "var(--aqua)", { w: 260, h: 38 }) +
      "<span>" + p.stats.arrivals + " req</span></div>").join("");

    const notes = burst.notes.concat(race("steady").notes.slice(-1));
    $("#overview-notes").innerHTML = notes.map((n) =>
      "<li" + (/x the limit/.test(n) ? ' class="warn"' : "") + ">" + icon(/x the limit/.test(n) ? "i-bolt" : "i-drop") + "<span>" + esc(n) + "</span></li>").join("");
  }

  // ---- buckets -------------------------------------------------------
  function renderBucketStats(frame) {
    if (!frame || !frame.algos) return;
    $("#stage-profile").textContent = frame.profile;
    $("#scrub-fill").style.width = ((frame.index + 1) / frame.frames) * 100 + "%";
    const r = race(frame.profile);
    $("#scrub-marks").innerHTML = r.results[0].timeline.map((p, i) => p.arrived >= 15 ? '<i style="left:' + (i / frame.frames) * 100 + '%"></i>' : "").join("");
    $("#bucket-stats").innerHTML = frame.algos.map((x, k) => {
      const tot = frame.totals[k] || { accepted: 0, rejected: 0 };
      const all = Math.max(tot.accepted + tot.rejected, 1);
      const info = algoInfo(x.algorithm);
      return '<div class="glass bstat"><header><h4><i style="background:' + color(x.algorithm) + '"></i>' + esc(info.title) + '</h4><span class="lvl">' +
        Math.round(x.level * 100) + "% " + esc(info.holds || "") + "</span></header>" +
        '<div class="bar2"><div class="ok" style="width:' + (tot.accepted / all) * 100 + '%"></div><div class="no" style="width:' + (tot.rejected / all) * 100 + '%"></div></div>' +
        "<dl><dt>accepted so far</dt><dd>" + tot.accepted + "</dd><dt>rejected so far</dt><dd>" + tot.rejected + "</dd><dt>this slice in / out</dt><dd>" +
        x.accepted + " / " + x.rejected + "</dd><dt>reached backend</dt><dd>" + x.served + "</dd></dl>" +
        "<p>" + esc(info.good || "") + "</p></div>";
    }).join("");
  }

  function showReplay(frame) {
    $("#replay-ring").style.strokeDashoffset = (113.1 * (1 - (frame.index + 1) / frame.frames)).toFixed(1);
    $("#replay-profile").textContent = frame.profile;
    $("#replay-time").textContent = "t = " + frame.t.toFixed(1) + "s";
  }

  function onFrame(frame, tick) {
    showReplay(frame);
    if (stage && stage.reduce) return; // reduced motion keeps the balanced still frame
    if (hero) hero.setFrame(frame, tick);
    if (stage) stage.setFrame(frame, tick);
    renderBucketStats(frame);
  }

  // ---- compare -------------------------------------------------------
  const cmp = { profile: "burst", limit: 10, window: "1s", burst: 10, rate: 0, seed: 1 };
  let cmpTimer = 0, cmpSeq = 0;

  function initCompare() {
    const o = state.options;
    cmp.limit = o.limit; cmp.burst = o.burst; cmp.seed = state.seed; cmp.window = windowLabel(o.window);
    $("#c-limit").value = cmp.limit; $("#c-burst").value = cmp.burst; $("#c-seed").value = cmp.seed;
    if (![...$("#c-window").options].some((op) => op.value === cmp.window)) {
      $("#c-window").insertAdjacentHTML("beforeend", '<option value="' + esc(cmp.window) + '">' + esc(cmp.window) + "</option>");
    }
    $("#c-window").value = cmp.window;
    $("#seg-profile").innerHTML = state.profiles.map((p) =>
      '<button type="button" role="radio" data-p="' + esc(p.name) + '" aria-checked="' + (p.name === cmp.profile) + '">' + esc(p.name) + "</button>").join("");
    $("#seg-profile").addEventListener("click", (e) => {
      const b = e.target.closest("button"); if (!b) return;
      cmp.profile = b.dataset.p;
      document.querySelectorAll("#seg-profile button").forEach((x) => x.setAttribute("aria-checked", x === b));
      queueCompare();
    });
    [["#c-limit", "limit"], ["#c-burst", "burst"], ["#c-rate", "rate"], ["#c-seed", "seed"], ["#c-window", "window"]].forEach(([sel, key]) => {
      $(sel).addEventListener("input", (e) => { cmp[key] = e.target.value; showControlValues(); queueCompare(); });
    });
    $("#controls").addEventListener("submit", (e) => e.preventDefault());
    showControlValues();
    renderCompare(race("burst"));
  }

  function showControlValues() {
    $("#o-limit").textContent = cmp.limit + " / " + cmp.window;
    $("#o-burst").textContent = +cmp.burst === 0 ? "= limit" : cmp.burst;
    const base = state.profiles.find((p) => p.name === cmp.profile);
    $("#o-rate").textContent = +cmp.rate === 0 ? "profile (" + base.rate + "/s)" : cmp.rate + "/s";
  }

  function queueCompare() {
    clearTimeout(cmpTimer);
    cmpTimer = setTimeout(runCompare, 160);
  }

  async function runCompare() {
    const seq = ++cmpSeq;
    const q = new URLSearchParams({ profile: cmp.profile, limit: cmp.limit, window: cmp.window, burst: cmp.burst, seed: cmp.seed || 0 });
    if (+cmp.rate > 0) q.set("rate", cmp.rate);
    try {
      const r = await api("/api/race?" + q.toString());
      if (seq === cmpSeq) renderCompare(r);
    } catch (err) {
      $("#metric-grid").innerHTML = '<div class="glass metric empty-inline">' + emptyArt() + esc(err.message) + "</div>";
    }
  }

  function emptyArt() {
    return '<svg viewBox="0 0 160 120" aria-hidden="true"><path d="M40 40h80l-10 66H50z" stroke-width="3"/><path d="M80 12c6 8 10 13 10 18a10 10 0 0 1-20 0c0-5 4-10 10-18z" fill="currentColor" stroke="none"/></svg>';
  }

  function hbars(r, title, sub, val, fmt, lowerIsBetter) {
    const vals = r.results.map(val);
    const max = Math.max(...vals, 1e-9);
    const win = lowerIsBetter ? Math.min(...vals) : Math.max(...vals);
    return '<div class="glass metric"><h4>' + esc(title) + "</h4><p>" + esc(sub) + "</p>" + r.results.map((x, i) =>
      '<div class="hbar' + (vals[i] === win ? " win" : "") + '"><span>' + esc(x.title) + '</span><div class="track"><div class="fill" style="width:' +
      Math.max(2, (vals[i] / max) * 100).toFixed(1) + "%;background:" + color(x.algorithm) + '"></div></div><b>' + fmt(vals[i]) + "</b></div>").join("") + "</div>";
  }

  function renderCompare(r) {
    $("#metric-grid").innerHTML =
      hbars(r, "Accepted", "Share of " + r.arrivals + " requests let through. Higher is better for users.", (x) => x.acceptRatio, pct, false) +
      hbars(r, "Overshoot", "Most requests the backend saw in one window, as a multiple of the limit.", (x) => x.overshoot, (v) => v.toFixed(2) + "x", true) +
      hbars(r, "p95 delay", "Time accepted requests waited in a queue before being served.", (x) => secs(x.p95Delay), (v) => dur(v * 1e9), true) +
      hbars(r, "Longest lockout", "Longest stretch in which every arriving request was rejected.", (x) => secs(x.longestDrought), (v) => dur(v * 1e9), true);
    const bucket = secs(r.options.bucket);
    const perSlice = r.options.limit * (bucket / secs(r.options.window));
    const series = [{ values: r.results[0].timeline.map((p) => p.arrived), color: "var(--foam)", opacity: 0.45, dash: "3 4", fill: true }]
      .concat(r.results.map((x) => ({ values: x.timeline.map((p) => p.served), color: color(x.algorithm), width: 2 })));
    $("#served-chart").innerHTML = C.lines(series, { limit: perSlice, seconds: secs(r.profile.duration), label: "Requests reaching the backend per slice" }) +
      '<div class="chart-legend"><span><i style="background:var(--foam);opacity:.6"></i>arrivals</span>' +
      r.results.map((x) => '<span><i style="background:' + color(x.algorithm) + '"></i>' + esc(x.title) + "</span>").join("") +
      '<span><i style="background:var(--coral)"></i>limit per slice</span></div>';
    $("#served-caption").textContent = r.profile.name + ", per " + Math.round(bucket * 1000) + "ms slice";
  }

  // ---- traffic -------------------------------------------------------
  function renderTraffic() {
    const lim = state.options.limit / secs(state.options.window);
    $("#profile-grid").innerHTML = state.profiles.map((p) =>
      '<article class="glass profile-card"><div><h3>' + icon(PROFILE_ICON[p.name] || "i-traffic") + esc(p.name) + "</h3><p>" + esc(p.description) + "</p>" +
      '<div class="stat-row"><div><small>arrivals</small><b>' + p.stats.arrivals + "</b></div><div><small>mean rate</small><b>" + p.stats.meanRate.toFixed(1) +
      "/s</b></div><div><small>busiest second</small><b>" + Math.round(p.stats.peakRate) + "</b></div><div><small>burstiness (CV)</small><b>" + p.stats.cv.toFixed(2) + "</b></div></div></div>" +
      C.area(p.curve.filter((_, i) => i % 2 === 0), p.stats.counts, Math.round(lim * 10) / 10, "var(--aqua)") + "</article>").join("");
  }

  // ---- results -------------------------------------------------------
  function renderResults() {
    const head = "<tr><th></th>" + state.races.map((r) => "<th><b>" + esc(r.profile.name) + "</b> · " + r.arrivals + " requests</th>").join("") + "</tr>";
    const rows = ORDER.map((a) => {
      const info = algoInfo(a);
      return '<tr><th class="algo"><i style="background:' + color(a) + '"></i>' + esc(info.title) + "</th>" + state.races.map((r) => {
        const x = result(r, a);
        const alpha = (0.08 + x.acceptRatio * 0.42).toFixed(2);
        return '<td style="background:linear-gradient(135deg, rgba(62,232,212,' + alpha + '), rgba(20,110,170,' + (alpha * 0.6).toFixed(2) + '))"><strong>' + pct(x.acceptRatio) +
          "</strong><span" + (x.overshoot >= 1.3 ? ' class="over"' : "") + ">" + x.overshoot.toFixed(2) + "x peak</span><span> · p95 " + dur(x.p95Delay) + "</span></td>";
      }).join("") + "</tr>";
    }).join("");
    $("#matrix").innerHTML = "<thead>" + head + "</thead><tbody>" + rows + "</tbody>";

    $("#winners").innerHTML = state.races.map((r) => {
      const b = r.best;
      const line = (ic, label, a) => "<li>" + icon(ic) + "<span>" + label + '</span><b style="color:' + color(a) + '">' + esc(algoInfo(a).title) + "</b></li>";
      return '<article class="glass winner"><h4>' + icon(PROFILE_ICON[r.profile.name] || "i-traffic") + esc(r.profile.name) + "</h4><ul>" +
        line("i-bolt", "Most accepted", b.throughput) + line("i-scale", "Smoothest", b.smoothness) +
        line("i-clock", "Lowest delay", b.latency) + line("i-shield", "Shortest lockout", b.fairness) + "</ul>" +
        '<p class="why">' + esc(r.notes[0] || "") + "</p></article>";
    }).join("");
  }

  // ---- about ---------------------------------------------------------
  const DIAGRAMS = {
    "token-bucket": '<path d="M70 30h80l-8 66H78z" stroke="var(--aqua)" stroke-width="2.5"/><circle class="drip" cx="110" cy="16" r="4" fill="var(--aqua)" stroke="none"/><circle class="drip" cx="110" cy="16" r="4" fill="var(--aqua)" stroke="none"/><g fill="var(--aqua)" stroke="none" opacity=".8"><circle cx="96" cy="86" r="5"/><circle cx="110" cy="86" r="5"/><circle cx="124" cy="86" r="5"/><circle cx="103" cy="75" r="5"/><circle cx="117" cy="75" r="5"/></g><path d="M150 60h28M170 54l8 6-8 6" stroke="var(--muted)"/>',
    "leaky-bucket": '<path d="M70 20h80l-8 66H78z" stroke="var(--cyan)" stroke-width="2.5"/><path d="M76 58c11 4 23 4 34 0s23-4 34 0l-3 28H79z" fill="var(--cyan)" fill-opacity=".45" stroke="none"/><circle class="drip" cx="110" cy="96" r="3.5" fill="var(--cyan)" stroke="none"/><circle class="drip" cx="110" cy="96" r="3.5" fill="var(--cyan)" stroke="none"/><circle class="drip" cx="110" cy="96" r="3.5" fill="var(--cyan)" stroke="none"/>',
    "fixed-window": '<g stroke="var(--sand)" stroke-width="2"><rect x="20" y="40" width="60" height="44" rx="6"/><rect x="80" y="40" width="60" height="44" rx="6"/><rect x="140" y="40" width="60" height="44" rx="6"/></g><g fill="var(--sand)" stroke="none"><rect x="64" y="54" width="10" height="24" rx="2"/><rect x="86" y="54" width="10" height="24" rx="2"/></g><text x="80" y="104" text-anchor="middle" fill="var(--coral)" stroke="none" font-size="11">2x at the edge</text>',
    "sliding-window": '<g stroke="var(--lilac)" stroke-width="1.5" stroke-dasharray="4 4"><rect x="20" y="44" width="90" height="40" rx="6"/><rect x="110" y="44" width="90" height="40" rx="6"/></g><rect class="slide" x="44" y="36" width="90" height="56" rx="8" stroke="var(--lilac)" stroke-width="2.5" fill="var(--lilac)" fill-opacity=".12"/><text x="110" y="108" text-anchor="middle" fill="var(--muted)" stroke="none" font-size="11">prev x weight + current</text>',
  };

  function renderAbout() {
    $("#about-version").textContent = "Version " + state.version + ", seed " + state.seed + ".";
    $("#explain-grid").innerHTML = state.algorithms.map((a) =>
      '<article class="glass explain"><svg class="diagram" viewBox="0 0 220 112" aria-hidden="true">' + (DIAGRAMS[a.id] || "") + "</svg>" +
      '<h4><i style="background:' + color(a.id) + '"></i>' + esc(a.title) + "</h4><p>" + esc(a.summary) + '</p><div class="pro">' + esc(a.good) +
      '</div><div class="con">' + esc(a.bad) + "</div></article>").join("");
  }

  // ---- boot ----------------------------------------------------------
  function renderAll() {
    renderChips(); renderOverview(); renderTraffic(); renderResults(); renderAbout();
  }

  function showEmpty(title, text) {
    $("#empty").hidden = false;
    $("#empty-title").textContent = title;
    $("#empty-text").textContent = text;
  }

  function connect() {
    const es = new EventSource("/api/events?token=" + encodeURIComponent(token));
    let tick = 250;
    es.addEventListener("hello", (e) => { tick = JSON.parse(e.data).tick || 250; });
    es.addEventListener("frame", (e) => onFrame(JSON.parse(e.data), tick));
  }

  async function boot() {
    route();
    if (!token) {
      showEmpty("The gate is locked", "Open the dashboard with the link printed by 'flowgate serve'; it carries the access token.");
      return;
    }
    try {
      state = await api("/api/state");
    } catch (err) {
      showEmpty("Could not load the races", err.message);
      return;
    }
    renderAll();
    initCompare();
    hero = B.create($("#hero-canvas"), { compact: true });
    stage = B.create($("#bucket-canvas"));
    views = [hero, stage];
    route();
    if (stage.reduce) {
      const still = busiestFrame(race("burst"));
      hero.drawStatic(still); stage.drawStatic(still);
      renderBucketStats(still);
      showReplay(still);
      $("#stage-caption").textContent = "Paused at the busiest moment of the burst (t = " + still.t.toFixed(1) + "s) because reduced motion is on.";
    } else {
      renderBucketStats(frameFrom(race("burst"), 0));
    }
    connect();
  }

  boot();
})();
