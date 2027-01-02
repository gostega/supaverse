(function () {
  "use strict";
  var IRON = ["#05070d", "#1a0f3d", "#3b1366", "#6b1a7a", "#a3245f", "#d8462e", "#f2801c", "#f9b934", "#fde68a", "#ffffff"];
  var RGB = IRON.map(function (h) { return [1, 3, 5].map(function (i) { return parseInt(h.slice(i, i + 2), 16); }); });
  var DAYS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"], NS = "http://www.w3.org/2000/svg";
  var calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
  var $ = function (id) { return document.getElementById(id); };

  // inc is an index into W.incs, or -1 for the whole run. rate is simulated minutes per second, one per scale.
  var S = { view: "truth", lens: 0, inc: -1, t: 0, playing: false, rate: { inc: 0, run: 60 }, sel: null, open: false };
  var W = null, worlds = [], cache = {}, M = null;

  function esc(s) { return String(s).replace(/[&<>"]/g, function (c) { return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]; }); }
  function pct(f) { var p = f * 100; return (p > 0 && p < 1 ? "<1" : p < 100 && p > 99 ? "99" : Math.round(p)) + "%"; }
  function num(n) { return n >= 1e6 ? (n / 1e6).toFixed(n >= 1e8 ? 0 : 1) + "M" : n >= 1e4 ? Math.round(n / 1e3) + "k" : Math.round(n).toLocaleString("en-AU"); }
  function sum(a) { var s = 0; if (a) for (var i = 0; i < a.length; i++) s += a[i]; return s; }
  function pad(n) { return String(n).padStart(2, "0"); }
  function at(min) { return new Date(W.start + min * 60000); }
  function hm(min) { var d = at(min); return pad(d.getUTCHours()) + ":" + pad(d.getUTCMinutes()); }
  function dayhm(min) { return DAYS[at(min).getUTCDay()] + " " + hm(min); }
  function span(min) { min = Math.round(min); return min < 60 ? min + " min" : min % 60 ? Math.floor(min / 60) + " h " + min % 60 + " min" : min / 60 + " h"; }
  function nice(id) { var s = id.replace(/-/g, " "); return s.charAt(0).toUpperCase() + s.slice(1); }
  function name(id) { return W.sys[id] ? W.sys[id].Name : id; }
  function svg(tag, a, parent) { var e = document.createElementNS(NS, tag); for (var k in a) e.setAttribute(k, a[k]); if (parent) parent.appendChild(e); return e; }

  // ── one world, derived from its data file ─────────────────────────────────
  function derive(d) {
    var w = { d: d, start: Date.parse(d.world.start), H: d.world.hours, end: d.world.hours * 60 - 1, sys: {}, entry: {}, main: {}, pname: {}, unit: {} };
    w.value = /value/.test(d.world.metric); w.noun = w.value ? "value" : "requests";
    d.systems.forEach(function (s) { w.sys[s.ID] = s; });
    d.products.forEach(function (p) { w.entry[p.ID] = p.Entry; w.pname[p.ID] = p.Name; if (p.Metric === d.world.metric) w.main[p.ID] = 1; });
    var groups = {};
    w.units = d.units.map(function (u) {
      var vol = new Float64Array(w.H), pid = u.Products.filter(function (p) { return w.main[p]; });
      pid.forEach(function (p) { u.Vol[p].forEach(function (x, h) { vol[h] += x; }); });
      var x = { id: u.ID, persona: u.Persona, retries: u.Retries, keeps: u.Keeps, products: u.Products, entry: w.entry[pid[0] || u.Products[0]], vol: vol, tot: sum(vol), prov: u.Provisioned };
      // a customer of two products comes in at two doors; each carries its own share of the volume
      x.doors = {}; pid.forEach(function (p) { var v = sum(u.Vol[p]); if (v) x.doors[w.entry[p]] = (x.doors[w.entry[p]] || 0) + v / x.tot; });
      w.unit[x.id] = x; (groups[x.persona] = groups[x.persona] || []).push(x); return x;
    });
    w.hour = new Float64Array(w.H); w.units.forEach(function (u) { for (var h = 0; h < w.H; h++) w.hour[h] += u.vol[h]; });
    w.maxHour = Math.max.apply(null, w.hour) || 1; w.maxTot = Math.max.apply(null, w.units.map(function (u) { return u.tot; })) || 1;
    w.groups = Object.keys(groups).map(function (k) { return { id: k, name: nice(k), info: d.personas[k], units: groups[k].sort(function (a, b) { return b.tot - a.tot; }) }; })
      .sort(function (a, b) { return b.units.length - a.units.length; });
    var min = function (iso) { return (Date.parse(iso) - w.start) / 60000; };
    w.incs = d.incidents.map(function (x) {
      var i = { x: x, id: x.ID, no: "#" + parseInt(x.ID.replace(/\D/g, ""), 10), title: x.Title, s: min(x.Start), e: min(x.End), os: min(x.ObsStart), oe: min(x.ObsEnd), impair: x.Impair, lost: x.Lost || {}, rec: x.Rec || {}, intended: x.Intended || {}, hours: new Float64Array(w.H) };
      i.total = 0; Object.keys(i.lost).forEach(function (k) { i.lost[k].forEach(function (v, h) { i.hours[h] += v; i.total += v; }); });
      i.saved = 0; Object.keys(i.rec).forEach(function (k) { i.saved += sum(i.rec[k]); });
      i.intent = 0; Object.keys(i.intended).forEach(function (k) { i.intent += i.intended[k]; });
      i.share = i.intent ? i.total / i.intent : 0;
      i.unitShare = {}; w.units.forEach(function (u) { var n = i.intended[u.id] || 0; i.unitShare[u.id] = n ? sum(i.lost[u.id]) / n : 0; });
      i.groupShare = {}; w.groups.forEach(function (g) { var l = 0, n = 0; g.units.forEach(function (u) { l += sum(i.lost[u.id]); n += i.intended[u.id] || 0; }); i.groupShare[g.id] = n ? l / n : 0; });
      return i;
    }).sort(function (a, b) { return a.s - b.s; });
    // the systems that carry the world's metric in from customers
    w.doors = {}; w.units.forEach(function (u) { Object.keys(u.doors).forEach(function (k) { w.doors[k] = 1; }); });
    d.edges.forEach(function (e) { e.missing = !e.Present; e.unknown = e.Present && e.Obs == null; });
    w.incs.forEach(function (i) { i.map = readMap(d, i); i.mapShare = 0; Object.keys(w.doors).forEach(function (k) { i.mapShare = Math.max(i.mapShare, i.map[k] || 0); }); });
    return w;
  }

  // What their dependency map says when followed literally from the broken
  // system: recorded lines only, each at its recorded factor, an unmeasured one
  // as total loss. A reading made by this page; blast-radius's estimate is its own.
  function readMap(d, i) {
    var m = {}; m[i.x.Target] = i.x.Severity;
    for (var n = 0; n < d.systems.length; n++) d.edges.forEach(function (e) {
      if (e.Present && m[e.On]) m[e.From] = Math.max(m[e.From] || 0, m[e.On] * (e.Obs == null ? 1 : e.Obs));
    });
    return m;
  }

  // ── map layout, in real pixels so text never scales ───────────────────────
  // "main" runs customers → suppliers (rightwards, or downwards on a phone); "cross" is the other axis.
  function layout() {
    var box = $("map"), w = box.clientWidth, tall = w < 720, d = W.d, i; document.querySelector(".stage").classList.toggle("tall", tall);
    var out = {}, depth = {}, own = d.systems.filter(function (s) { return !s.Boundary; }), sup = d.systems.filter(function (s) { return s.Boundary; });
    d.edges.forEach(function (e) { (out[e.On] = out[e.On] || []).push(e.From); });
    function deep(id, seen) {
      if (depth[id] != null) return depth[id];
      if (seen[id]) return 0; seen[id] = 1;
      var best = 0; (out[id] || []).forEach(function (f) { if (!W.sys[f].Boundary) best = Math.max(best, deep(f, seen) + 1); });
      delete seen[id]; return depth[id] = best;
    }
    var cols = []; own.forEach(function (s) { var n = deep(s.ID, {}); (cols[n] = cols[n] || []).push(s.ID); });
    for (i = 0; i < cols.length; i++) cols[i] = cols[i] || [];
    if (sup.length) cols.push(sup.map(function (s) { return s.ID; }));
    cols[0].sort(function (a, b) { return (W.doors[b] ? 1 : 0) - (W.doors[a] ? 1 : 0); });

    M = { w: w, tall: tall, node: {}, pers: {}, cols: cols, sup: sup.length > 0 };
    var custM, h;
    if (tall) {
      var pw = (w - 20 - 6 * (W.groups.length - 1)) / W.groups.length, dots = 6, pitch = (pw - 12) / dots;
      var rows = Math.max.apply(null, W.groups.map(function (g) { return Math.ceil(g.units.length / dots); }));
      custM = 24 + 46 + rows * pitch + 6;
      W.groups.forEach(function (g, k) { M.pers[g.id] = { x: 10 + k * (pw + 6), y: 24, w: pw, h: custM - 24, dots: dots, pitch: pitch }; });
      M.pitch = 94; h = custM + 34 + cols.length * M.pitch; box.style.height = h + "px";
    } else {
      box.style.height = ""; h = box.clientHeight; var cw = 176, n = 8, need;
      do { need = 0; W.groups.forEach(function (g) { need += 48 + Math.ceil(g.units.length / n) * (160 / n) + 18; }); } while (need > h - 34 && ++n < 16);
      var y = 28 + Math.max(0, (h - 34 - need) / 2);
      W.groups.forEach(function (g) { var ph = 48 + Math.ceil(g.units.length / n) * (160 / n) + 6; M.pers[g.id] = { x: 12, y: y, w: cw, h: ph, dots: n, pitch: 160 / n }; y += ph + 12; });
      custM = 12 + cw; M.pitch = (w - custM - 4) / cols.length;
    }
    M.h = h; M.custM = custM;
    var place = {};
    cols.forEach(function (col, c) {
      if (c) col.sort(function (a, b) { return bary(a) - bary(b); });
      var cross = tall ? w : h - 30, gap = tall ? cross / Math.max(col.length, 2) : Math.min(120, cross / col.length), mid = tall ? w / 2 : 26 + cross / 2;
      var bw = tall ? Math.min(138, gap - 8) : Math.max(104, Math.min(168, M.pitch - 62)), bh = tall ? 56 : Math.min(56, gap - 8);
      col.forEach(function (id, k) {
        var main = custM + M.pitch * (c + .5) + (tall ? 34 : 12), cr = mid + (k - (col.length - 1) / 2) * gap; place[id] = cr;
        M.node[id] = { c: c, m: main, k: cr, hm: (tall ? bh : bw) / 2, hk: (tall ? bw : bh) / 2, w: bw, h: bh, x: tall ? cr : main, y: tall ? main : cr };
      });
    });
    function bary(id) { var s = 0, n = 0; d.edges.forEach(function (e) { if (e.On === id && place[e.From] != null) { s += place[e.From]; n++; } }); return n ? s / n : (tall ? w : h) / 2; }
  }
  function pt(m, k) { return M.tall ? k.toFixed(1) + " " + m.toFixed(1) : m.toFixed(1) + " " + k.toFixed(1); }
  function hop(m1, k1, m2, k2) { var q = (m2 - m1) * .5; return " C" + pt(m1 + q, k1) + " " + pt(m2 - q, k2) + " " + pt(m2, k2); }
  // A line that skips a column passes through a gap between that column's cards, never behind one.
  function route(e, outAt, inAt) {
    var a = M.node[e.From], b = M.node[e.On], m = a.m + a.hm, k = a.k + outAt, end = b.k + inAt, p = "M" + pt(m, k);
    for (var c = a.c + 1; c < b.c; c++) {
      var col = M.cols[c].map(function (id) { return M.node[id]; }).sort(function (x, y) { return x.k - y.k; }); if (!col.length) continue;
      var want = k + (end - k) * (c - a.c) / (b.c - a.c), gaps = [col[0].k - col[0].hk - 12, col[col.length - 1].k + col[col.length - 1].hk + 12];
      for (var i = 1; i < col.length; i++) gaps.push((col[i - 1].k + col[i].k) / 2);
      var hi = M.tall ? M.w - 3 : M.h - 3; gaps = gaps.filter(function (g) { return g > 3 && g < hi; });
      if (!gaps.length) continue;
      var g = gaps.sort(function (x, y) { return Math.abs(x - want) - Math.abs(y - want); })[0], n = col[0];
      p += hop(m, k, n.m - n.hm, g) + " L" + pt(n.m + n.hm, g); m = n.m + n.hm; k = g;
    }
    var lab = [(m + b.m - b.hm) / 2, (k + end) / 2];
    return { d: p + hop(m, k, b.m - b.hm, end), lab: M.tall ? [lab[1], lab[0]] : lab };
  }
  function samples(path) { var n = 26, len = path.getTotalLength(), a = []; for (var i = 0; i <= n; i++) { var q = path.getPointAtLength(len * i / n); a.push([q.x, q.y]); } return a; }

  function build() {
    layout();
    var L = $("lines"), C = $("cards"); L.innerHTML = ""; C.innerHTML = "";
    L.setAttribute("viewBox", "0 0 " + M.w + " " + M.h);
    function zone(text, x, y, right) { var z = document.createElement("div"); z.className = "zone"; z.textContent = text; z.style.cssText = (right ? "right:" + right : "left:" + x) + "px;top:" + y + "px"; C.appendChild(z); }
    zone(W.units.length + " customers", 12, 4);
    var last = M.cols.length - 1;
    if (M.tall) { zone(W.d.world.observer_name + "'s systems", 12, M.custM + 16); if (M.sup) { var by = M.custM + 34 + M.pitch * last; svg("path", { d: "M0 " + (by - 4) + " H" + M.w, stroke: "#3a5274", "stroke-dasharray": "2 5" }, L); zone("Suppliers", 12, by); } }
    else { zone(W.d.world.observer_name + "'s systems", M.custM + 12 + (M.pitch - M.node[M.cols[0][0]].w) / 2, 4);
      if (M.sup) { var bx = M.custM + 12 + M.pitch * last; svg("path", { d: "M" + bx + " 6 V" + (M.h - 6), stroke: "#3a5274", "stroke-dasharray": "2 5" }, L); zone("Suppliers", bx + 10, 4); } }

    // customer links, one per group per product entry
    M.links = {};
    W.groups.forEach(function (g) {
      var n = {}, p = M.pers[g.id]; g.units.forEach(function (u) { u.products.forEach(function (id) { var e = W.entry[id]; n[e] = (n[e] || 0) + 1; }); });
      Object.keys(n).forEach(function (id) {
        var b = M.node[id], m1 = M.tall ? p.y + p.h : p.x + p.w, k1 = M.tall ? p.x + p.w / 2 : p.y + p.h / 2;
        var el = svg("path", { d: "M" + pt(m1, k1) + hop(m1, k1, b.m - b.hm, b.k), fill: "none", stroke: "#2b4365", "stroke-width": 1 + 2 * n[id] / g.units.length }, L);
        M.links[g.id + ">" + id] = { el: el, pts: samples(el), g: g.id, on: id };
      });
    });

    // dependencies; ports spread so lines leaving one system stay apart
    function ports(list, key) { var by = {}; list.forEach(function (e) { (by[e[key]] = by[e[key]] || []).push(e); }); var r = new Map(); Object.keys(by).forEach(function (k) { var other = key === "From" ? "On" : "From", n = M.node[k], step = Math.min(12, n.hk * 1.4 / by[k].length); by[k].sort(function (a, b) { return M.node[a[other]].k - M.node[b[other]].k; }).forEach(function (e, i) { r.set(e, (i - (by[k].length - 1) / 2) * step); }); }); return r; }
    var pOut = ports(W.d.edges, "From"), pIn = ports(W.d.edges, "On");
    M.edges = W.d.edges.map(function (e) {
      var r = route(e, pOut.get(e), pIn.get(e)), g = svg("g", {}, L), o = { e: e, g: g };
      o.glow = svg("path", { d: r.d, fill: "none", "stroke-width": 9, "stroke-linecap": "round", opacity: 0 }, g);
      o.line = svg("path", { d: r.d, fill: "none" }, g);
      var hit = svg("path", { d: r.d, fill: "none", stroke: "transparent", "stroke-width": 18, style: "cursor:pointer" }, g);
      o.pill = svg("g", { transform: "translate(" + r.lab + ")", style: "cursor:pointer" }, g);
      o.box = svg("rect", { y: -10, height: 20, rx: 3, fill: "#05070d", stroke: "#38547a" }, o.pill); o.txt = svg("text", { "text-anchor": "middle", y: 4.5, "font-size": 12.5, "font-family": "IBM Plex Sans, sans-serif" }, o.pill);
      o.pts = samples(o.line); o.key = e.From + ">" + e.On;
      g.addEventListener("click", function () { select({ kind: "edge", o: e }); });
      hover(g, function () { return esc(name(e.From)) + " needs " + esc(name(e.On)) + "<br>" + edgeWords(e); });
      return o;
    });
    M.edgeBy = {}; M.edges.forEach(function (o) { M.edgeBy[o.key] = o; });

    W.d.systems.forEach(function (s) {
      var n = M.node[s.ID], b = document.createElement("button"); b.className = "node";
      b.style.cssText = "left:" + (n.x - n.w / 2) + "px;top:" + (n.y - n.h / 2) + "px;width:" + n.w + "px;height:" + n.h + "px";
      b.innerHTML = "<b>" + esc(s.Name) + "</b><span></span><u></u>"; b.onclick = function () { select({ kind: "sys", o: s }); };
      C.appendChild(b); n.el = b; n.sub = b.children[1]; n.bar = b.children[2];
    });
    W.groups.forEach(function (g) {
      var p = M.pers[g.id], v = document.createElement("div"); v.className = "pers"; v.style.cssText = "left:" + p.x + "px;top:" + p.y + "px;width:" + p.w + "px;height:" + p.h + "px";
      v.innerHTML = "<button><b>" + esc(g.name) + "</b><span></span></button>"; v.firstChild.onclick = function () { select({ kind: "group", o: g }); };
      var sv = svg("svg", { width: p.w, height: Math.ceil(g.units.length / p.dots) * p.pitch }, v), left = (p.w - p.dots * p.pitch) / 2, top = M.tall ? 46 : 48;
      sv.style.cssText = "position:absolute;left:0;top:" + (top - 4) + "px";
      g.units.forEach(function (u, i) {
        var x = left + (i % p.dots + .5) * p.pitch, y = (Math.floor(i / p.dots) + .5) * p.pitch;
        u.x = p.x + x; u.y = p.y + top - 4 + y; u.r = p.pitch * (.16 + .28 * Math.sqrt(u.tot / W.maxTot));
        u.dot = svg("circle", { cx: x, cy: y, r: u.r }, sv); var hit = svg("circle", { cx: x, cy: y, r: p.pitch / 2, fill: "transparent" }, sv);
        hit.addEventListener("click", function () { select({ kind: "unit", o: u }); });
        hover(hit, function () { var i = focus(); return "<b>" + u.id + "</b> · " + u.retries + " retries" + (u.keeps ? " · has a failover" : "") + (i ? "<br>loses " + pct(i.unitShare[u.id]) + " in " + esc(i.title) : ""); });
      });
      C.appendChild(v); p.el = v; p.sub = v.querySelector("span");
    });
    size(); painted = ""; particles.length = sparks.length = 0;
  }
  function edgeWords(e) {
    if (S.view === "belief") return e.missing ? "<span class=v>not on the company's map</span>" : e.unknown ? "<span class=v>never measured, so it reads as total loss</span>" : "<span class=v>recorded: " + pct(e.Obs) + " lost when it is down</span>";
    return e.Loss < 1 ? pct(e.Loss) + " of requests fail when it is down" : "every request fails when it is down";
  }

  // ── time ──────────────────────────────────────────────────────────────────
  // The world map, when this page is open beside it and they share a clock. This page keeps the time and tells the map.
  function map() { try { return self !== top && parent.worldMap && parent.worldMap.together() ? parent.worldMap : null; } catch (e) { return null; } }
  function tell() { var m = map(); if (m && W) m.follow(S.t, S.playing); }
  function active(t) { for (var i = 0; i < W.incs.length; i++) if (t >= W.incs[i].s && t < W.incs[i].e) return W.incs[i]; return null; }
  function focus() { return S.inc >= 0 ? W.incs[S.inc] : active(S.t); }
  function range() { if (S.inc < 0) return [0, W.end]; var i = W.incs[S.inc], m = Math.max(5, Math.round((i.e - i.s) * .15)); return [Math.max(0, i.s - m), Math.min(W.end, i.e + m)]; }
  function soFar(i) {
    if (S.t >= i.e) return i.total; if (S.t <= i.s) return 0;
    var b = Math.floor(S.t / 60), v = 0; for (var h = 0; h < b; h++) v += i.hours[h];
    var lo = Math.max(i.s, b * 60), hi = Math.min(i.e, b * 60 + 60); return v + i.hours[b] * (S.t - lo) / (hi - lo);
  }
  function moveTo(t) { S.t = Math.max(0, Math.min(W.end, t)); particles.length = sparks.length = 0; if (field) field.fill(0); settle(); draw(0); tick(); tell(); }
  function choose(i, play) {
    S.inc = i; S.sel = null; if (i >= 0) S.t = range()[0]; setRange(); chrome(); moveTo(i >= 0 || map() ? S.t : 0); setPlaying(play && !calm);
    if (calm && i >= 0) moveTo(W.incs[i].s + 1);
    save();
  }
  function step(dir) {
    var i = S.inc; if (!W.incs.length) return;
    if (i < 0) { for (i = dir > 0 ? 0 : W.incs.length - 1; W.incs[i] && (dir > 0 ? W.incs[i].s <= S.t : W.incs[i].e >= S.t);) i += dir; } else i += dir;
    choose((i + W.incs.length) % W.incs.length, true);
  }
  // Beside the map and shut: it may have been shut before this page had loaded.
  function shut() { try { return self !== top && parent.document.getElementById("replay") && !parent.document.body.classList.contains("replaying"); } catch (e) { return false; } }
  function setPlaying(on) {
    if (on && shut()) on = false;
    if (on && S.t >= range()[1] - .5) {
      if (S.inc >= 0 && map() && S.t < W.end - .5) { S.inc = -1; setRange(); chrome(); } // the world goes on after an incident
      else moveTo(range()[0]);
    }
    S.playing = on; $("play").textContent = on ? "❚❚" : "▶"; $("play").setAttribute("aria-label", on ? "Pause" : "Play"); if (!on) save(); tell();
  }
  // Minutes a second inside an incident: the reader's choice, or the fastest that still leaves 40 seconds to watch it.
  function pace(i) { i = i || W.incs[S.inc]; return S.rate.inc || [3, 2, 1].filter(function (m) { return (i.e - i.s) / m >= 40; })[0] || Math.min(.5, (i.e - i.s) / 40); }
  function setRange() {
    var r = range(), s = $("seek"); s.min = r[0]; s.max = r[1]; $("speed").value = S.inc < 0 ? S.rate.run : pace(); if ($("speed").selectedIndex < 0) $("speed").value = "auto"; $("skipbox").hidden = S.inc >= 0 || !!map();
    var i = W.incs[S.inc], b = $("band"); b.hidden = !i; if (i) { b.style.left = (i.s - r[0]) / (r[1] - r[0]) * 100 + "%"; b.style.width = (i.e - i.s) / (r[1] - r[0]) * 100 + "%"; }
  }
  // Scrubbing the whole-run strip follows the playhead: into an incident, or out to the whole run.
  function scrubRun(t) {
    var a = active(t), n = a ? W.incs.indexOf(a) : -1; setPlaying(false);
    if (n !== S.inc) { S.inc = n; S.sel = null; S.t = t; setRange(); chrome(); } moveTo(t);
  }

  // ── traffic: samples for the eye, never the source of a number ────────────
  var particles = [], sparks = [], owed = 0;
  function spawn(inc) {
    var b = Math.floor(S.t / 60), r = Math.random() * W.hour[b], u = W.units[0];
    for (var i = 0; i < W.units.length; i++) { u = W.units[i]; r -= u.vol[b]; if (r <= 0) break; }
    var r = Math.random(), door = Object.keys(u.doors).find(function (k) { return (r -= u.doors[k]) <= 0; }) || u.entry;
    var f = inc ? inc.impair[door] || 0 : 0, link = M.links[u.persona + ">" + door]; if (!link) return;
    var ids = f && trail(door, inc.x.Target, inc) || wander(door), pts = [[u.x, u.y]].concat(link.pts);
    for (i = 1; i < ids.length; i++) pts = pts.concat(M.edgeBy[ids[i - 1] + ">" + ids[i]].pts);
    particles.push({ u: u, pts: pts, i: 0, s: 0, f: f, tries: 0, x: u.x, y: u.y });
  }
  function trail(from, to, inc) {
    var prev = {}, q = [from], seen = {}; seen[from] = 1;
    while (q.length) { var c = q.shift(); if (c === to) break; W.d.edges.forEach(function (e) { if (e.From === c && !seen[e.On] && inc.impair[e.On]) { seen[e.On] = 1; prev[e.On] = c; q.push(e.On); } }); }
    if (!seen[to]) return null; var p = [to]; while (p[0] !== from) p.unshift(prev[p[0]]); return p;
  }
  function wander(c) { var p = [c]; for (var k = 0; k < 4; k++) { var o = W.d.edges.filter(function (e) { return e.From === c; }); if (!o.length) break; c = o[Math.floor(Math.random() * o.length)].On; p.push(c); } return p; }
  function move(dt) {
    for (var n = particles.length - 1; n >= 0; n--) {
      var p = particles[n]; if (p.fade != null) { p.fade -= dt; if (p.fade <= 0) particles.splice(n, 1); continue; }
      p.s += (p.back ? 620 : 380) * dt;
      while (true) {
        var a = p.pts[p.i], b = p.pts[p.i + (p.back ? -1 : 1)]; if (!b) { arrive(p); break; }
        var l = Math.hypot(b[0] - a[0], b[1] - a[1]) || .01; if (p.s < l) { p.x = a[0] + (b[0] - a[0]) * p.s / l; p.y = a[1] + (b[1] - a[1]) * p.s / l; break; }
        p.s -= l; p.i += p.back ? -1 : 1;
      }
    }
  }
  function arrive(p) {
    p.s = 0; if (p.back) { p.back = false; p.tries++; p.i = 0; return; }
    if (Math.random() >= p.f) { p.fate = "ok"; p.fade = .3; return; }
    var again = p.tries < p.u.retries; sparks.push({ x: p.x, y: p.y, c: again ? "#e8b04b" : "#ff8a8a", age: 0 });
    if (again) { p.back = true; return; }
    p.fate = p.u.keeps && Math.random() < p.u.keeps ? "saved" : "lost"; p.fade = 1.1; p.x = p.u.x; p.y = p.u.y;
  }

  // ── what the Tune panel changes ───────────────────────────────────────────
  // key: [label, min, max, step, the value the page ships with, lens it belongs to (null: both)]
  var TUNE = {
    dots: ["moving dots", 0, 600, 20, 240, null],
    dot: ["dot size (px)", 1, 6, .2, 2.8, null],
    pixel: ["pixel size (px)", 1, 10, 1, 2, 1],
    levels: ["colour steps", 6, 64, 1, 10, 1],
    gain: ["sensitivity", .2, 2.5, .05, .8, 1],
    spread: ["heat spread", .4, 2.5, .05, 1, 1],
    cool: ["cooling time (s)", 1, 30, .5, 5.5, 1],
    grain: ["sensor grain", 0, .2, .005, .02, 1],
    bloom: ["bloom", 0, 1, .05, 0, 1],
    opacity: ["opacity", .2, 1, .02, .92, 1]
  };
  var PRESETS = [
    ["Default", "what the page ships with", {}],
    ["Original", "the first version: coarse 6 px pixels", { pixel: 6 }],
    ["Finest", "one-pixel heat with a smooth colour ramp", { pixel: 1, levels: 64, grain: .01 }],
    ["Clinical", "small pixels, no grain", { pixel: 2, levels: 64, grain: 0 }],
    ["Analogue", "an old sensor: coarse, grainy, glowing", { pixel: 5, levels: 10, grain: .12, bloom: .6 }]
  ];
  var P = {}; Object.keys(TUNE).forEach(function (k) { P[k] = TUNE[k][4]; });
  try { var kept = JSON.parse(localStorage.getItem("worldview.tune") || "{}"); Object.keys(TUNE).forEach(function (k) { var v = kept[k]; if (typeof v === "number" && v >= TUNE[k][1] && v <= TUNE[k][2]) P[k] = v; }); } catch (e) {}

  // ── ironbow: a heat field that failures warm and that cools slowly ────────
  var CELL = P.pixel, GW = 0, GH = 0, field = null, off = document.createElement("canvas"), offx, img, pix, ramp = [], glow = document.createElement("canvas"), fx = $("fx"), ctx = fx.getContext("2d");
  var noise = new Float32Array(65536); for (var ni = 0; ni < noise.length; ni++) noise[ni] = Math.random();
  function size() {
    var dpr = Math.min(2, devicePixelRatio || 1); fx.width = M.w * dpr; fx.height = M.h * dpr; M.dpr = dpr; grid();
  }
  function grid() {
    CELL = P.pixel; GW = Math.ceil(M.w / CELL); GH = Math.ceil(M.h / CELL); field = new Float32Array(GW * GH); off.width = GW; off.height = GH; offx = off.getContext("2d"); img = offx.createImageData(GW, GH); pix = new Uint32Array(img.data.buffer); glow.width = Math.ceil(M.w / 12); glow.height = Math.ceil(M.h / 12);
  }
  // one colour per step, packed the way canvas stores a pixel; the coldest tenth fades out so the map shows through
  function colours() {
    var px = new Uint8ClampedArray(4), one = new Uint32Array(px.buffer); ramp = [];
    for (var c = 0; c < P.levels; c++) {
      var at = c / (P.levels - 1) * (RGB.length - 1), i = Math.min(RGB.length - 2, Math.floor(at)), f = at - i;
      for (var j = 0; j < 3; j++) px[j] = Math.round(RGB[i][j] + (RGB[i + 1][j] - RGB[i][j]) * f);
      px[3] = Math.round(255 * P.opacity * Math.min(1, c / P.levels / .1)); ramp[c] = one[0];
    }
  }
  colours();
  function warm(x, y, amt, rx, ry) {
    x /= CELL; y /= CELL; rx *= P.spread / CELL; ry *= P.spread / CELL;
    for (var j = Math.max(0, Math.floor(y - ry)); j <= Math.min(GH - 1, y + ry); j++) for (var i = Math.max(0, Math.floor(x - rx)); i <= Math.min(GW - 1, x + rx); i++) {
      var q = (i - x) * (i - x) / (rx * rx) + (j - y) * (j - y) / (ry * ry); if (q < 1) field[j * GW + i] += amt * (1 - q);
    }
  }
  function heat(dt, inc) {
    var k = Math.exp(-dt / P.cool); for (var n = 0; n < field.length; n++) field[n] *= k; if (!inc) return;
    Object.keys(inc.impair).forEach(function (id) { var p = M.node[id]; if (p) warm(p.x, p.y, inc.impair[id] * .34 * dt, p.w * .72, p.h * 1.15); });
    M.edges.forEach(function (o) { var f = inc.impair[o.e.On], g = inc.impair[o.e.From]; if (f && g) o.pts.forEach(function (q, i) { if (i % 2) warm(q[0], q[1], f * o.e.Loss * .09 * dt, 13, 13); }); });
    W.units.forEach(function (u) { var s = inc.unitShare[u.id]; if (s > 0) warm(u.x, u.y, s * .13 * dt, u.r + 16, u.r + 16); });
  }
  function settle() { if (S.lens && W) for (var k = 0, i = active(S.t); k < 24; k++) heat(.5, i); }
  function draw(dt) {
    ctx.setTransform(1, 0, 0, 1, 0, 0); ctx.clearRect(0, 0, fx.width, fx.height); ctx.globalAlpha = 1;
    if (S.lens) {
      var L = P.levels, at = Math.random() * 65536 | 0;
      for (var n = 0; n < field.length; n++) pix[n] = ramp[Math.min(.999, field[n] * P.gain + noise[n + at & 65535] * P.grain) * L | 0];
      offx.putImageData(img, 0, 0); ctx.imageSmoothingEnabled = false; ctx.drawImage(off, 0, 0, GW * CELL * M.dpr, GH * CELL * M.dpr);
      if (P.bloom) {
        var g = glow.getContext("2d"); g.clearRect(0, 0, glow.width, glow.height); g.drawImage(off, 0, 0, GW * CELL / 12, GH * CELL / 12);
        ctx.imageSmoothingEnabled = true; ctx.globalCompositeOperation = "lighter"; ctx.globalAlpha = P.bloom; ctx.drawImage(glow, 0, 0, glow.width * 12 * M.dpr, glow.height * 12 * M.dpr); ctx.globalCompositeOperation = "source-over"; ctx.globalAlpha = 1;
      }
    }
    ctx.setTransform(M.dpr, 0, 0, M.dpr, 0, 0);
    particles.forEach(function (p) {
      ctx.globalAlpha = p.fade != null ? Math.min(1, p.fade * 1.5) : .9; ctx.fillStyle = p.fate === "lost" ? "#ff8a8a" : p.fate === "saved" ? "#7dd48f" : p.tries || p.back ? "#e8b04b" : "#cfe6ff";
      if (p.fate === "lost" || p.fate === "saved") { ctx.beginPath(); ctx.arc(p.x + (p.fate === "saved" ? -(1.1 - p.fade) * 18 : 0), p.y + (p.fate === "lost" ? (1.1 - p.fade) * 14 : 0), P.dot, 0, 7); ctx.fill(); } else ctx.fillRect(p.x - P.dot / 2, p.y - P.dot / 2, P.dot, P.dot);
    });
    ctx.lineWidth = 1.2;
    sparks.forEach(function (s) { var k = s.age / .5; ctx.globalAlpha = 1 - k; ctx.strokeStyle = s.c; ctx.beginPath(); for (var i = 0; i < 7; i++) { var a = i * .9 + s.x; ctx.moveTo(s.x + Math.cos(a) * (3 + k * 8), s.y + Math.sin(a) * (3 + k * 8)); ctx.lineTo(s.x + Math.cos(a) * (6 + k * 14), s.y + Math.sin(a) * (6 + k * 14)); } ctx.stroke(); });
    ctx.globalAlpha = 1;
  }

  // ── the map's state: truth, or their map followed literally ───────────────
  var painted = "";
  function near() {   // what a selected system or line touches: everything it needs and everything that needs it
    if (!S.sel || S.sel.kind === "unit" || S.sel.kind === "group") return null;
    var on = {}, o = S.sel.o; function go(id, a, b) { if (on[id + a]) return; on[id] = on[id + a] = 1; W.d.edges.forEach(function (e) { if (e[a] === id) go(e[b], a, b); }); }
    if (S.sel.kind === "edge") { go(o.From, "On", "From"); go(o.On, "From", "On"); } else { go(o.ID, "On", "From"); go(o.ID, "From", "On"); } return on;
  }
  function paint() {
    var inc = active(S.t), belief = S.view === "belief", key = [inc && inc.id, S.view, S.sel && (S.sel.o.ID || S.sel.o.id || S.sel.o.From + S.sel.o.On), S.lens].join("|"); if (key === painted) return; painted = key;
    var imp = inc ? belief ? inc.map : inc.impair : {}, set = near();
    $("map").classList.toggle("heat", !!S.lens);
    W.d.systems.forEach(function (s) {
      var n = M.node[s.ID], f = imp[s.ID] || 0, real = inc ? inc.impair[s.ID] || 0 : 0, root = inc && inc.x.Target === s.ID, c = "node" + (s.Boundary ? " sup" : ""), t;
      if (f) c += belief ? " vio" : f > .5 ? " red" : " amb"; if (root) c += " root"; if (set && !set[s.ID]) c += " dim"; if (S.sel && S.sel.o === s) c += " sel";
      if (belief) t = f ? root ? "Logged down" : "Map: " + pct(f) : real ? "Map says fine" : "";
      else if (root) t = inc.x.Kind === "stop" ? "Down" : inc.x.Kind === "starve" ? "Starved" : pct(inc.x.Severity) + " failing"; else if (inc && inc.x.By === s.ID) t = "Causing the flood"; else t = f ? pct(f) + " failing" : "";
      n.el.className = c; n.sub.textContent = t; n.sub.hidden = !t; n.bar.style.width = f * 100 + "%";
    });
    M.edges.forEach(function (o) {
      var e = o.e, hot = inc && imp[e.On] && imp[e.From] && !(belief && e.missing), col = "#5f8fc4", w = 1 + 1.4 * e.Loss, dash = "", label = !belief && e.Loss < 1 ? pct(e.Loss) : "";
      if (belief) { w = 1.8; if (e.missing) { col = "#d9a3ff"; dash = "2 6"; label = "✕"; } else if (e.unknown) { col = "#d9a3ff"; label = "?"; } else label = e.Obs < 1 ? pct(e.Obs) : ""; }
      if (hot) col = belief ? "#d9a3ff" : imp[e.On] * e.Loss > .5 ? "#ff8a8a" : "#e8b04b";
      o.line.setAttribute("stroke", col); o.line.setAttribute("stroke-width", hot ? w + .8 : w); o.line.setAttribute("stroke-dasharray", dash);
      o.glow.setAttribute("stroke", col); o.glow.setAttribute("opacity", hot ? .2 : 0); o.g.setAttribute("opacity", set && !(set[e.From] && set[e.On]) ? .15 : 1);
      o.pill.setAttribute("visibility", label ? "visible" : "hidden"); o.txt.textContent = label; o.txt.setAttribute("fill", col === "#5f8fc4" ? "#c8d6e5" : col); o.box.setAttribute("stroke", col);
      var bw = label.length * 7.5 + 12; o.box.setAttribute("width", bw); o.box.setAttribute("x", -bw / 2);
    });
    Object.keys(M.links).forEach(function (k) { M.links[k].el.setAttribute("opacity", set && !set[M.links[k].on] ? .2 : 1); });
    W.groups.forEach(function (g) {
      var p = M.pers[g.id], f = inc ? inc.groupShare[g.id] : 0;
      p.sub.innerHTML = f ? "<span class='" + (f > .5 ? "r" : "a") + "' style='margin:0'>" + pct(f) + " lost</span>" : g.units.length + (M.tall ? ", " : " customers, ") + g.info.retries + (g.info.retries === 1 ? " retry" : " retries");
      p.el.className = "pers" + (S.sel && S.sel.kind === "group" && S.sel.o !== g ? " dim" : "");
      g.units.forEach(function (u) {
        var s = inc ? inc.unitShare[u.id] : 0, sel = S.sel && S.sel.o === u;
        u.dot.setAttribute("fill", s > .5 ? "#ff8a8a" : s > 0 ? "#e8b04b" : "#8fc9ff"); u.dot.setAttribute("fill-opacity", s ? 1 : .55);
        u.dot.setAttribute("stroke", sel ? "#fff" : belief && u.prov ? "#d9a3ff" : "none"); u.dot.setAttribute("stroke-width", sel ? 2.5 : 1.5);
      });
    });
  }

  // ── words ─────────────────────────────────────────────────────────────────
  function fault(i) { var n = "<strong>" + esc(name(i.x.Target)) + "</strong>"; return i.x.Kind === "stop" ? n + " is down." : i.x.Kind === "starve" ? n + " is starved by " + esc(name(i.x.By)) + "." : n + " is failing " + pct(i.x.Severity) + " of requests."; }
  function moved(i) { var h = (i.os - i.s) / 60; return h ? span(Math.abs(h) * 60) + (h < 0 ? " early" : " late") : ""; }
  function mapSays(i) { return i.mapShare ? i.mapShare > .995 ? "everything is lost" : pct(i.mapShare) + " is lost" : "no customer is affected"; }
  function caption() {
    var a = active(S.t), i = focus(), l1, l2 = "";
    if (S.view === "belief" && i) {
      l1 = "The company's map says <strong class=v>" + mapSays(i) + "</strong>. In truth <strong>" + pct(i.share) + "</strong> of " + W.noun + " was lost.";
      l2 = esc(W.d.world.observer_name) + (moved(i) ? " logged it at <span class=v>" + dayhm(i.os) + "</span>, " + moved(i) + "." : " logged it at the right time.");
    } else if (a) {
      var d = Object.keys(W.doors).filter(function (k) { return a.impair[k]; }).sort(function (x, y) { return a.impair[y] - a.impair[x]; })[0];
      l1 = fault(a) + (d && d !== a.x.Target ? " " + pct(a.impair[d]) + " of requests to " + esc(name(d)) + " fail." : "");
      l2 = a.share < (a.impair[d] || 0) * .85 ? "Retries and failover win much of it back: customers lose " + pct(a.share) + " of " + W.noun + "." : "Retries barely help: customers lose " + pct(a.share) + " of " + W.noun + ".";
    } else if (i && S.t < i.s) { l1 = "All working."; l2 = "Next: <strong>" + esc(i.title) + "</strong>, in " + span(Math.ceil(i.s - S.t)) + "."; }
    else if (i) { l1 = "Recovered. <strong>" + esc(i.title) + "</strong> lasted " + span(i.e - i.s) + "."; l2 = "Customers lost " + num(i.total) + " of " + num(i.intent) + unit() + " (" + pct(i.share) + ")."; }
    else { var n = W.incs.filter(function (x) { return x.s > S.t; })[0]; l1 = "All working."; l2 = n ? "Next: " + esc(n.title) + ", in " + span(n.s - S.t) + "." : "No more incidents in this run."; }
    var h = "<div>" + l1 + "</div>" + (l2 ? "<div class=t>" + l2 + "</div>" : ""), c = $("caption"); if (c.dataset.h !== h) { c.dataset.h = h; c.innerHTML = h; }
  }
  function unit() { return W.value ? " minor units" : " requests"; }

  // ── details ───────────────────────────────────────────────────────────────
  function meter(f) { return "<span class=meter><i class='" + (f > .5 ? "hot" : "") + "' style='width:" + f * 100 + "%'></i></span>"; }
  function reasons(i) {
    var r = []; W.d.edges.forEach(function (e) {
      if (e.missing && i.impair[e.On] && i.impair[e.From] && !i.map[e.From]) r.push("The company's map has no line from " + esc(name(e.From)) + " to " + esc(name(e.On)) + ", so " + esc(name(e.From)) + " looks fine.");
      if (e.unknown && i.map[e.On]) r.push(esc(name(e.From)) + "'s need for " + esc(name(e.On)) + " was never measured, so it reads as total loss" + (e.Key != null ? ". The true figure is " + pct(e.Key) + "." : "."));
    });
    if (moved(i)) { var o = W.incs.filter(function (x) { return x.s < i.oe && x.e > i.os; })[0]; r.push(esc(W.d.world.observer_name) + " logged it " + moved(i) + ". " + (!o ? "Nothing was failing at that time." : o === i ? "The logged time only partly covers it." : "A different incident was running then: " + esc(o.title) + ".")); }
    return r;
  }
  function verdict(i) { var d = Math.round((i.mapShare - i.share) * 100); return !i.mapShare ? "The company's map misses this incident." : Math.abs(d) < 1 ? "The company's map matches the loss." : "The company's map " + (d > 0 ? "over" : "under") + "states the loss by " + Math.abs(d) + (Math.abs(d) === 1 ? " point." : " points."); }
  function incPanel(i) {
    var r = reasons(i), sys = Object.keys(i.impair).sort(function (a, b) { return i.impair[b] - i.impair[a]; });
    var top = W.units.filter(function (u) { return i.lost[u.id]; }).sort(function (a, b) { return sum(i.lost[b.id]) - sum(i.lost[a.id]); }).slice(0, 3);
    return "<section class=panel><h2>" + esc(i.title) + "</h2><div><span class=big id=lost></span></div><div class=meter><i id=lostbar></i></div><p class=muted id=lostof></p></section>" +
      "<section class=panel><h3>" + verdict(i) + "</h3><table><thead><tr><th></th><th>What really happened</th><th>What the records say</th></tr></thead><tbody>" +
      "<tr><th>When</th><td>" + dayhm(i.s) + "<br>to " + hm(i.e) + "</td><td class=v>" + dayhm(i.os) + "<br>to " + hm(i.oe) + "</td></tr>" +
      "<tr><th>Lost</th><td>" + pct(i.share) + "</td><td class=v>" + (i.mapShare ? pct(i.mapShare) : "none") + "</td></tr></tbody></table>" +
      (r.length ? "<ul class=why><li>" + r.join("</li><li>") + "</li></ul>" : "") + "</section>" +
      "<section class=panel><h3>Who lost most</h3><div class=rows>" + W.groups.map(function (g) { return "<button class=row data-go='group:" + g.id + "'><span>" + esc(g.name) + "<br><small>" + g.info.retries + (g.info.retries === 1 ? " retry" : " retries") + "</small></span>" + meter(i.groupShare[g.id]) + "<span>" + pct(i.groupShare[g.id]) + "</span></button>"; }).join("") + "</div>" +
      "<p class=muted>Largest by volume: " + top.map(function (u) { return "<button class=link data-go='unit:" + u.id + "'>" + u.id + "</button> " + num(sum(i.lost[u.id])); }).join(", ") + "</p></section>" +
      "<section class=panel><h3>Requests failing, before retries</h3><div class=rows>" + sys.map(function (id) { return "<button class=row data-go='sys:" + id + "'><span>" + esc(name(id)) + "</span>" + meter(i.impair[id]) + "<span>" + pct(i.impair[id]) + "</span></button>"; }).join("") + "</div></section>";
  }
  var FAULTS = { drop_edges: "Dependencies never written down", impact_unknown: "Impact never measured", provisioned_only: "Usage taken from config, not traffic", skew_last_verified: "Records not checked recently", wrong_scope: "Usage counted for the wrong thing", shift_incident: "Incident times in the wrong zone" };
  function runPanel() {
    var tot = sum(W.hour), lost = W.incs.reduce(function (a, i) { return a + i.total; }, 0);
    return "<section class=panel><h2>" + esc(W.d.world.title) + "</h2><div><span class=big>" + pct(lost / tot) + "<small>of all " + W.noun + " lost, over " + span(W.H * 60) + "</small></span></div><p class=muted>" + num(lost) + " of " + num(tot) + unit() + ", in " + W.incs.length + " incidents. Pick one above to replay it.</p></section>" +
      "<section class=panel><h3>What the company's records get wrong</h3><ul class=why>" + W.d.degradations.map(function (a) {
        var x = a.details || {}, arrow = function (s) { return s.split("->").map(name).map(esc).join(" → "); }, t = a.kind === "shift_incident" ? "all " + a.changed + " logged " + Math.abs(a.hours) + " h " + (a.hours < 0 ? "early" : "late") : x.dropped ? x.dropped.map(arrow).join("; ") : x.edges ? x.edges.map(arrow).join("; ") : a.kind === "skew_last_verified" ? a.changed + " rows are " + a.days + " days older than they look" : a.changed + " usage rows";
        return "<li>" + esc(FAULTS[a.kind] || nice(a.kind)) + "<br><span class=muted>" + t + "</span></li>"; }).join("") + "</ul></section>";
  }
  function selPanel() {
    var k = S.sel.kind, o = S.sel.o, h, links = function (list) { return list.length ? list.map(function (id) { return "<button class=link data-go='sys:" + id + "'>" + esc(name(id)) + "</button>"; }).join(", ") : "nothing"; };
    var back = "<button class=link data-back>← " + (S.inc >= 0 ? esc(W.incs[S.inc].title) : "Whole run") + "</button>";
    if (k === "sys") {
      var hit = W.incs.filter(function (i) { return i.impair[o.ID]; });
      h = "<h2>" + esc(o.Name) + "</h2><p class=muted>" + (o.Boundary ? "A supplier's system, outside " + esc(W.d.world.observer_name) + "'s control." : (o.Category === "api" ? "API" : nice(o.Category)) + (o.Owner ? ", owned by " + esc(o.Owner) : "") + ".") + "</p><table><tr><th>Needs</th><td>" + links(W.d.edges.filter(function (e) { return e.From === o.ID; }).map(function (e) { return e.On; })) + "</td></tr><tr><th>Needed by</th><td>" + links(W.d.edges.filter(function (e) { return e.On === o.ID; }).map(function (e) { return e.From; })) + "</td></tr></table>" +
        "<h3>Fails in " + hit.length + " of " + W.incs.length + " incidents</h3><div class=rows>" + hit.map(function (i) { return "<button class=row data-go='inc:" + W.incs.indexOf(i) + "'><span>" + esc(i.title) + "</span>" + meter(i.impair[o.ID]) + "<span>" + pct(i.impair[o.ID]) + "</span></button>"; }).join("") + "</div>";
    } else if (k === "edge") {
      h = "<h2>" + esc(name(o.From)) + " needs " + esc(name(o.On)) + "</h2><table><tr><th>When it is down</th><td>" + pct(o.Loss) + " of requests fail" + (o.Key != null ? "; " + pct(o.Key) + " is lost after retries" : "") + "</td></tr><tr><th>In the company's records</th><td class=v>" + (o.missing ? "Nothing. The line is not on the company's map." : o.unknown ? "Never measured, so it reads as total loss." : pct(o.Obs) + " lost") + "</td></tr><tr><th>Kind</th><td>" + esc(o.Kind.replace(/_/g, " ")) + "</td></tr></table>" + (o.Notes ? "<p class=muted>" + esc(o.Notes) + "</p>" : "");
    } else if (k === "group") {
      var i = focus(), list = o.units.slice().sort(function (a, b) { return i ? i.unitShare[b.id] - i.unitShare[a.id] : b.tot - a.tot; });
      h = "<h2>" + esc(o.info.title) + "</h2><p class=muted>" + o.units.length + " customers. A failed request is tried " + (o.info.retries + 1) + " times in all." + (i ? " Share lost in this incident:" : " Share of the world's " + W.noun + ":") + "</p><div class=rows>" + list.map(function (u) { var f = i ? i.unitShare[u.id] : u.tot / sum(W.hour); return "<button class=row data-go='unit:" + u.id + "'><span>" + u.id + (u.keeps ? " <small>has a failover</small>" : "") + "</span>" + meter(f) + "<span>" + pct(f) + "</span></button>"; }).join("") + "</div>";
    } else {
      var j = focus(), n = o.retries + 1, ds = Object.keys(o.doors), over = function (pow) { return j ? ds.reduce(function (a, k) { return a + o.doors[k] * Math.pow(j.impair[k] || 0, pow); }, 0) : 0; }, p = over(1);
      h = "<h2>Customer " + o.id + "</h2><p class=muted>" + esc(W.d.personas[o.persona].title) + "</p>" + (j && p ? "<p>Each request had a " + pct(p) + " chance of failing. This customer tries " + n + " times, so " + (ds.length > 1 ? "across its products about " + pct(over(n)) : pct(p) + (n > 1 ? " to the power of " + n : "") + ", or " + pct(over(n)) + ",") + " should be lost." + (o.keeps ? " Its failover keeps " + pct(o.keeps) + " of that." : "") + "</p>" : "") +
        "<table><tr><th>Failover</th><td>" + (o.keeps ? "keeps " + pct(o.keeps) + " of failing volume" : "none") + "</td></tr><tr><th>Uses</th><td>" + (esc(o.products.map(function (p) { return W.pname[p] || nice(p); }).join(", ")) || "nothing") + "</td></tr><tr><th>Usage record</th><td class=v>" + (o.prov ? "a config flag, not traffic" : "seen in traffic") + "</td></tr></table>" +
        "<h3>Lost in each incident</h3><div class=rows>" + W.incs.map(function (i, q) { return "<button class=row data-go='inc:" + q + "'><span>" + esc(i.title) + "</span>" + meter(i.unitShare[o.id]) + "<span>" + pct(i.unitShare[o.id]) + "</span></button>"; }).join("") + "</div>";
    }
    return "<section class=panel>" + back + h + "</section>";
  }
  var sideKey = "";
  function side(force) {
    var i = focus(), key = [W.d.world.name, i && i.id, S.sel && S.sel.kind + (S.sel.o.ID || S.sel.o.id || S.sel.o.From + S.sel.o.On)].join("|");
    if (force || key !== sideKey) { sideKey = key; $("side").innerHTML = S.sel ? selPanel() : i ? incPanel(i) : runPanel(); $("side").scrollTop = 0; }
    if (!i || S.sel) return;
    var s = soFar(i), done = S.t >= i.e; $("lost").innerHTML = num(s) + "<small>" + (done ? "lost" : "lost so far") + "</small>"; $("lostbar").style.width = i.intent ? s / i.intent * 100 + "%" : 0;
    $("lostof").textContent = "Of " + num(i.intent) + unit() + " attempted, " + num(i.total) + " (" + pct(i.share) + ") is lost by the end." + (i.saved ? " Failover saves " + num(i.saved) + "." : "");
  }
  function select(x) {
    if (S.sel && x && S.sel.o === x.o) x = null; S.sel = x; paint(); side();
    if (x && M.tall) { var r = $("side").getBoundingClientRect(); if (r.top > innerHeight - 220) $("side").scrollIntoView({ behavior: calm ? "auto" : "smooth", block: "center" }); } save();
  }
  $("side").addEventListener("click", function (ev) {
    var b = ev.target.closest("[data-go],[data-back]"); if (!b) return; if (!b.dataset.go) return select(null);
    var a = b.dataset.go.split(":"), k = a[0], id = a.slice(1).join(":"); if (k === "inc") return choose(+id, true);
    select({ kind: k, o: k === "sys" ? W.sys[id] : k === "unit" ? W.unit[id] : W.groups.filter(function (g) { return g.id === id; })[0] });
  });

  // ── the whole run: one row per customer group, or per customer ────────────
  var cv = $("strip"), sx = cv.getContext("2d"), ST = null;
  function strip() {
    var w = cv.clientWidth || $("stripbox").clientWidth, dpr = Math.min(2, devicePixelRatio || 1), gut = w < 720 ? 92 : 112, top = 20, rowH = S.open ? 7 : 16, belief = S.view === "belief", bh = W.d.world.bucket_hours || 1, rows = [], y = top;
    W.groups.forEach(function (g) { (S.open ? g.units.map(function (u) { return [u]; }) : [g.units]).forEach(function (us, k) { rows.push({ us: us, y: y, name: k ? "" : g.name, g: g }); y += rowH; }); if (S.open) y += 8; });
    var h = y + 16; cv.style.height = h + "px"; cv.width = w * dpr; cv.height = h * dpr; sx.setTransform(dpr, 0, 0, dpr, 0, 0); sx.clearRect(0, 0, w, h);
    var cw = (w - gut) / W.H; ST = { gut: gut, cw: cw, rows: rows, rowH: rowH, w: w }; sx.font = "12.5px 'IBM Plex Sans', sans-serif";
    rows.forEach(function (r) {
      var v = new Float64Array(W.H), l = new Float64Array(W.H);
      r.us.forEach(function (u) { for (var q = 0; q < W.H; q++) v[q] += u.vol[q]; W.incs.forEach(function (i) { var a = i.lost[u.id]; if (a) for (var q = 0; q < W.H; q++) l[q] += a[q]; }); });
      r.v = v; r.l = l; var peak = Math.max.apply(null, v) || 1;
      if (r.name) { sx.fillStyle = "#c8d6e5"; sx.fillText(r.name, 0, r.y + 12); }
      for (var q = 0; q < W.H; q++) {
        var vol = v[q]; if (belief && bh > 1) { var s = Math.floor(q / bh) * bh; vol = 0; for (var z = s; z < s + bh && z < W.H; z++) vol += v[z] / bh; }
        var k = vol / peak, x = gut + q * cw; sx.fillStyle = "rgba(143,201,255," + (.07 + .4 * k) + ")";
        if (l[q] > 0 && v[q]) sx.fillStyle = IRON[3 + Math.min(6, Math.floor(l[q] / v[q] * 7))];
        sx.fillRect(x, r.y, Math.max(1, cw - (cw > 4 ? 1 : 0)), rowH - 1);
      }
    });
    var clear = 0, gap = [6, 12, 24].filter(function (g) { return g * cw > 44; })[0] || 24;
    for (var q = 0; q < W.H; q += gap) { var d = at(q * 60), mid = d.getUTCHours() === 0; sx.fillStyle = mid ? "#c8d6e5" : "#8ba0ba"; sx.fillText(mid ? DAYS[d.getUTCDay()] + " " + d.getUTCDate() : pad(d.getUTCHours()) + ":00", gut + q * cw, h - 3); }
    W.incs.forEach(function (i, n) {
      var x = gut + i.s / 60 * cw, ww = Math.max(3, (i.e - i.s) / 60 * cw), on = n === S.inc; sx.fillStyle = on ? "#eaf3fc" : "#ff8a8a"; sx.fillRect(x, top - 5, ww, 3); clear = Math.max(clear, Math.min(x, w - 18)); sx.fillText(i.no, clear, top - 8); clear += 19;
      if (belief) { var ox = gut + i.os / 60 * cw; if (ox + 4 < gut || ox > w) return; sx.strokeStyle = "#d9a3ff"; sx.lineWidth = on ? 2 : 1; sx.setLineDash([3, 2]); sx.strokeRect(Math.max(gut, ox) + .5, top + .5, Math.max(4, (i.oe - i.os) / 60 * cw), y - top - 1); sx.setLineDash([]); }
    });
    $("stripkey").innerHTML = "share lost each hour: 0<span class=ramp></span>100% " + (belief ? "<span class=v>dashed: when the company logged it</span>" : "");
    $("expand").textContent = S.open ? "Show groups" : "Show every customer"; $("expand").setAttribute("aria-expanded", S.open); headAt();
  }
  function headAt() { if (ST) $("head").style.left = ST.gut + S.t / 60 * ST.cw + "px"; }
  var dragging = false, box = $("stripbox");
  function stripT(ev) { return Math.max(0, Math.min(W.end, (ev.clientX - box.getBoundingClientRect().left - ST.gut) / ST.cw * 60)); }
  box.addEventListener("pointerdown", function (ev) { if (!W) return; dragging = true; try { box.setPointerCapture(ev.pointerId); } catch (e) {} scrubRun(stripT(ev)); });
  box.addEventListener("pointermove", function (ev) {
    if (!W) return; if (dragging) { hideTip(); return scrubRun(stripT(ev)); } if (ev.pointerType !== "mouse") return;
    var y = ev.clientY - cv.getBoundingClientRect().top, r = ST.rows.filter(function (r) { return y >= r.y && y < r.y + ST.rowH; })[0], q = Math.floor(stripT(ev) / 60); if (!r) return hideTip();
    tip(ev, "<b>" + (S.open ? r.us[0].id : esc(r.g.name)) + "</b>, " + dayhm(q * 60) + " to " + hm(q * 60 + 60) + "<br>" + num(r.v[q]) + " attempted" + (r.l[q] ? ", <span class=r>" + num(r.l[q]) + " lost (" + pct(r.l[q] / r.v[q]) + ")</span>" : ""));
  });
  ["pointerup", "pointercancel"].forEach(function (n) { box.addEventListener(n, function () { if (dragging) { dragging = false; save(); } }); }); box.addEventListener("pointerleave", hideTip);
  $("expand").onclick = function () { S.open = !S.open; strip(); relayout(); };

  // ── chrome ────────────────────────────────────────────────────────────────
  function press(id, attr, val) { $(id).querySelectorAll("button").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset[attr] === String(val))); }); }
  function chrome() {
    var belief = S.view === "belief"; press("views", "v", S.view); press("lens", "l", S.lens); $("views").lastElementChild.textContent = "What " + W.d.world.observer_name + "'s records say"; press("worlds", "w", W.d.world.name); tuneEl.querySelector("[data-g='1']").hidden = !S.lens;
    $("incs").innerHTML = "<button class='inc run' data-i=-1 aria-current=" + (S.inc < 0) + "><b>Whole run</b><small>" + span(W.H * 60) + "</small></button>" + W.incs.map(function (i, n) {
      return "<button class=inc data-i=" + n + " aria-current=" + (n === S.inc) + " title=\"" + esc(i.title) + "\"><b>" + esc(i.title) + "</b><small><span>" + i.no + " " + (belief ? "<span class=v>" + dayhm(i.os) + "</span>" : dayhm(i.s)) + "</span>" + (belief ? "<em class=v>" + (i.mapShare ? "map: " + pct(i.mapShare) : "not on map") + "</em>" : "<em>" + pct(i.share) + " lost</em>") + "</small></button>"; }).join("");
    var c = $("incs").querySelector("[aria-current=true]"), n = $("incs"); if (c) n.scrollLeft = c.offsetLeft - (n.clientWidth - c.offsetWidth) / 2;
    $("key").innerHTML = belief ? "<span class=v><i style='border-top-style:dotted'></i>✕ not on the company's map</span><span class=v><i></i>? never measured</span><span><i class=d style='background:none;border:1.5px solid var(--violet)'></i>usage from config</span>"
      : "<span><i class=d style='color:var(--blue)'></i>working</span><span><i class=d style='color:var(--amber)'></i>partly failing</span><span><i class=d style='color:var(--red)'></i>mostly failing</span><span>65% on a line: fail if it goes down</span>";
    if (!belief) $("key").lastChild.textContent = "% on a line: requests that fail when it is down";
    painted = ""; paint(); side(true); caption(); strip();
  }
  function tick() { paint(); caption(); side(); headAt(); var s = $("seek"); s.value = S.t; s.setAttribute("aria-valuetext", dayhm(S.t)); $("clock").textContent = dayhm(S.t) + (M.tall ? "Z" : " UTC"); }
  function setView(v) { S.view = v; chrome(); save(); }
  function setLens(l) { S.lens = l; field.fill(0); settle(); chrome(); draw(0); }

  // ── tune: change the picture live, and copy the values out ────────────────
  var tuneEl = $("tune"), due = 0;
  $("tunerows").innerHTML = [[1, "Ironbow"], [null, "Both views"]].map(function (g) {
    return "<fieldset data-g='" + g[0] + "'><legend>" + g[1] + "</legend>" + Object.keys(TUNE).filter(function (k) { return TUNE[k][5] === g[0]; }).map(function (k) {
      var t = TUNE[k]; return "<label><span>" + t[0] + "</span><output></output><input type=range data-k=" + k + " min=" + t[1] + " max=" + t[2] + " step=" + t[3] + "></label>"; }).join("") + "</fieldset>"; }).join("");
  $("preset").innerHTML = "<option value=-1 hidden>Custom</option>" + PRESETS.map(function (x, i) { return "<option value=" + i + ">" + x[0] + "</option>"; }).join("");
  function presetNow() { return PRESETS.findIndex(function (x) { return Object.keys(TUNE).every(function (k) { return P[k] === (k in x[2] ? x[2][k] : TUNE[k][4]); }); }); }
  function syncTune() {
    tuneEl.querySelectorAll("input").forEach(function (i) { var k = i.dataset.k; i.value = P[k]; i.previousElementSibling.textContent = P[k]; });
    var n = presetNow(); $("preset").value = n; $("presetnote").textContent = n < 0 ? "your own values" : PRESETS[n][1];
  }
  function tuned() {   // at most one rebuild a frame, however fast a slider moves
    syncTune(); try { localStorage.setItem("worldview.tune", JSON.stringify(P)); } catch (e) {}
    if (!due) due = requestAnimationFrame(function () { due = 0; colours(); if (!W) return; if (CELL !== P.pixel) { grid(); settle(); } else if (!S.playing) { field.fill(0); settle(); } draw(0); });
  }
  function openTune(on) { tuneEl.hidden = !on; $("tunebtn").setAttribute("aria-expanded", String(on)); if (on) syncTune(); }
  $("tunebtn").onclick = function () { openTune(tuneEl.hidden); };
  $("tuneclose").onclick = function () { openTune(false); $("tunebtn").focus(); };
  $("tunerows").oninput = function (ev) { P[ev.target.dataset.k] = +ev.target.value; tuned(); };
  $("preset").onchange = function () { var x = PRESETS[+this.value]; if (!x) return; Object.keys(TUNE).forEach(function (k) { P[k] = k in x[2] ? x[2][k] : TUNE[k][4]; }); tuned(); };
  $("tunereset").onclick = function () { $("preset").value = 0; $("preset").onchange(); };
  $("tunecopy").onclick = function () {   // the clipboard needs https or localhost, so the text is always shown too
    var o = $("tuneout"); o.value = JSON.stringify(P, null, 1); o.hidden = false; o.focus(); o.select(); var ok = false; try { ok = document.execCommand("copy"); } catch (e) {}
    this.textContent = ok ? "Copied" : "Copy the text below"; var b = this; setTimeout(function () { b.textContent = "Copy values"; }, 1800);
  };
  var tipEl = $("tip");
  function tip(ev, h) { tipEl.innerHTML = h; tipEl.hidden = false; tipEl.style.left = Math.min(ev.clientX + 14, innerWidth - tipEl.offsetWidth - 8) + "px"; tipEl.style.top = (ev.clientY + 18 + tipEl.offsetHeight > innerHeight ? ev.clientY - tipEl.offsetHeight - 10 : ev.clientY + 16) + "px"; }
  function hideTip() { tipEl.hidden = true; }
  function hover(el, f) { el.addEventListener("pointermove", function (ev) { if (ev.pointerType === "mouse") tip(ev, f()); }); el.addEventListener("pointerleave", hideTip); }
  function save() { if (!W) return; try { history.replaceState(null, "", "#" + new URLSearchParams({ world: W.d.world.name, inc: S.inc < 0 ? "run" : W.incs[S.inc].id, t: Math.round(S.t), view: S.view })); } catch (e) {} }
  function relayout() { if (!W) return; build(); chrome(); settle(); draw(0); tick(); }

  $("worlds").onclick = function (ev) { var b = ev.target.closest("button"); if (b) load(b.dataset.w); };
  $("views").onclick = function (ev) { var b = ev.target.closest("button"); if (b && W) setView(b.dataset.v); };
  $("lens").onclick = function (ev) { var b = ev.target.closest("button"); if (b && W) setLens(+b.dataset.l); };
  $("incs").onclick = function (ev) { var b = ev.target.closest("button"); if (b) choose(+b.dataset.i, +b.dataset.i >= 0 || !!map() && S.playing); };
  $("play").onclick = function () { if (W) setPlaying(!S.playing); }; $("prev").onclick = function () { if (W) step(-1); }; $("next").onclick = function () { if (W) step(1); };
  $("seek").oninput = function () { moveTo(+this.value); setPlaying(false); };
  $("speed").onchange = function () { S.rate[S.inc < 0 ? "run" : "inc"] = +this.value || 0; };
  $("help").onclick = function () {
    var d = W && W.d.world; $("about").innerHTML = "<h2 id=abt>How to read this</h2><p>This replays failures in an invented company. Its customers send requests in on one side. Systems they depend on pass work along, out to suppliers at the far end. When one breaks, you see what fails and who loses.</p><p><strong>What really happened</strong> is the truth, which a real company never has in full. <strong class=v>What the records say</strong> is what the company itself has on file: its map of which systems need which, what it thinks each failure costs, and its incident log. Like real paperwork, some of it is missing or wrong. The “map says” figures follow the company's own map literally; they are not a blast-radius estimate.</p><p>Moving dots are samples to show the flow. Every number comes from the run.</p><dl><dt><kbd>space</kbd></dt><dd>play or pause</dd><dt><kbd>←</kbd> <kbd>→</kbd></dt><dd>one minute; with shift, ten</dd><dt><kbd>N</kbd> <kbd>P</kbd></dt><dd>next or previous incident</dd><dt><kbd>T</kbd> <kbd>B</kbd></dt><dd>what really happened, what the records say</dd><dt><kbd>1</kbd> <kbd>2</kbd></dt><dd>traffic, ironbow</dd><dt><kbd>U</kbd></dt><dd>tune the picture</dd><dt><kbd>esc</kbd></dt><dd>clear the selection</dd></dl>" + (d ? "<p class=muted>Computed by supaverse " + esc(d.version) + ", world " + esc(d.name) + ", seed " + d.seed + ". A replay, not a live feed.</p>" : "") + "<button class=close>Close</button>";
    $("about").querySelector(".close").onclick = function () { $("about").close(); }; $("about").showModal();
  };
  document.addEventListener("keydown", function (e) {
    var g = e.target.tagName; if (!W || $("about").open || g === "SELECT" || e.ctrlKey || e.metaKey || e.altKey) return; var k = e.key.toLowerCase();
    if (tuneEl.contains(e.target)) { if (k === "escape") $("tuneclose").onclick(); if (k === "escape" || k !== "u" || g === "TEXTAREA") return; }
    if (k === " ") { if (g === "BUTTON" || e.target.type === "checkbox") return; e.preventDefault(); setPlaying(!S.playing); }
    else if (k === "arrowleft" || k === "arrowright") { e.preventDefault(); var r = range(); moveTo(Math.max(r[0], Math.min(r[1], S.t + (k === "arrowleft" ? -1 : 1) * (e.shiftKey ? 10 : 1)))); setPlaying(false); }
    else if (k === "n") step(1); else if (k === "p") step(-1); else if (k === "t") setView("truth"); else if (k === "b") setView("belief"); else if (k === "1") setLens(0); else if (k === "2") setLens(1); else if (k === "u") openTune(tuneEl.hidden); else if (k === "escape") select(null);
  });
  var rz, lastW = 0, lastH = 0;
  new ResizeObserver(function () { var b = $("map"); if (!W || (b.clientWidth === lastW && (M.tall || b.clientHeight === lastH))) return; lastW = b.clientWidth; lastH = b.clientHeight; clearTimeout(rz); rz = setTimeout(relayout, 60); }).observe($("map"));

  var prev = 0, slow = 0;
  function frame(now) {
    var dt = Math.min(.05, (now - (prev || now)) / 1000); prev = now;
    if (W && S.playing && !dragging) {
      // the whole run slows down inside an incident, or a half-hour outage would pass in half a second
      // the minutes either side of an incident pass faster than the incident does
      var rate = S.inc < 0 ? active(S.t) ? Math.min(pace(active(S.t)), S.rate.run) : S.rate.run : active(S.t) ? pace() : Math.max(3, pace()), r = range(), m = map();
      if (m && !(S.inc >= 0 && S.rate.inc)) rate = m.rate(S.t, W.d.world.name, rate);
      var to = S.t + dt * rate;
      W.incs.forEach(function (i) { if (i.s > S.t && i.s < to) to = i.s; }); // or a short one could pass between two frames
      if (m) to = m.next(S.t, to);
      S.t = to;
      if (!m && S.inc < 0 && $("skip").checked && !active(S.t)) {
        var next = W.incs.filter(function (i) { return i.s > S.t; })[0], was = W.incs.filter(function (i) { return i.e <= S.t; }).pop();
        if (next && next.s - 25 > S.t && (!was || S.t > was.e + 25)) S.t = next.s - 25;
      }
      if (S.t >= r[1]) { S.t = r[1]; setPlaying(false); tick(); } else tell();
      var inc = active(S.t); owed += dt * P.dots / 240 * (8 + 30 * W.hour[Math.floor(S.t / 60)] / W.maxHour);
      while (owed > 1) { owed--; if (particles.length < P.dots) spawn(inc); }
      move(dt); sparks.forEach(function (s) { s.age += dt; }); sparks = sparks.filter(function (s) { return s.age < .5; });
      if (S.lens) heat(dt, inc); draw(dt); slow += dt; if (slow > .1) { slow = 0; tick(); }
    }
    requestAnimationFrame(frame);
  }

  var asked = 0, shown = 0;   // a slow world must not replace one chosen after it
  function load(id, want) {
    var mine = ++asked, go = function (d) {
      shown = mine;
      $("prev").disabled = $("next").disabled = !d.incidents.length;
      W = derive(d); S.sel = null; sideKey = ""; S.playing = false; $("play").textContent = "▶"; $("play").setAttribute("aria-label", "Play"); S.inc = -1; S.t = 0; build(); lastW = $("map").clientWidth; lastH = $("map").clientHeight;
      if (want && want.inc) S.view = want.view === "belief" ? "belief" : "truth";
      if (want && want.inc && want.t === undefined) { // a link to an incident, from the map: play it from the start
        var n = W.incs.findIndex(function (i) { return i.id === want.inc; }); if (n >= 0) return choose(n, true);
      } else if (want && want.inc) {
        S.inc = W.incs.findIndex(function (i) { return i.id === want.inc; }); setRange(); chrome(); var r = range(); return moveTo(Math.max(r[0], Math.min(r[1], +want.t || 0)));
      }
      // open on the first incident a soft dependency causes: the case where their map and the truth differ most
      if (!W.incs.length) return choose(-1, false);
      choose(Math.max(0, W.incs.findIndex(function (i) { return i.x.Mechanism === "partial"; })), true);
    };
    if (cache[id]) return go(cache[id]);
    get("data/" + id + ".json").then(function (d) { cache[id] = d; if (mine === asked) go(d); }).catch(function (e) { if (mine === asked) fail(e); });
  }
  function get(u) { return fetch(u).then(function (r) { if (!r.ok) throw new Error(u + ": HTTP " + r.status); return r.json(); }); }
  function fail(e) { $("caption").innerHTML = "<div class=err>Could not load the world: " + esc(e.message) + "</div>"; }
  get("data/index.json").then(function (l) {
    worlds = l; $("worlds").innerHTML = l.map(function (w) { return "<button data-w='" + esc(w.name) + "'>" + esc(w.title) + "</button>"; }).join("");
    var first = l.some(function (w) { return w.name === "toy-gateway"; }) ? "toy-gateway" : l[0].name;
    function follow() {
      var want = Object.fromEntries(new URLSearchParams(location.hash.slice(1))), ok = l.some(function (w) { return w.name === want.world; });
      load(ok ? want.world : first, ok ? want : null);
    }
    follow(); addEventListener("hashchange", follow);
  }).catch(fail);
  window.replay = { // for the map beside it
    // "Open full page": what is on screen now, or what was asked for if that is still loading
    here: function () { if (W && shown === asked) save(); return location.href; },
    on: function () { return S.playing; },
    play: function (on) { if (W) setPlaying(on); },
    joined: function (on) { if (!W) return; setRange(); if (on && !S.playing) setPlaying(true); else tell(); },
    // false when this world's run has ended by then
    seek: function (t) {
      if (!W) return true; if (t > W.end) return false; var r = range();
      if (S.inc >= 0 && (t < r[0] || t > r[1])) { var a = active(t); S.inc = a ? W.incs.indexOf(a) : -1; S.sel = null; S.t = t; setRange(); chrome(); }
      moveTo(t); return true;
    }
  };
  // beside the map: the map has its own title and links, and says when it is shut
  if (self !== top) { document.documentElement.classList.add("beside"); addEventListener("message", function (e) { if (e.origin === location.origin && e.data === "pause" && W) setPlaying(false); }); }
  requestAnimationFrame(frame);
})();
