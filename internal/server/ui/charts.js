// Small SVG chart helpers. Every function returns markup as a string.
(function () {
  "use strict";

  const esc = (s) => String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);
  let uid = 0;
  const id = (p) => p + "-" + (++uid);

  function scale(values, w, h, pad, maxOverride) {
    const max = Math.max(maxOverride || 0, ...values, 1e-9);
    const n = Math.max(values.length - 1, 1);
    return values.map((v, i) => [pad + (i / n) * (w - pad * 2), h - pad - (v / max) * (h - pad * 2)]);
  }

  function smooth(pts) {
    if (pts.length < 2) return "";
    let d = "M" + pts[0][0].toFixed(1) + "," + pts[0][1].toFixed(1);
    for (let i = 1; i < pts.length; i++) {
      const [x0, y0] = pts[i - 1], [x1, y1] = pts[i];
      const mx = (x0 + x1) / 2;
      d += " C" + mx.toFixed(1) + "," + y0.toFixed(1) + " " + mx.toFixed(1) + "," + y1.toFixed(1) + " " + x1.toFixed(1) + "," + y1.toFixed(1);
    }
    return d;
  }

  // sparkline draws a soft area under a smoothed line.
  function sparkline(values, color, opts) {
    opts = opts || {};
    const w = opts.w || 120, h = opts.h || 36;
    const pts = scale(values, w, h, 2, opts.max);
    const g = id("sg");
    const line = smooth(pts);
    const area = line + " L" + pts[pts.length - 1][0].toFixed(1) + "," + h + " L" + pts[0][0].toFixed(1) + "," + h + " Z";
    return '<svg class="spark" viewBox="0 0 ' + w + " " + h + '" preserveAspectRatio="none" aria-hidden="true">' +
      '<defs><linearGradient id="' + g + '" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="' + color + '" stop-opacity=".45"/><stop offset="1" stop-color="' + color + '" stop-opacity="0"/></linearGradient></defs>' +
      '<path d="' + area + '" fill="url(#' + g + ')" stroke="none"/>' +
      '<path d="' + line + '" stroke="' + color + '" stroke-width="1.6" fill="none" vector-effect="non-scaling-stroke"/></svg>';
  }

  // donut shows a ratio with the remainder in coral.
  function donut(ratio, color, label) {
    const r = 26, c = 2 * Math.PI * r, ok = Math.max(0, Math.min(1, ratio)) * c;
    return '<svg class="donut" viewBox="0 0 64 64" aria-label="' + esc(label || "") + '">' +
      '<circle cx="32" cy="32" r="' + r + '" stroke="var(--coral)" stroke-opacity=".55" stroke-width="7" fill="none"/>' +
      '<circle cx="32" cy="32" r="' + r + '" stroke="' + color + '" stroke-width="7" fill="none" stroke-linecap="round" ' +
      'stroke-dasharray="' + ok.toFixed(1) + " " + c.toFixed(1) + '" transform="rotate(-90 32 32)"/>' +
      '<text x="32" y="36" text-anchor="middle" fill="var(--text)" stroke="none" font-size="13" font-weight="650" font-family="var(--mono)">' +
      Math.round(ratio * 100) + "%</text></svg>";
  }

  // area renders a profile curve with optional bars of observed counts
  // and a horizontal limit line.
  function area(curve, bars, limit, color) {
    const w = 640, h = 200, pad = 22;
    const max = Math.max(...curve, ...(bars || []), limit || 0) * 1.1;
    const pts = scale(curve, w, h, pad, max);
    const line = smooth(pts);
    const g = id("ag");
    let out = '<svg class="area" viewBox="0 0 ' + w + " " + h + '" preserveAspectRatio="none" aria-hidden="true">' +
      '<defs><linearGradient id="' + g + '" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="' + color + '" stop-opacity=".5"/><stop offset="1" stop-color="' + color + '" stop-opacity="0"/></linearGradient></defs>';
    if (bars && bars.length) {
      const bw = (w - pad * 2) / bars.length;
      bars.forEach((b, i) => {
        const bh = (b / max) * (h - pad * 2);
        out += '<rect x="' + (pad + i * bw + 1).toFixed(1) + '" y="' + (h - pad - bh).toFixed(1) + '" width="' + Math.max(bw - 2, 1).toFixed(1) +
          '" height="' + bh.toFixed(1) + '" rx="1.5" fill="var(--foam)" fill-opacity=".16" stroke="none"/>';
      });
    }
    out += '<path d="' + line + " L" + (w - pad) + "," + (h - pad) + " L" + pad + "," + (h - pad) + ' Z" fill="url(#' + g + ')" stroke="none"/>';
    out += '<path d="' + line + '" stroke="' + color + '" stroke-width="2" fill="none"/>';
    if (limit) {
      const y = h - pad - (limit / max) * (h - pad * 2);
      out += '<line x1="' + pad + '" x2="' + (w - pad) + '" y1="' + y.toFixed(1) + '" y2="' + y.toFixed(1) + '" stroke="var(--coral)" stroke-width="1.4" stroke-dasharray="6 5"/>' +
        '<text x="' + (pad + 4) + '" y="' + (y - 6).toFixed(1) + '" text-anchor="start" fill="var(--coral)" stroke="none" font-size="11" font-family="var(--mono)">limit ' + esc(limit) + "/s</text>";
    }
    out += '<line x1="' + pad + '" x2="' + (w - pad) + '" y1="' + (h - pad) + '" y2="' + (h - pad) + '" stroke="var(--line)"/>';
    return out + "</svg>";
  }

  // lines draws several series against a shared x axis in seconds.
  function lines(series, opts) {
    const w = 900, h = 280, padL = 38, padR = 14, padT = 14, padB = 26;
    const n = Math.max(...series.map((s) => s.values.length), 2);
    const max = Math.max(opts.limit || 0, ...series.flatMap((s) => s.values)) * 1.12 || 1;
    const x = (i) => padL + (i / (n - 1)) * (w - padL - padR);
    const y = (v) => h - padB - (v / max) * (h - padT - padB);
    let out = '<svg viewBox="0 0 ' + w + " " + h + '" preserveAspectRatio="none" role="img" aria-label="' + esc(opts.label || "") + '">';
    for (let k = 0; k <= 4; k++) {
      const v = (max / 4) * k;
      out += '<line class="axis" x1="' + padL + '" x2="' + (w - padR) + '" y1="' + y(v).toFixed(1) + '" y2="' + y(v).toFixed(1) + '"/>' +
        '<text x="' + (padL - 6) + '" y="' + (y(v) + 3).toFixed(1) + '" text-anchor="end">' + Math.round(v) + "</text>";
    }
    const secs = opts.seconds || n;
    for (let k = 0; k <= 6; k++) {
      const i = Math.round(((n - 1) / 6) * k);
      out += '<text x="' + x(i).toFixed(1) + '" y="' + (h - 8) + '" text-anchor="middle">' + Math.round((secs / 6) * k) + "s</text>";
    }
    series.forEach((s) => {
      const pts = s.values.map((v, i) => [x(i), y(v)]);
      if (s.fill) {
        out += '<path d="' + smooth(pts) + " L" + x(pts.length - 1) + "," + y(0) + " L" + x(0) + "," + y(0) + ' Z" fill="' + s.color + '" fill-opacity=".08" stroke="none"/>';
      }
      out += '<path d="' + smooth(pts) + '" stroke="' + s.color + '" stroke-width="' + (s.width || 1.8) + '" fill="none"' +
        (s.dash ? ' stroke-dasharray="' + s.dash + '"' : "") + ' stroke-opacity="' + (s.opacity || 1) + '"/>';
    });
    if (opts.limit) {
      out += '<line x1="' + padL + '" x2="' + (w - padR) + '" y1="' + y(opts.limit).toFixed(1) + '" y2="' + y(opts.limit).toFixed(1) +
        '" stroke="var(--coral)" stroke-dasharray="6 5" stroke-width="1.4"/>';
    }
    return out + "</svg>";
  }

  window.FGCharts = { esc, sparkline, donut, area, lines };
})();
