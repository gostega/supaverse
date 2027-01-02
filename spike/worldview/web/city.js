"use strict";
(function () {
  var $ = function (i) { return document.getElementById(i); };
  var esc = function (s) { return String(s).replace(/[&<>"']/g, function (c) { return "&#" + c.charCodeAt(0) + ";"; }); };
  var still = matchMedia("(prefers-reduced-motion: reduce)").matches, small = matchMedia("(max-width: 700px)"), wide = matchMedia("(min-width: 1200px)");
  var cv = $("map"), g = cv.getContext("2d");
  var GROUP = { provider: ["Infrastructure", "#1c4565"], online: ["Online", "#2f86dd"], food: ["Food", "#f0a030"], home: ["Home and garden", "#35a86b"], wear: ["Clothes", "#dc5f92"], leisure: ["Leisure", "#8069db"], health: ["Health", "#e4574c"], work: ["Offices and trades", "#7c95a5"] };
  var DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
  var D, by = {}, T = [], things = [], cars = [], sel = null, hover = null, related = {}, filter = "", query = "";
  var S = { t: 7, play: !still, speed: .25, cars: true, pay: true, goods: true, clock: 0, slow: true };
  var cam = { x: 0, y: 0, k: 6 }, goal = null, vw = 0, vh = 0, dpr = 1;

  /* ---------- helpers ---------- */
  function rnd(n) { var x = Math.sin(n * 127.1 + 311.7) * 43758.5453; return x - Math.floor(x); }
  function clamp(v, a, b) { return Math.max(a, Math.min(b, v)); }
  function mod(a, n) { return ((a % n) + n) % n; }
  function X(x, y) { return (x - y - cam.x) * cam.k + vw / 2; }
  function Y(x, y, z) { return ((x + y) / 2 - (z || 0) - cam.y) * cam.k + vh / 2; }
  function light(off) { var h = mod(S.t + off, 24), s = function (a, b) { var v = clamp((h - a) / (b - a), 0, 1); return v * v * (3 - 2 * v); }; return s(5.3, 7.5) * (1 - s(17.3, 19.6)); }
  var memo = new Map();
  // a base colour, a face factor and the town's light, as one CSS colour
  function tone(hex, f, l) {
    var key = hex + f + "|" + Math.round(l * 20), v = memo.get(key);
    if (v) return v;
    var n = parseInt(hex.slice(1), 16), q = Math.round(l * 20) / 20, dusk = 4 * q * (1 - q);
    var mix = function (c, night, warm) { return Math.round(clamp(c * f * (night + (1 - night) * q) * (1 + warm * dusk), 0, 255)); };
    v = "rgb(" + mix(n >> 16, .4, .1) + "," + mix(n >> 8 & 255, .47, -.03) + "," + mix(n & 255, .74, -.13) + ")";
    if (memo.size > 6000) memo.clear();
    memo.set(key, v); return v;
  }
  function poly(pts, fill) { g.beginPath(); for (var i = 0; i < pts.length; i += 2) i ? g.lineTo(pts[i], pts[i + 1]) : g.moveTo(pts[0], pts[1]); g.closePath(); if (fill) { g.fillStyle = fill; g.fill(); } }
  function flat(x, y, w, d, fill, z) { poly([X(x, y), Y(x, y, z), X(x + w, y), Y(x + w, y, z), X(x + w, y + d), Y(x + w, y + d, z), X(x, y + d), Y(x, y + d, z)], fill); }
  function box(x, y, w, d, z, h, wall, roof, l) {
    var x2 = x + w, y2 = y + d, a = X(x, y2), b = X(x2, y2), c = X(x2, y), ya = Y(x, y2, z), yb = Y(x2, y2, z), yc = Y(x2, y, z), H = h * cam.k;
    poly([a, ya, b, yb, b, yb - H, a, ya - H], tone(wall, .93, l));
    poly([b, yb, c, yc, c, yc - H, b, yb - H], tone(wall, .74, l));
    flat(x, y, w, d, tone(roof, 1, l), z + h);
  }
  // rows of windows on the two faces we can see; lit at night while someone is in
  function windows(x, y, w, d, z, h, l, busy, seed, tall) {
    var cell = tall ? .8 : .9, rows = Math.max(1, Math.floor((h - .3) / cell)), lit = [], dark = [];
    if (cam.k * cell < (l < .55 ? 2.6 : 4.5)) return;
    for (var s = 0; s < 2; s++) {
      var len = s ? d : w, n = Math.max(1, Math.round(len / cell)), step = len / n;
      for (var r = 0; r < rows; r++) for (var i = 0; i < n; i++) {
        var o = (i + .24) * step, e = (i + .76) * step, zz = z + .28 + r * cell, zt = zz + cell * .52;
        var px = s ? [X(x + w, y + d - o), Y(x + w, y + d - o, zz), X(x + w, y + d - e), Y(x + w, y + d - e, zz)] : [X(x + o, y + d), Y(x + o, y + d, zz), X(x + e, y + d), Y(x + e, y + d, zz)];
        ((l < .55 && rnd(seed + r * 13 + i * 7 + s * 101 + Math.floor(S.t / 2)) < clamp(.12 + busy * .5, 0, .85)) ? lit : dark).push(px[0], px[1], px[2], px[3], (zt - zz) * cam.k);
      }
    }
    [[lit, "#ffdd86"], [dark, tone("#7fa6bd", .9, l)]].forEach(function (q) {
      var a = q[0]; if (!a.length) return; g.beginPath();
      for (var i = 0; i < a.length; i += 5) { g.moveTo(a[i], a[i + 1]); g.lineTo(a[i + 2], a[i + 3]); g.lineTo(a[i + 2], a[i + 3] - a[i + 4]); g.lineTo(a[i], a[i + 1] - a[i + 4]); g.closePath(); }
      g.fillStyle = q[1]; g.fill();
    });
  }
  function tree(x, y, s, l) {
    var k = cam.k, px = X(x, y), py = Y(x, y); if (k < 3) return;
    g.fillStyle = tone("#6b4a2e", 1, l); g.fillRect(px - k * .05, py - k * .5 * s, k * .1, k * .5 * s);
    g.fillStyle = tone("#2f8a4c", 1, l); g.beginPath(); g.ellipse(px, py - k * .85 * s, k * .42 * s, k * .5 * s, 0, 0, 7); g.fill();
    g.fillStyle = tone("#57b56a", 1, l); g.beginPath(); g.ellipse(px - k * .1 * s, py - k * 1 * s, k * .24 * s, k * .26 * s, 0, 0, 7); g.fill();
  }
  function house(x, y, w, d, l, seed) {
    var h = .85, wall = ["#f6efe2", "#e9d9c3", "#dfe8ea", "#f3dccf"][Math.floor(rnd(seed) * 4)], roof = ["#b5523d", "#8c5b45", "#54708a", "#a8443a"][Math.floor(rnd(seed + 3) * 4)];
    box(x, y, w, d, 0, h, wall, wall, l); windows(x, y, w, d, 0, h, l, .9, seed);
    var ym = y + d / 2, r = .75, e = .12;
    poly([X(x + w, y), Y(x + w, y, h), X(x + w, y + d), Y(x + w, y + d, h), X(x + w, ym), Y(x + w, ym, h + r)], tone(wall, .74, l));
    poly([X(x - e, y - e), Y(x - e, y - e, h), X(x + w + e, y - e), Y(x + w + e, y - e, h), X(x + w + e, ym), Y(x + w + e, ym, h + r), X(x - e, ym), Y(x - e, ym, h + r)], tone(roof, .72, l));
    poly([X(x - e, y + d + e), Y(x - e, y + d + e, h - .06), X(x + w + e, y + d + e), Y(x + w + e, y + d + e, h - .06), X(x + w + e, ym), Y(x + w + e, ym, h + r), X(x - e, ym), Y(x - e, ym, h + r)], tone(roof, 1, l));
  }

  /* ---------- the world ---------- */
  function busy(c) { if (!c.volume) return c.group === "provider" ? 1 : .6; return c.mean ? c.volume[Math.floor(S.t)] / c.mean : 0; }
  function shown(c) { return (!filter || c.group === filter) && (!query || c.find.indexOf(query) >= 0); }
  function building(c, l) {
    var narrow = sel ? !related[c.id] : (filter || query) && !shown(c), col = narrow ? "#a9b6bd" : GROUP[c.group][1], wall = narrow ? "#cfd6d9" : c.wall, m = c.size === 1 ? .22 : .4;
    var x = c.wx + m, y = c.wy + m, w = c.w - 2 * m, d = c.d - 2 * m, h = c.h, b = busy(c);
    if (c === sel || c === hover) flat(c.wx, c.wy, c.w, c.d, c === sel ? "#ffc53d" : "#ffffff88");
    if (c.size === 3) {
      box(x, y, w, d, 0, 1.3, wall, "#dbe3e6", l); windows(x, y, w, d, 0, 1.3, l, b, c.n);
      var i = c.group === "provider" ? 1.1 : 1 + rnd(c.n) * .6; 
      if (c.group === "provider") {
        box(x + i, y + i, w - 2 * i, d - 2 * i, 1.3, h * .72, col, col, l); windows(x + i, y + i, w - 2 * i, d - 2 * i, 1.3, h * .72, l, 1, c.n, 1);
        i += .6; box(x + i, y + i, w - 2 * i, d - 2 * i, 1.3 + h * .72, h * .28, col, "#ffc53d", l); windows(x + i, y + i, w - 2 * i, d - 2 * i, 1.3 + h * .72, h * .28, l, 1, c.n + 9, 1);
      } else if (c.group === "online") {
        box(x + .5, y + .4, w * .42, d * .5, 1.3, h * .7, "#e7eef2", col, l); windows(x + .5, y + .4, w * .42, d * .5, 1.3, h * .7, l, b, c.n, 1);
        box(x + w * .52, y + d * .36, w * .4, d * .5, 1.3, h, "#d4e6f6", col, l); windows(x + w * .52, y + d * .36, w * .4, d * .5, 1.3, h, l, b, c.n + 5, 1);
      } else {
        box(x + i, y + i, w - 2 * i, d - 2 * i, 1.3, h * .8, wall, col, l); windows(x + i, y + i, w - 2 * i, d - 2 * i, 1.3, h * .8, l, b, c.n, 1);
        box(x + i + .8, y + i + .8, 1.1, .9, 1.3 + h * .8, .6, "#b9c6cc", "#cfd9dd", l);
      }
    } else {
      box(x, y, w, d, 0, h, wall, col, l); windows(x, y, w, d, .05, h, l, b, c.n);
      if (c.size === 2) { flat(x + .3, y + .3, w - .6, d - .6, tone(wall, .96, l), h); box(x + .55, y + .5, .8, .7, h, .4, "#b9c6cc", "#cfd9dd", l); }
      // awning over the front window
      var a = .36, z = .95, n = Math.max(4, Math.round(w / .32));
      if (cam.k > 7) for (var q = 0; q < n; q++) { var p = x + w * q / n, e = x + w * (q + 1) / n; poly([X(p, y + d), Y(p, y + d, z), X(e, y + d), Y(e, y + d, z), X(e, y + d + a), Y(e, y + d + a, z - .25), X(p, y + d + a), Y(p, y + d + a, z - .25)], tone(q % 2 ? "#ffffff" : col, 1, Math.max(l, b > .5 ? .5 : 0))); }
    }
    if (c.party === "clinic" && cam.k > 4) { g.fillStyle = "#e4574c"; var cx = X(x + w / 2, y + d / 2), cy = Y(x + w / 2, y + d / 2, h), u = cam.k * .22; g.fillRect(cx - u * 2.4, cy - u * .7, u * 4.8, u * 1.4); g.fillRect(cx - u * .9, cy - u * 1.9, u * 1.8, u * 3.8); }
  }
  /* ---------- globe (Mollweide, the same sums as onGlobe in city.go) ---------- */
  var GW, C0, DEC = -4.8 * Math.PI / 180, RAD = Math.PI / 180, LAND = [], land, coast, zones = {}, shade = document.createElement("canvas"), sx0, sun = [], CSSV = {}, base = document.createElement("canvas"), baseKey = "", nightAt = -9;
  function rel(lon) { return mod(lon - C0 + 180, 360) - 180; }
  function moll(lat, dl) { var p = lat * RAD, a = p; if (Math.abs(lat) > 89.9) a = Math.sign(lat) * Math.PI / 2; else for (var i = 0; i < 9; i++) a -= (2 * a + Math.sin(2 * a) - Math.PI * Math.sin(p)) / (2 + 2 * Math.cos(2 * a)); return [GW / 2 * dl / 180 * Math.cos(a), -GW / 4 * Math.sin(a)]; }
  function meridian(path, dl, back) { for (var i = -90; i <= 90; i += 5) { var q = moll(back ? -i : i, dl); i === -90 && !back ? path.moveTo(q[0], q[1]) : path.lineTo(q[0], q[1]); } }
  function globe() {
    land = new Path2D(); coast = new Path2D();
    LAND.forEach(function (ring) {
      // Antarctica is stored by distance from the middle of the map; the rest by longitude
      var was = null, pole = ring.some(function (p) { return p[1] === -90; }), cut = function (p) { return Math.abs(p[0]) === 180; };
      ring.forEach(function (p, i) {
        var dl = pole ? p[0] : rel(p[0]); if (!pole && was !== null && Math.abs(dl - was) > 180) dl = was < 0 ? -180 : 180; if (!pole) was = dl;
        var q = moll(p[1], dl); i ? land.lineTo(q[0], q[1]) : land.moveTo(q[0], q[1]);
        // no coast where the data is only cut, at 180 degrees and under the pole
        i && !(cut(p) && cut(ring[i - 1])) ? coast.lineTo(q[0], q[1]) : coast.moveTo(q[0], q[1]);
      });
      land.closePath();
    });
    T.forEach(function (t) { var z = new Path2D(), m = rel(t.utc * 15); meridian(z, m - 7.5); meridian(z, m + 7.5, true); z.closePath(); zones[t.utc] = z; });
    var w = shade.width = 300, h = shade.height = 150; sx0 = shade.getContext("2d");
    for (var y = 0; y < h; y++) for (var x = 0; x < w; x++) {
      var sn = clamp((y + .5 - h / 2) / (h / 2), -.999, .999), a = Math.asin(-sn), cl = Math.cos(a), dl = (x + .5 - w / 2) / (w / 2) * 180 / Math.max(.02, cl), la = Math.asin(clamp((2 * a + Math.sin(2 * a)) / Math.PI, -1, 1));
      sun.push(Math.sin(la) * Math.sin(DEC), Math.cos(la) * Math.cos(DEC), (dl + C0) * RAD);
    }
  }
  // the sun is overhead where it is noon; everything more than a few degrees past sunset is dark
  function night() {
    var w = shade.width, n = w * shade.height, im = sx0.createImageData(w, shade.height), noon = (12 - mod(S.t, 24)) * 15 * RAD;
    for (var i = 0; i < n; i++) { var alt = sun[i * 3] + sun[i * 3 + 1] * Math.cos(sun[i * 3 + 2] - noon), v = clamp((.05 - alt) / .2, 0, 1); im.data[i * 4] = 6; im.data[i * 4 + 1] = 14; im.data[i * 4 + 2] = 38; im.data[i * 4 + 3] = 165 * v * v * (3 - 2 * v); }
    sx0.putImageData(im, 0, 0);
  }
  function drawGlobe() {
    var k = cam.k, A = GW / 2, B = GW / 4, key = [cam.x, cam.y, k, vw, vh, dpr].join(); if (Math.abs(S.t - nightAt) > .04) { nightAt = S.t; night(); }
    // the land and lines only change when the camera does
    if (key !== baseKey) { baseKey = key; base.width = cv.width; base.height = cv.height; var real = g; g = base.getContext("2d"); g.scale(dpr, dpr); g.save(); g.translate(vw / 2 - cam.x * k, vh / 2 - cam.y * k); g.scale(k, k);
    g.beginPath(); g.ellipse(0, 0, A, B, 0, 0, 7); g.fillStyle = "#4d8fb3"; g.fill(); g.save(); g.clip();
    g.fillStyle = "#b5c99a"; g.fill(land, "evenodd"); g.strokeStyle = "#4f6b4a"; g.lineWidth = 1 / k; g.stroke(coast);
    T.forEach(function (t) { g.fillStyle = "#fff3b82e"; g.fill(zones[t.utc]); });
    g.strokeStyle = "#ffffff55"; g.lineWidth = 1 / k; g.beginPath(); for (var z = -11.5; z < 12; z++) meridian(g, rel(z * 15)); g.stroke();
    g.setLineDash([3 / k, 4 / k]); g.strokeStyle = "#ffffff3a"; g.beginPath(); g.moveTo(-A, 0); g.lineTo(A, 0); g.stroke(); g.setLineDash([]); g.restore(); g.restore(); g = real; }
    g.drawImage(base, 0, 0, vw, vh); g.save(); g.translate(vw / 2 - cam.x * k, vh / 2 - cam.y * k); g.scale(k, k); g.save(); g.beginPath(); g.ellipse(0, 0, A, B, 0, 0, 7); g.clip();
    g.imageSmoothingEnabled = true; g.drawImage(shade, -A, -B, GW, GW / 2); g.restore();
    g.beginPath(); g.ellipse(0, 0, A, B, 0, 0, 7); g.strokeStyle = CSSV.ink; g.globalAlpha = .55; g.lineWidth = 1.5 / k; g.stroke(); g.globalAlpha = 1; g.restore();
    // zone names where each band meets the equator-side rim, above and below the globe
    g.textAlign = "center"; g.textBaseline = "middle";
    for (var u = -11; u <= 12; u++) {
      var ours = T.some(function (t) { return t.utc === u; }), dl = rel(u * 15), q = moll(dl < -120 || dl > 120 ? 30 : -62, dl), x = X0(q[0]), y = Y0(q[1]);
      if (!ours && k * GW < 900 && (u % 3 || T.some(function (t) { return Math.abs(t.utc - u) < 2; }))) continue;
      var tx = (u < 0 ? "−" : "+") + Math.abs(u); if (ours && k * GW > 1500) tx = "UTC" + tx; g.font = (ours ? "700 13px " : "500 12px ") + CSSV.sans; var w = g.measureText(tx).width + 8;
      g.fillStyle = ours ? "#fff3b8" : "#0b2c4088"; g.beginPath(); g.roundRect(x - w / 2, y - 9, w, 18, 3); g.fill(); g.fillStyle = ours ? "#3a3206" : "#fff"; g.fillText(tx, x, y + .5);
    }
    var s = moll(-4.8, rel((12 - mod(S.t, 24)) * 15)); g.fillStyle = "#ffd84a"; g.strokeStyle = "#fff8d8"; g.lineWidth = 2; g.beginPath(); g.arc(X0(s[0]), Y0(s[1]), 8, 0, 7); g.fill(); g.stroke();
  }
  function X0(u) { return (u - cam.x) * cam.k + vw / 2; }
  function Y0(v) { return (v - cam.y) * cam.k + vh / 2; }
  function zone(off) { return "UTC" + (off < 0 ? "−" : "+") + Math.abs(off); }

  function prepare() {
    var pitch = D.block + D.road;
    D.towns.forEach(function (t, i) { t.i = i; t.e = t.n * pitch + D.road; t.ox = t.x - t.e / 2; t.oy = t.y - t.e / 2; t.homes = []; t.cos = []; t.things = []; T.push(t); });
    D.companies.forEach(function (c, i) {
      var t = T[c.town]; c.n = i * 17 + 3; c.wx = t.ox + c.x; c.wy = t.oy + c.y; c.t = t; by[c.id] = c; t.cos.push(c); c.buyers = []; c.customers = [];
      c.wall = ["#fbf3e6", "#f1e3d0", "#eef2f3", "#f7e6de", "#e6edf0"][Math.floor(rnd(c.n) * 5)];
      c.mean = c.volume ? c.volume.reduce(function (a, b) { return a + b; }, 0) / c.volume.length : 0;
      c.h = c.size === 3 ? (c.group === "provider" ? (c.sells.length && c.systems.length > 1 ? 11 : 7.5) : 4.5 + 3.4 * clamp(Math.log10(c.mean) - 4.6, 0, 2.2)) : c.size === 2 ? 2 + rnd(c.n + 1) * 1.7 : 1.35 + rnd(c.n + 1) * 1.1;
      if (c.party === "clinic") c.h = 2.2;
      c.top = c.size === 3 ? c.h + 1.3 : c.h;
      c.find = [c.name, c.trade, c.address, c.owner || "", c.sells.map(function (s) { return s.n; }).join(" ")].join(" ").toLowerCase();
      t.things.push({ k: key(c.wx - t.ox, c.wy - t.oy), c: c });
    });
    D.companies.forEach(function (c) { (c.buys || []).forEach(function (b) { by[b.to].buyers.push({ to: c.id, for: b.for }); }); if (c.provider) by[c.provider].customers.push(c); });
    function key(x, y) { return (Math.floor(x / pitch) + Math.floor(y / pitch)) * 1000 + x + y; }
    T.forEach(function (t) {
      t.blocks.forEach(function (b) {
        var bx = b.c * pitch + D.road, by0 = b.r * pitch + D.road, seed = t.i * 977 + b.c * 31 + b.r * 7;
        var add = function (x, y, o) { o.x = t.ox + x; o.y = t.oy + y; o.k = key(x, y); t.things.push(o); };
        if (b.k === "park") for (var i = 0; i < 16; i++) { var px = .5 + rnd(seed + i) * 5, py = .5 + rnd(seed + i + 50) * 5; if (Math.hypot(px - 3.2, py - 3) > 1.7) add(bx + px, by0 + py, { tree: .8 + rnd(seed + i + 9) * .6 }); }
        var lots = b.k === "homes" ? [0, 1, 2, 3, 4, 5] : (b.free || []).map(function (f) { return f >= 10 ? [0, 2, 3, 5][f - 10] : f; });
        lots.forEach(function (f) {
          var x = bx + (f % 3) * 2, y = by0 + Math.floor(f / 3) * 3;
          add(x + .3, y + .6, { house: seed + f * 5, w: 1.25, d: 1.5 }); add(x + 1.75, y + 2.4, { tree: .75 });
          t.homes.push({ x: x + 1, row: f < 3 ? b.r : b.r + 1 });
        });
      });
      t.things.sort(function (a, b) { return a.k - b.k; });
    });
    T.slice().sort(function (a, b) { return a.x + a.y - b.x - b.y; }).forEach(function (t) { things.push(t); });
    var pairs = {};
    D.companies.forEach(function (c) { (c.buys || []).forEach(function (b) { var a = by[b.to].town; if (a !== c.town) { var k = a + ">" + c.town; pairs[k] = (pairs[k] || 0) + 1; } }); });
    D.boats = Object.keys(pairs).map(function (k, i) { var p = k.split(">"); return { a: T[p[0]], b: T[p[1]], n: clamp(Math.ceil(pairs[k] / 7), 1, 3), i: i }; });
  }
  function ground(t, l) {
    var ring = function (e, z, fill) {
      var a = t.ox - e, b = t.oy - e, c = t.ox + t.e + e, d = t.oy + t.e + e, r = 4.5, p = [];
      [[c - r, d - r, 0], [a + r, d - r, 1], [a + r, b + r, 2], [c - r, b + r, 3]].forEach(function (q) { for (var i = 0; i <= 6; i++) { var h = (q[2] + i / 6) * Math.PI / 2, x = q[0] + Math.cos(h) * r, y = q[1] + Math.sin(h) * r; p.push(X(x, y), Y(x, y, z)); } });
      poly(p, fill);
    };
    ring(4.6, -.9, "#3b98b066"); ring(3.4, -.9, "#57b3c266"); ring(2.6, -.7, tone("#b98f5a", 1, l)); ring(2.6, 0, tone("#f0d9a2", 1, l)); ring(1.5, 0, tone("#7cc26c", 1, l));
    flat(t.ox, t.oy, t.e, t.e, tone("#5d6a73", 1, l));
    var p = D.block + D.road, k = cam.k;
    if (k > 6) {
      g.strokeStyle = tone("#f3e9b8", 1, l); g.lineWidth = Math.max(1, k * .07); g.setLineDash([k * .5, k * .5]); g.beginPath();
      for (var i = 0; i <= t.n; i++) { var m = i * p + D.road / 2; g.moveTo(X(t.ox, t.oy + m), Y(t.ox, t.oy + m)); g.lineTo(X(t.ox + t.e, t.oy + m), Y(t.ox + t.e, t.oy + m)); g.moveTo(X(t.ox + m, t.oy), Y(t.ox + m, t.oy)); g.lineTo(X(t.ox + m, t.oy + t.e), Y(t.ox + m, t.oy + t.e)); }
      g.stroke(); g.setLineDash([]);
    }
    t.blocks.forEach(function (b) {
      var x = t.ox + b.c * p + D.road, y = t.oy + b.r * p + D.road;
      flat(x - .12, y - .12, D.block + .24, D.block + .24, tone("#d9dedf", 1, l)); 
      if (b.k !== "shops") flat(x + .08, y + .08, D.block - .16, D.block - .16, tone(b.k === "park" ? "#62b65c" : "#8fca7c", 1, l));
      if (b.k === "park") { g.fillStyle = tone("#4aa9c9", 1, l); g.beginPath(); g.ellipse(X(x + 3.2, y + 3), Y(x + 3.2, y + 3), k * 2, k, 0, 0, 7); g.fill(); }
    });
    if (k > 15) {
      g.fillStyle = tone("#ffffff", 1, Math.max(l, .6)); g.textBaseline = "middle"; g.textAlign = "center"; g.font = "600 10px Barlow, sans-serif"; var s = k * .062;
      t.streets.forEach(function (n, i) { for (var b = 0; b < t.n; b++) { var wx = t.ox + b * p + D.road + 3, wy = t.oy + i * p + D.road * .5; g.save(); g.translate(X(wx, wy), Y(wx, wy)); g.transform(s, s / 2, -s, s / 2, 0, 0); var tw = g.measureText(n).width + 6, ink = g.fillStyle; g.fillStyle = tone("#5d6a73", 1, l); g.fillRect(-tw / 2, -6, tw, 12); g.fillStyle = ink; g.fillText(n, 0, .4); g.restore(); } });
    }
  }

  /* ---------- things that move ---------- */
  function spawn(t) {
    if (!t.homes.length) return;
    var sum = 0, w = t.cos.map(function (c) { var v = c.size === 3 && c.group === "online" ? .2 : Math.max(0, busy(c)) * c.size; sum += v; return v; }), x = Math.random() * sum, c = t.cos[0];
    for (var i = 0; i < w.length; i++) if ((x -= w[i]) < 0) { c = t.cos[i]; break; }
    var h = t.homes[Math.floor(Math.random() * t.homes.length)], p = D.block + D.road, road = function (r) { return r * p + D.road / 2; };
    var v = Math.floor(clamp((h.x + c.x) / 2 / p + Math.random(), 0, t.n)), pts = [[h.x, road(h.row)], [road(v), road(h.row)], [road(v), road(c.front)], [c.x + c.w / 2, road(c.front)]], back = Math.random() < .5;
    if (back) pts.reverse();
    cars.push({ t: t, p: pts, i: 0, s: 0, v: 3.2 + Math.random() * 1.6, c: ["#e5533d", "#f6f6f2", "#2e7bc4", "#f2b632", "#3b4a54", "#5aa469"][Math.floor(Math.random() * 6)], van: false });
  }
  function traffic(dt) {
    T.forEach(function (t) {
      var act = 0; t.cos.forEach(function (c) { if (c.size < 3) act += Math.max(0, busy(c)) * c.size; else act += .5; });
      var want = S.cars ? Math.round(clamp(act * .7, 1, 60)) : 0, have = cars.filter(function (c) { return c.t === t; }).length;
      if (have < want && Math.random() < dt * 14) spawn(t);
    });
    cars = cars.filter(function (c) {
      if (!S.cars) return false;
      c.s += c.v * dt;
      for (;;) { var a = c.p[c.i], b = c.p[c.i + 1]; if (!b) return false; var len = Math.abs(a[0] - b[0]) + Math.abs(a[1] - b[1]); if (c.s < len) return true; c.s -= len; c.i++; }
    });
  }
  function drawCars(t, l) {
    var k = cam.k; if (k < 2.6) return;
    cars.forEach(function (c) {
      if (c.t !== t) return;
      var a = c.p[c.i], b = c.p[c.i + 1]; if (!b) return;
      var dx = Math.sign(b[0] - a[0]), dy = Math.sign(b[1] - a[1]), x = t.ox + a[0] + dx * c.s - dy * .3, y = t.oy + a[1] + dy * c.s + dx * .3, L = .62, W = .3;
      var w = dx ? L : W, d = dx ? W : L; x -= w / 2; y -= d / 2;
      box(x, y, w, d, .05, .2, c.c, c.c, Math.max(l, .25)); if (k > 9) box(x + w * .22, y + d * .22, w * .56, d * .56, .25, .15, "#cfe3ee", c.c, Math.max(l, .25));
      if (l < .5) { g.fillStyle = "#fff2b0"; g.fillRect(X(x + w / 2 + dx * .36, y + d / 2 + dy * .36) - 1, Y(x + w / 2 + dx * .36, y + d / 2 + dy * .36, .15) - 1, Math.max(2, k * .12), Math.max(2, k * .12)); }
    });
  }
  function boats() {
    if (!S.goods) return;
    D.boats.forEach(function (r) {
      for (var j = 0; j < r.n; j++) {
        var p = mod(S.clock * .022 + j / r.n + rnd(r.i), 1), x = r.a.x + (r.b.x - r.a.x) * p + r.i % 3, y = r.a.y + (r.b.y - r.a.y) * p - r.i % 3, k = cam.k;
        var px = X(x, y), lift = Math.sin(p * Math.PI) * 22, py = Y(x, y, lift), nx = X(r.b.x, r.b.y) - X(r.a.x, r.a.y), ny = Y(r.b.x, r.b.y) - Y(r.a.x, r.a.y), u = clamp(k * 1.1, 4, 9);
        g.fillStyle = "#0003"; g.beginPath(); g.ellipse(px, Y(x, y), u * .9, u * .4, 0, 0, 7); g.fill();
        g.save(); g.translate(px, py); g.rotate(Math.atan2(ny, nx)); g.fillStyle = "#fff"; g.strokeStyle = "#23323c"; g.lineWidth = .8; g.beginPath(); [[1.3, 0], [.3, .2], [-.4, 1.1], [-.7, 1.1], [-.3, .2], [-1, .2], [-1.3, .55], [-1.3, -.55], [-1, -.2], [-.3, -.2], [-.7, -1.1], [-.4, -1.1], [.3, -.2]].forEach(function (q, i) { i ? g.lineTo(q[0] * u, q[1] * u) : g.moveTo(q[0] * u, q[1] * u); }); g.closePath(); g.fill(); g.stroke(); g.restore();
      }
    });
  }
  function curve(a, b, lift) {
    var ax = X(a.wx + a.w / 2, a.wy + a.d / 2), ay = Y(a.wx + a.w / 2, a.wy + a.d / 2, a.top), bx = X(b.wx + b.w / 2, b.wy + b.d / 2), cy = Y(b.wx + b.w / 2, b.wy + b.d / 2, b.top), d = Math.hypot(ax - bx, ay - cy);
    return [ax, ay, (ax + bx) / 2, Math.min(ay, cy) - d * lift - cam.k, bx, cy];
  }
  function at(q, p) { var r = 1 - p; return [r * r * q[0] + 2 * r * p * q[2] + p * p * q[4], r * r * q[1] + 2 * r * p * q[3] + p * p * q[5]]; }
  function stroke(q, col, w, a) { g.globalAlpha = a; g.strokeStyle = col; g.lineWidth = w; g.beginPath(); g.moveTo(q[0], q[1]); g.quadraticCurveTo(q[2], q[3], q[4], q[5]); g.stroke(); g.globalAlpha = 1; }
  function now(c) { return D.incidents.filter(function (i) { return i.hits === c && S.t >= i.start && S.t < i.end; }); }
  function flows() {
    var r = clamp(cam.k * .17, 1.4, 4.5), fail = {};
    D.incidents.forEach(function (i) { if (S.t >= i.start && S.t < i.end) fail[i.hits] = Math.max(fail[i.hits] || 0, i.fails); });
    var run = function (a, b, col, n, seed, f, strong, sq, lift) {
      var q = curve(a, b, lift); if (Math.max(q[0], q[4]) < 0 || Math.min(q[0], q[4]) > vw) return;
      stroke(q, col, strong ? 2.2 : 1, strong ? .9 : .2);
      for (var i = 0; i < n; i++) {
        var raw = S.clock * .17 + i / n + rnd(seed), p = mod(raw, 1), bad = f && rnd(seed + i * 3 + Math.floor(raw) * 11) < f; if (bad && p > .8) continue;
        var s = at(q, p), z = r * (strong ? 1.25 : 1); g.fillStyle = bad && p > .45 ? "#ff3b2b" : col; if (sq) g.fillRect(s[0] - z, s[1] - z, z * 2, z * 2); else { g.beginPath(); g.arc(s[0], s[1], z, 0, 7); g.fill(); }
      }
    };
    D.companies.forEach(function (c) {
      var mine = !sel || sel === c;
      if (c.provider && S.pay) {
        var p = by[c.provider], on = mine || sel === p; if (on && (sel || !(filter || query) || shown(c)))
          run(c, p, c.unit === "money" ? "#ffd24a" : "#7deaff", clamp(Math.round(busy(c) * c.size * .8), busy(c) > .15 ? 1 : 0, 6), c.n, fail[c.provider] || 0, sel === c, false, .22);
      }
      if (S.pay && c.depends) c.depends.forEach(function (d) { if (!sel || sel === c || sel.id === d.to) run(c, by[d.to], "#ffffff", 5, c.n + 1, 0, sel === c || sel && sel.id === d.to, false, .2); });
      if (S.goods && sel && c.buys) c.buys.forEach(function (b) { if (sel === c || sel.id === b.to) run(by[b.to], c, "#ff9838", 2, c.n + 5, 0, true, true, .12); });
    });
  }
  function trouble() {
    D.incidents.forEach(function (i) {
      if (S.t < i.start || S.t >= i.end) return;
      var c = by[i.at], x = X(c.wx + c.w / 2, c.wy + c.d / 2), y = Y(c.wx + c.w / 2, c.wy + c.d / 2, c.top), k = Math.max(cam.k, 4);
      for (var j = 0; j < 7; j++) { var p = mod(S.clock * .35 + j / 7, 1); g.globalAlpha = .6 * (1 - p); g.fillStyle = j % 2 ? "#3c3f45" : "#6a6e75"; g.beginPath(); g.arc(x + Math.sin(j * 2.1 + S.clock) * k * .4 * p + p * k, y - p * k * 3.6, k * (.3 + p * .8), 0, 7); g.fill(); }
      g.globalAlpha = 1; g.strokeStyle = "#ff3b2b"; g.lineWidth = 3; var q = mod(S.clock * .8, 1), gx = X(c.wx + c.w / 2, c.wy + c.d / 2), gy = Y(c.wx + c.w / 2, c.wy + c.d / 2); g.globalAlpha = 1 - q; g.beginPath(); g.ellipse(gx, gy, k * (3 + q * 4), k * (1.5 + q * 2), 0, 0, 7); g.stroke(); g.globalAlpha = 1;
    });
  }
  function labels() {
    var used = [], edge = mapRight(), put = function (text, x, y, o) {
      g.font = (o.b ? "600 " : "500 ") + o.s + "px " + CSSV.sans; var w = g.measureText(text).width + 14 + (o.dot ? 11 : 0), h = o.s + 8, r = [x - w / 2, y - h, w, h];
      if (o.force && x > 0 && x < edge) r[0] = clamp(r[0], 4, edge - w - 4);
      if (r[0] + w < 0 || r[0] > vw || y < 0 || r[1] > vh || !o.force && used.some(function (u) { return r[0] < u[0] + u[2] + 2 && r[0] + w + 2 > u[0] && r[1] < u[1] + u[3] + 2 && r[1] + h + 2 > u[1]; })) return;
      used.push(r); g.fillStyle = o.bg; g.beginPath(); g.roundRect(r[0], r[1], w, h, 4); g.fill(); if (o.dot) { g.fillStyle = o.dot; g.beginPath(); g.roundRect(r[0] + 6, y - h / 2 - 4, 8, 8, 2); g.fill(); }
      g.fillStyle = o.ink; g.textAlign = "left"; g.textBaseline = "middle"; g.fillText(text, r[0] + 7 + (o.dot ? 11 : 0), y - h / 2 + .5);
    };
    var top = function (c) { return [X(c.wx + c.w / 2, c.wy + c.d / 2), Y(c.wx + c.w / 2, c.wy + c.d / 2, c.top) - 5]; };
    var down = {}; D.incidents.forEach(function (i) { if (live(i)) down[i.at] = 1; });
    var order = D.companies.slice().sort(function (a, b) { var v = function (c) { return (c === sel ? 90 : c === hover ? 80 : 0) + (sel && related[c.id] ? 20 : 0) + (c.group === "provider" ? 10 : 0) + c.size; }; return v(b) - v(a); });
    order.forEach(function (c) {
      var hot = c === sel || c === hover; if (!hot && (sel ? !related[c.id] : (filter || query) && !shown(c))) return;
      if (!hot && !down[c.id] && !(sel && related[c.id] && cam.k > 4) && !((filter || query) && cam.k > 5) && c.group !== "provider" && cam.k < (c.size === 3 ? 9 : c.size === 2 ? 12 : 15)) return;
      if (c.group === "provider" && cam.k < 1.7 && !hot && !down[c.id]) return;
      var p = top(c), pr = c.group === "provider";
      put(c.name, p[0], p[1], { s: 13, b: pr || hot, bg: c === sel ? "#ffc53d" : down[c.id] ? "#c6281c" : pr ? "#14364f" : "#ffffffee", ink: (pr || down[c.id]) && c !== sel ? "#fff" : "#10222e", dot: pr ? "" : GROUP[c.group][1] });
    });
    if (cam.k < 15) T.forEach(function (t) {
      var e = t.e + 3.4, x = X(t.ox + e, t.oy + e), y = Y(t.ox + e, t.oy + e) + 26, o = { s: small.matches ? 12 : 16, b: 1, force: 1, bg: CSSV.blue, ink: CSSV.on }, time = local(t.utc) + " (" + zone(t.utc) + ")";
      if (!small.matches) return put(t.name + "  " + time, x, y, o);
      if (t.lat > 30) y = Y(t.ox, t.oy) - 22; // over the island, or London's would cover Kinshasa
      put(t.name, x, y, o); put(time, x, y + 18, o);
    });
  }

  /* ---------- incident banners and the replay beside the map ---------- */
  function replayLink(i, cls) { return "<a href='incidents.html#world=" + esc(i.world) + "&inc=" + esc(i.id) + "' data-replay" + (cls ? " class=" + cls : "") + ">View in replay</a>"; }
  var flags = {};
  function banners() {
    var r = clear(), put = [], box = $("banners"), want = {};
    D.incidents.forEach(function (i, n) {
      var on = live(i), id = i.world + i.id; if (!on && !(over[id] > S.clock)) return;
      want[id] = 1; var c = by[i.at], f = flags[id];
      if (!f) {
        f = flags[id] = document.createElement("div"); f.className = "flag"; f.setAttribute("role", "status");
        f.innerHTML = "<b>" + esc(i.title) + "</b><button class=who data-go='" + esc(i.at) + "'>" + esc(c.name) + "</button><p></p><i class=left><i></i></i>" + (i.replay ? replayLink(i, "btn") : "");
        box.appendChild(f); f.n = n;
      }
      f.classList.toggle("over", !on);
      text(f.children[2], on ? (i.replay ? (i.fails >= 1 ? "Everything is failing" : Math.round(i.fails * 100) + "% of requests failing") + ", until " : "Down until ") + hhmm(i.end) + " UTC" : "Fixed at " + hhmm(i.end) + " UTC");
      if (!f.h) { f.w = f.offsetWidth; f.h = f.offsetHeight; }
      f.children[3].firstChild.style.transform = "scaleX(" + (on ? (i.end - S.t) / (i.end - i.start) : 0) + ")";
      var x = X(c.wx + c.w / 2, c.wy + c.d / 2), y = Y(c.wx + c.w / 2, c.wy + c.d / 2, c.top) - 42, bx = clamp(x - f.w / 2, r.l + 8, r.r - f.w - 8), by2 = clamp(y - f.h, r.t + 8, r.b - f.h - 8);
      f.at = { x: bx, y: by2, px: x - bx, far: Math.abs(by2 - (y - f.h)) > 2 || x < bx + 12 || x > bx + f.w - 12 }; put.push(f);
    });
    for (var id in flags) if (!want[id]) { flags[id].remove(); delete flags[id]; }
    // a phone has no room over the buildings: they stack under the header instead
    if (small.matches) { var y = r.t + 8; put.sort(function (a, b) { return a.n - b.n; }).forEach(function (f) { f.style.transform = "translate(8px," + Math.round(y) + "px)"; f.classList.add("far"); y += f.offsetHeight + 6; }); return; }
    // two at once: the higher one moves up, or to the side if there is no room above
    put.sort(function (a, b) { return b.at.y - a.at.y; });
    put.forEach(function (f, n) {
      var a = f.at, y0 = a.y, hit, tries = 0, over = function (o) { return o.at.x < a.x + f.w + 6 && a.x < o.at.x + o.w + 6 && o.at.y < a.y + f.h + 6 && a.y < o.at.y + o.h + 6; };
      while ((hit = put.slice(0, n).find(over)) && tries++ < 9) {
        a.far = true; a.y = hit.at.y - f.h - 8;
        if (a.y < r.t + 8) { a.y = y0; a.x = hit.at.x + hit.w + 8; if (a.x + f.w > r.r) a.x = hit.at.x - f.w - 8; }
      }
      f.style.transform = "translate(" + Math.round(f.at.x) + "px," + Math.round(f.at.y) + "px)"; f.style.setProperty("--px", f.at.px + "px"); f.classList.toggle("far", f.at.far);
    });
  }
  // The map and the replay beside it keep one clock between them, the replay's, unless the reader takes them apart.
  // Then the map stands still, all of it, and the replay goes at its own pace.
  var wasPlaying = false, sync = true;
  function beside() { return document.body.classList.contains("replaying"); }
  function showSync() {
    document.body.classList.toggle("apart", beside() && !sync);
    document.querySelectorAll("[data-sync]").forEach(function (b) { b.setAttribute("aria-pressed", String((b.dataset.sync === "1") === sync)); });
  }
  function setSync(on, play) {
    sync = on; showSync(); if (!on) playing(false);
    var r = $("rframe").contentWindow.replay; if (r) r.joined(play); chrome();
  }
  function press() { // the map's own play button, and the space bar
    if (!beside()) return playing(!S.play); if (!sync) return setSync(true, true);
    var r = $("rframe").contentWindow.replay; if (r) r.play(!S.play);
  }
  function seekTo(t) {
    over = {}; var r = beside() && sync && $("rframe").contentWindow.replay;
    if (r && r.seek(t * 60)) return; if (r) setSync(false); // past the end of that replay: the map goes there without it
    S.t = t; chrome();
  }
  function ended(was) { D.incidents.forEach(function (i) { if (was >= i.start && was < i.end && S.t >= i.end && S.t - was < 1) over[i.world + i.id] = S.clock + 8; }); }
  window.worldMap = { // what the replay asks of the map, in minutes; it is there only while they are together
    together: function () { return beside() && sync; },
    follow: function (t, on) { var was = S.t; S.t = Math.min(t / 60, D.hours - .001); if (S.t < was) over = {}; ended(was); S.slowed = S.slow && D.incidents.some(live); if (S.play !== on) playing(on); },
    // other worlds' incidents slow the clock too, and it stops at their starts
    rate: function (t, world, most) { return !S.slow ? most : D.incidents.reduce(function (v, i) { return i.world !== world && t >= i.start * 60 && t < i.end * 60 ? Math.min(v, (i.end - i.start) * 60 / HOLD) : v; }, most); },
    next: function (t, to) { D.incidents.forEach(function (i) { var s = i.start * 60; if (s > t && s < to) to = s; }); return to; }
  };
  function shift(change) { // keep what is in the middle of the map in the middle when a panel opens or shuts
    var a = clear(), whole = !sel && cam.k * GW < (a.r - a.l) * 1.15; change(); var b = clear();
    if (whole) world(); else { var c = goal || cam; goal = { x: c.x - ((b.l + b.r) - (a.l + a.r)) / 2 / c.k, y: c.y, k: c.k }; }
  }
  function openReplay(href) {
    var f = $("rframe"), open = document.body.classList.contains("replaying"), url = new URL(href, location.href);
    if (!f.src) f.src = url.href; else f.contentWindow.location.replace(url.href);
    $("rfull").href = url.href; if (open) return;
    wasPlaying = S.play; playing(false); $("replay").inert = false; shift(function () { document.body.classList.add("replaying"); }); showSync(); $("rclose").focus({ preventScroll: true });
  }
  function closeReplay() {
    if (!document.body.classList.contains("replaying")) return;
    $("rframe").contentWindow.postMessage("pause", location.origin); $("replay").inert = true;
    shift(function () { document.body.classList.remove("replaying", "apart"); }); if (wasPlaying) playing(true); cv.focus({ preventScroll: true });
  }
  function hhmm(h) { h = mod(h, 24); var m = Math.floor(h * 60 + .01); return String(Math.floor(m / 60)).padStart(2, "0") + ":" + String(m % 60).padStart(2, "0"); }
  function local(off) { return hhmm(S.t + off); }

  /* ---------- frame ---------- */
  var last = 0, chromeAt = 0, HOLD = 30, over = {};
  function live(i) { return S.t >= i.start && S.t < i.end; }
  function frame(ms) {
    requestAnimationFrame(frame);
    if (!D || document.hidden || small.matches && ms - last < 30) return;
    var dt = Math.min(.1, (ms - last) / 1000 || 0); last = ms;
    if (S.play && !worldMap.together()) {
      var was = S.t, on = D.incidents.filter(live); S.slowed = false;
      var rate = on.reduce(function (v, i) { var m = (i.end - i.start) / HOLD; if (S.slow && m < v) { S.slowed = true; return m; } return v; }, S.speed);
      var to = S.t + dt * rate; // stop at the start of the next incident, or a short one could pass between two frames
      D.incidents.forEach(function (i) { if (i.start > S.t && i.start < to) to = i.start; });
      S.t = to < D.hours ? to : mod(to, D.hours); // mod rounds, and a start rounded down would never begin
      if (S.t >= was) ended(was);
    }
    if (S.play) { S.clock += dt; traffic(dt); } // paused is paused: boats, planes and smoke too
    if (goal) { var f = still ? 1 : 1 - Math.pow(.002, dt), n = 0; ["x", "y", "k"].forEach(function (a) { cam[a] += (goal[a] - cam[a]) * f; n += Math.abs(goal[a] - cam[a]) / (a === "k" ? .05 : .05); }); if (n < 1) goal = null; }
    draw(); if (ms - chromeAt > (worldMap.together() ? 90 : 200)) { chromeAt = ms; chrome(); }
  }
  function draw() {
    g.setTransform(dpr, 0, 0, dpr, 0, 0); g.fillStyle = CSSV.space; g.fillRect(0, 0, vw, vh); drawGlobe();
    things.forEach(function (t) {
      var l = light(t.utc); ground(t, l); drawCars(t, l); var k = cam.k;
      t.things.forEach(function (o) {
        var c = o.c, x = c ? c.wx : o.x, y = c ? c.wy : o.y, sx = X(x, y), sy = Y(x, y); if (sx < -12 * k || sx > vw + 12 * k || sy < -12 * k || sy > vh + 16 * k) return;
        if (c) building(c, l); else if (o.tree) tree(x, y, o.tree, l); else house(x, y, o.w, o.d, l, o.house);
      });
    });
    boats(); flows(); trouble(); labels(); banners();
  }
  function pickAt(mx, my) {
    for (var i = things.length - 1; i >= 0; i--) for (var j = things[i].things.length - 1; j >= 0; j--) {
      var c = things[i].things[j].c; if (!c) continue;
      var x = c.wx, y = c.wy, X2 = x + c.w, Y2 = y + c.d, z = c.top;
      poly([X(x, Y2), Y(x, Y2), X(X2, Y2), Y(X2, Y2), X(X2, y), Y(X2, y), X(X2, y), Y(X2, y, z), X(x, y), Y(x, y, z), X(x, Y2), Y(x, Y2, z)]);
      if (g.isPointInPath(mx * dpr, my * dpr)) return c;
    }
    return null;
  }

  /* ---------- camera ---------- */
  function mapRight() { return document.body.classList.contains("replaying") ? vw / 2 : vw; }
  function clear() { // the part of the screen no panel covers
    var r = { l: 0, r: mapRight(), t: $("top").getBoundingClientRect().bottom, b: $("bar").getBoundingClientRect().top }, d = $("dir").getBoundingClientRect(), c = $("card").getBoundingClientRect();
    if (vw > 1000 && d.width) r.l = d.right; if (c.width) { if (vw > 700) r.r = c.left; else r.b = Math.min(r.b, c.top); }
    return r;
  }
  function look(x, y, k, jump) { var r = clear(); k = clamp(k, .5, 46); goal = { x: x - ((r.l + r.r) / 2 - vw / 2) / k, y: y - ((r.t + r.b) / 2 - vh / 2) / k, k: k }; if (jump) { cam = goal; goal = null; } }
  function fit(list, jump) {
    var x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9, r = clear(); list.forEach(function (t) { var cx = t.x - t.y, cy = (t.x + t.y) / 2, e = t.e + 3; x0 = Math.min(x0, cx - e); x1 = Math.max(x1, cx + e); y0 = Math.min(y0, cy - e / 2 - 7); y1 = Math.max(y1, cy + e / 2 + 5); });
    look((x0 + x1) / 2, (y0 + y1) / 2, Math.min((r.r - r.l) / (x1 - x0), (r.b - r.t) / (y1 - y0)), jump);
  }
  function world(jump) { var r = clear(); look(0, 0, Math.min((r.r - r.l - 24) / GW, (r.b - r.t - 30) / (GW / 2)), jump); }
  function zoom(f, mx, my) { var k = clamp(cam.k * f, .5, 46); mx = mx == null ? vw / 2 : mx; my = my == null ? vh / 2 : my; cam.x += (mx - vw / 2) * (1 / cam.k - 1 / k); cam.y += (my - vh / 2) * (1 / cam.k - 1 / k); cam.k = k; goal = null; }
  function theme(n) {
    document.documentElement.dataset.theme = n; try { localStorage.setItem("supaverse.theme", n); } catch (e) {}
    document.querySelectorAll("#themes button").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.th === n)); });
    var c = getComputedStyle(document.documentElement); ["ink", "blue", "on", "space", "sans"].forEach(function (k) { CSSV[k] = c.getPropertyValue("--" + k).trim(); });
  }
  function size() { vw = innerWidth; vh = innerHeight; dpr = Math.min(devicePixelRatio || 1, 2); cv.width = vw * dpr; cv.height = vh * dpr; }

  /* ---------- panels ---------- */
  function money(h) { var v = h / 100; return "$" + (v >= 1e6 ? (v / 1e6).toFixed(1) + "M" : v >= 1e4 ? Math.round(v / 1e3) + "K" : v >= 1000 || v % 1 === 0 ? Math.round(v).toLocaleString("en") : v.toFixed(2)); }
  function count(v) { return v >= 1e6 ? (v / 1e6).toFixed(1) + "M" : v >= 1e4 ? Math.round(v / 1e3) + "K" : Math.round(v).toLocaleString("en"); }
  function when(h) { return DAYS[Math.floor(h / 24) % 7] + " " + hhmm(h) + " UTC"; }
  function go(id, text) { return "<button class=go data-go='" + esc(id) + "'>" + esc(text || by[id].name) + "</button>"; }
  function chart(vals) {
    var m = Math.max.apply(0, vals) || 1, p = vals.map(function (v, i) { return (i / 167 * 300).toFixed(1) + "," + (56 - v / m * 50).toFixed(1); }).join(" ");
    return "<svg viewBox='0 0 300 62' preserveAspectRatio=none role=img aria-label='Hour by hour over the week'><polygon points='0,58 " + p + " 300,58' fill='var(--tint)'/><polyline points='" + p + "' fill=none stroke='var(--blue)' stroke-width=1.5 vector-effect=non-scaling-stroke /><line id=hand y1=0 y2=62 stroke='#c6281c' stroke-width=2 vector-effect=non-scaling-stroke /></svg><div class=days>" + DAYS.map(function (d) { return "<span>" + d + "</span>"; }).join("") + "</div>";
  }
  function links(l, n) { var li = l.map(function (x) { return "<li>" + go(x.to) + " <span>" + esc(x.for) + "</span></li>"; }); return "<ul>" + li.slice(0, n).join("") + "</ul>" + (li.length > n ? "<details class=more><summary>" + (li.length - n) + " more</summary><ul>" + li.slice(n).join("") + "</ul></details>" : ""); }
  function incs(f) { return D.incidents.filter(f).map(function (i) { return "<li><button class=go data-t='" + i.start + "' data-at='" + esc(i.at) + "'>" + esc(i.title) + "</button> <span>" + when(i.start) + "</span></li>"; }).join(""); }
  function panel() {
    var c = sel, h = ""; $("card").className = c ? "" : "idle";
    if (!c) {
      var hubs = D.companies.filter(function (c) { return c.customers.length; });
      h = "<button class='x idlex' aria-label=Close>&times;</button><h2>One world, " + D.companies.length + " organisations</h2><p class=sub>Each island is a city in its own time zone. Choose a building, or a name in the directory.</p><div class=two>" +
        hubs.map(function (p) { return "<div><p class=big data-sum='" + esc(p.id) + "'></p><p>" + (p.customers[0].unit === "money" ? "attempted this hour through " : "requests this hour to ") + go(p.id) + "</p></div>"; }).join("") + "</div><div id=live></div>" +
        "<h3>Busiest right now</h3><ul id=busiest></ul><h3>Outages this week</h3><ul>" + incs(function (i) { return i.replay; }) + "</ul><p class=note><a href='incidents.html' data-replay>Open the incident replay</a><br><button class=go id=what>What is real here, and what is made up?</button></p>";
    } else {
      h = "<button class=x aria-label='Close'>&times;</button><h2>" + esc(c.name) + "</h2><p class=sub><i class=dot style='--c:" + GROUP[c.group][1] + "'></i>" + esc(c.trade) + (c.owner ? ", run by " + esc(c.owner) : "") + "</p><p class=addr>" + esc(c.address) + "</p>" + (c.party === "gateway" ? "<p class=sub>When a shopper pays by card, the shop sends the payment here. The gateway asks the card network, then tells the shop yes or no.</p>" : "") + "<p class=state id=state></p><div id=live></div>";
      if (c.volume) h += "<div class=two><div><p class=big id=vol></p><p>" + (c.unit === "money" ? "attempted this hour" : "requests this hour") + "</p></div><div><p class=big id=sales></p><p>" + (c.unit === "money" ? "sales, at about " + money(c.ticket) + " each" : "times its average hour") + "</p></div></div>" + chart(c.volume);
      if (c.customers.length) { var tot = D.sum[c.id]; h += "<div class=two><div><p class=big data-sum='" + esc(c.id) + "'></p><p>" + (c.customers[0].unit === "money" ? "attempted this hour" : "requests this hour") + "</p></div><div><p class=big>" + c.customers.length + "</p><p>customers</p></div></div>" + chart(tot); }
      h += "<h3>" + (c.party === "clinic" ? "What its staff rely on" : "What it sells") + "</h3><ul>" + c.sells.map(function (s) { return "<li class=price>" + esc(s.n) + (s.p ? "<b>" + money(s.p) + "</b>" : "") + "</li>"; }).join("") + "</ul>";
      var deal = [];
      if (c.provider) deal.push("<li>" + go(c.provider) + " <span>" + (c.takes ? "for " + esc(c.takes.join(" and ").toLowerCase()) : "a customer, but takes none of its products") + "</span></li>");
      (c.depends || []).forEach(function (d) { deal.push("<li>" + go(d.to) + " <span>" + esc(d.for) + "</span></li>"); });
      D.companies.forEach(function (o) { (o.depends || []).forEach(function (d) { if (d.to === c.id) deal.push("<li>" + go(o.id) + " <span>depends on it: " + esc(d.for) + "</span></li>"); }); });
      if (deal.length) h += "<h3>" + (c.provider ? "Runs on" : "Connected to") + "</h3><ul>" + deal.join("") + "</ul>";
      if (c.provider) h += "<p class=sub>" + (c.retries ? "Tries a failed " + (c.unit === "money" ? "payment" : "request") + " again " + (c.retries > 1 ? "up to " + c.retries + " times" : "once") + "." : "") + (c.keeps ? " Has a fallback that saves about " + Math.round(c.keeps * 100) + "% of what would be lost." : " No fallback.") + "</p>";
      if (c.buys) h += "<h3>Buys from</h3>" + links(c.buys, 6);
      if (c.buyers.length) h += "<h3>Supplies</h3>" + links(c.buyers, 5);
      if (c.customers.length) h += "<h3>Biggest customers</h3>" + links(c.customers.slice().sort(function (a, b) { return b.mean - a.mean; }).map(function (x) { return { to: x.id, for: x.trade + ", " + x.t.name }; }), 5);
      if (c.systems) h += "<h3>Systems it runs</h3><p>" + c.systems.map(esc).join(", ") + "</p>";
      var mine = incs(function (i) { return i.at === c.id; }); if (mine) h += "<h3>Outages this week</h3><ul>" + mine + "</ul>";
      if (D.incidents.some(function (i) { return i.at === c.id && i.replay; })) h += "<p><a href='incidents.html#world=" + esc(c.world) + "' data-replay>Open the incident replay</a></p>";
      h += "<p class=note>" + (c.persona ? "From the world: " + esc(c.persona.toLowerCase()) + ", its hourly volume and who it runs on. Made up for this map: line of business, name, address, products and suppliers." : "From the world: its name, systems and outages. Made up for this map: the address.") + "</p>";
    }
    $("card").innerHTML = h; $("card").scrollTop = 0; chrome();
  }
  function text(e, s) { if (e && e.textContent !== s) e.textContent = s; }
  function chrome() {
    var h = Math.floor(S.t);
    var ck = "<b>" + DAYS[Math.floor(S.t / 24)] + " " + hhmm(S.t) + "</b><span>UTC" + (!S.play ? ", paused" : S.slowed ? ", slowed" : "") + "</span>"; if ($("clock").innerHTML !== ck) $("clock").innerHTML = ck;
    if (document.activeElement !== $("seek") || S.play) $("seek").value = S.t;
    T.forEach(function (t) { var l = light(t.utc); text(t.el, local(t.utc) + " (" + zone(t.utc) + ")" + (l > .8 ? ", day" : l < .2 ? ", night" : mod(S.t + t.utc, 24) < 12 ? ", dawn" : ", dusk")); });
    document.querySelectorAll("[data-sum]").forEach(function (e) { var p = by[e.dataset.sum], v = D.sum[p.id][h]; text(e, p.customers[0].unit === "money" ? money(v) : count(v)); });
    var hand = $("hand"); if (hand) { hand.setAttribute("x1", S.t / 168 * 300); hand.setAttribute("x2", S.t / 168 * 300); }
    var live = D.incidents.filter(function (i) { return S.t >= i.start && S.t < i.end && (!sel || i.at === sel.id || i.hits === sel.id || i.hits === sel.provider); });
    var lh = live.map(function (i) { return "<div class=alert><b>" + esc(i.title) + "</b>" + esc(by[i.at].name) + ", until " + when(i.end) + ". " + (i.replay ? (i.fails >= 1 ? "Every attempt at " : "About " + Math.round(i.fails * 100) + "% of attempts at ") + esc(by[i.hits].name) + (i.fails >= 1 ? " fails." : " fail.") : "") + (i.replay ? " " + replayLink(i) : "") + "</div>"; }).join("");
    if ($("live") && $("live").dataset.k !== lh) { $("live").dataset.k = lh; $("live").innerHTML = lh; }
    if (sel) {
      var b = busy(sel); text($("state"), local(sel.t.utc) + " in " + sel.t.name + " (" + zone(sel.t.utc) + ")" + (sel.volume ? ", " + (b < .35 ? "quiet" : b < 1.2 ? "steady" : "busy") : ""));
      if (sel.volume) { var v = sel.volume[h]; text($("vol"), sel.unit === "money" ? money(v) : count(v)); text($("sales"), sel.unit === "money" ? count(v / sel.ticket) : b.toFixed(1) + "×"); }
    } else if ($("busiest")) {
      var k = D.companies.filter(function (c) { return c.volume; }).sort(function (a, b) { return busy(b) - busy(a); }).slice(0, 3).map(function (c) { return "<li>" + go(c.id) + " <span>" + esc(c.t.name) + "</span></li>"; }).join("");
      if ($("busiest").dataset.h !== String(h)) { $("busiest").dataset.h = h; $("busiest").innerHTML = k; }
    }
  }
  function directory() {
    var h = ""; T.forEach(function (t) { var l = t.cos.filter(shown).sort(function (a, b) { return a.name.localeCompare(b.name); }); if (l.length) h += "<h2>" + esc(t.name) + " <small>" + l.length + "</small></h2>" + l.map(function (c) { return "<button data-go='" + esc(c.id) + "'" + (c === sel ? " aria-current=true" : "") + "><i class=dot style='--c:" + GROUP[c.group][1] + "'></i>" + esc(c.name) + "<small>" + esc(c.trade) + ", " + esc(c.address.split(",")[0]) + "</small></button>"; }).join(""); });
    $("list").innerHTML = h || "<p>Nothing matches. Try a street, a product such as “bread”, or a trade.</p>";
  }
  function choose(id, move) {
    sel = id ? by[id] : null; related = {}; document.body.classList.remove("dir", "world"); $("mdir").setAttribute("aria-expanded", "false");
    if (sel) { related[sel.id] = 1; if (sel.provider) related[sel.provider] = 1; [sel.buys, sel.buyers, sel.depends].forEach(function (l) { (l || []).forEach(function (x) { related[x.to] = 1; }); }); sel.customers.forEach(function (c) { related[c.id] = 1; }); D.companies.forEach(function (o) { (o.depends || []).forEach(function (d) { if (d.to === sel.id) related[o.id] = 1; }); }); }
    panel(); document.querySelectorAll("#list [data-go]").forEach(function (b) { if (b.dataset.go === id) b.setAttribute("aria-current", "true"); else b.removeAttribute("aria-current"); });
    if (sel && (move || small.matches)) look(sel.wx - sel.wy + (sel.w - sel.d) / 2, (sel.wx + sel.wy + sel.w) / 2 - sel.top / 2, Math.max(cam.k, move ? (small.matches ? 13 : 16) : cam.k));
  }
  function outage(t, at) {
    var i = D.incidents.find(function (i) { return i.start === t && i.at === at; }); choose(at, true);
    if (worldMap.together() && i && i.replay) openReplay("incidents.html#world=" + i.world + "&inc=" + i.id); else seekTo(t);
  }
  function playing(p) { S.play = p; text($("play"), p ? "Pause" : "Play"); $("play").setAttribute("aria-label", p ? "Pause" : "Play"); }

  /* ---------- input ---------- */
  function wire() {
    var P = {}, moved = 0, gap = 0;
    cv.addEventListener("pointerdown", function (e) { cv.setPointerCapture(e.pointerId); P[e.pointerId] = [e.clientX, e.clientY]; if (Object.keys(P).length === 1) moved = 0; gap = 0; goal = null; });
    cv.addEventListener("pointermove", function (e) {
      var p = P[e.pointerId], ids = Object.keys(P);
      if (!p) { if (e.pointerType === "mouse") { hover = pickAt(e.clientX, e.clientY); cv.classList.toggle("hot", !!hover); } return; }
      var dx = e.clientX - p[0], dy = e.clientY - p[1]; moved += Math.abs(dx) + Math.abs(dy); P[e.pointerId] = [e.clientX, e.clientY];
      cam.x -= dx / cam.k / ids.length; cam.y -= dy / cam.k / ids.length; cv.classList.add("drag");
      if (ids.length === 2) { var a = P[ids[0]], b = P[ids[1]], d = Math.hypot(a[0] - b[0], a[1] - b[1]); if (gap) zoom(d / gap, (a[0] + b[0]) / 2, (a[1] + b[1]) / 2); gap = d; moved = 99; }
    });
    var up = function (e) { if (!P[e.pointerId]) return; delete P[e.pointerId]; gap = 0; cv.classList.remove("drag"); if (e.type === "pointerup" && moved < 8) { var c = pickAt(e.clientX, e.clientY); choose(c && c.id); } };
    cv.addEventListener("pointerup", up); cv.addEventListener("pointercancel", up); cv.addEventListener("pointerleave", function () { hover = null; });
    cv.addEventListener("wheel", function (e) { e.preventDefault(); zoom(Math.exp(-clamp(e.deltaY, -120, 120) * .0022), e.clientX, e.clientY); }, { passive: false });
    $("zin").onclick = function () { zoom(1.5); }; $("zout").onclick = function () { zoom(1 / 1.5); }; $("zfit").onclick = function () { choose(null); world(); };
    $("play").onclick = press;
    document.querySelectorAll("[data-sync]").forEach(function (b) { b.onclick = function () { setSync(b.dataset.sync === "1", $("rframe").contentWindow.replay && $("rframe").contentWindow.replay.on()); }; }); $("rejoin").onclick = function () { setSync(true, true); };
    $("seek").oninput = function () { seekTo(+this.value); };
    $("speed").onchange = function () { S.speed = +this.value; };
    $("layers").onclick = function (e) { var b = e.target.closest("button"); if (!b) return; var l = b.dataset.l; S[l] = !S[l]; b.setAttribute("aria-pressed", S[l]); };
    $("q").oninput = function () { query = this.value.trim().toLowerCase(); directory(); };
    $("groups").onclick = function (e) { var b = e.target.closest("button"); if (!b) return; filter = filter === b.dataset.g ? "" : b.dataset.g; this.querySelectorAll("button").forEach(function (x) { x.setAttribute("aria-pressed", x.dataset.g === filter); }); directory(); if (sel && filter) { var open = document.body.classList.contains("dir"); choose(null); document.body.classList.toggle("dir", open); $("mdir").setAttribute("aria-expanded", String(open)); } };
    // marks can sit closer together than a fingertip: take the nearest one
    $("marks").onclick = function (e) {
      if (!e.detail || !D.incidents.length) return; // the keyboard has already chosen a mark
      e.stopPropagation(); var r = this.getBoundingClientRect(), h = (e.clientX - r.left) / r.width * D.hours, best = D.incidents.reduce(function (a, b) { return Math.abs(b.start - h) < Math.abs(a.start - h) ? b : a; });
      if (Math.abs(best.start - h) / D.hours * r.width < 24) outage(best.start, best.at);
    };
    document.addEventListener("click", function (e) {
      var b = e.target.closest("[data-go],[data-t],[data-town],.x,#what,#bye"); if (!b) return;
      if (b.dataset.go) choose(b.dataset.go, true);
      else if (b.dataset.t) outage(+b.dataset.t, b.dataset.at);
      else if (b.dataset.town) { choose(null); fit([T[b.dataset.town]]); }
      else if (b.id === "what") $("about").showModal(); else if (b.id === "bye") $("about").close(); else { var w = !sel; choose(null); if (w) world(); }
    });
    document.addEventListener("keydown", function (e) {
      if (/INPUT|SELECT|TEXTAREA/.test(e.target.tagName) || $("about").open) return;
      var s = 60 / cam.k, k = e.key;
      if (k === " " && e.target.tagName !== "BUTTON" && e.target.tagName !== "SUMMARY") { e.preventDefault(); press(); } else if (k === "Escape") { if (sel || !document.body.classList.contains("replaying")) choose(null); else closeReplay(); } else if (k === "+" || k === "=") zoom(1.3); else if (k === "-") zoom(1 / 1.3);
      else if (e.target === cv || e.target === document.body) { if (k === "ArrowLeft") cam.x -= s; else if (k === "ArrowRight") cam.x += s; else if (k === "ArrowUp") cam.y -= s; else if (k === "ArrowDown") cam.y += s; }
    });
    addEventListener("resize", function () { size(); for (var id in flags) flags[id].h = 0; /* measure the banners again */ if (!sel) world(true); });
    var menu = $("menu"), open = function (o) { menu.hidden = !o; $("burger").setAttribute("aria-expanded", String(o)); };
    $("burger").onclick = function () { open(menu.hidden); };
    document.addEventListener("pointerdown", function (e) { if (!menu.hidden && !menu.contains(e.target) && !$("burger").contains(e.target)) open(false); });
    document.addEventListener("keydown", function (e) { if (e.key === "Escape") open(false); });
    $("themes").onclick = function (e) { var b = e.target.closest("button"); if (b) theme(b.dataset.th); };
    $("mdir").onclick = function () { open(false); this.setAttribute("aria-expanded", String(document.body.classList.toggle("dir"))); if (!sel) world(); };
    $("msum").onclick = function () { var was = document.body.classList.contains("world"); open(false); choose(null); document.body.classList.toggle("world", !was); world(); };
    $("mwhat").onclick = function () { open(false); $("about").showModal(); };
    $("slow").checked = S.slow; $("slow").onchange = function () { S.slow = this.checked; try { localStorage.setItem("supaverse.slow", S.slow ? "1" : "0"); } catch (e) {} };
    // on a wide screen the replay slides in beside the map; on a narrow one the link just opens it
    document.addEventListener("click", function (e) {
      var a = e.target.closest("a[data-replay]"); if (!a || !wide.matches || e.ctrlKey || e.metaKey || e.shiftKey) return;
      e.preventDefault(); open(false); openReplay(a.getAttribute("href"));
    });
    // the reader may have moved to another incident since it opened
    ["pointerdown", "focus", "click"].forEach(function (n) { $("rfull").addEventListener(n, function () { var r = $("rframe").contentWindow.replay; if (r) this.href = r.here(); }); });
    $("rclose").onclick = closeReplay; wide.addEventListener("change", function () { if (!wide.matches) closeReplay(); });
  }

  var saved; try { saved = localStorage.getItem("supaverse.theme"); S.slow = localStorage.getItem("supaverse.slow") !== "0"; } catch (e) {} theme(saved && document.querySelector("[data-th=" + saved + "]") ? saved : "night");
  fetch("land.json").then(function (r) { return r.json(); }).then(function (l) { LAND = l; return fetch("data/city.json"); }).then(function (r) { if (!r.ok) throw new Error("HTTP " + r.status); return r.json(); }).then(function (d) {
    D = d; GW = d.globe; C0 = d.lon0; prepare(); globe(); D.sum = {}; D.companies.forEach(function (c) { if (c.customers.length) { D.sum[c.id] = new Array(D.hours).fill(0); c.customers.forEach(function (x) { x.volume.forEach(function (v, i) { D.sum[c.id][i] += v; }); }); } });
    $("towns").innerHTML = T.map(function (t) { return "<button data-town=" + t.i + "><b>" + esc(t.name) + "</b><span></span></button>"; }).join(""); T.forEach(function (t) { t.el = $("towns").children[t.i].lastChild; });
    $("groups").innerHTML = Object.keys(GROUP).map(function (k) { return "<button data-g=" + k + " aria-pressed=false><i class=dot style='--c:" + GROUP[k][1] + "'></i>" + GROUP[k][0] + "</button>"; }).join("");
    $("marks").innerHTML = DAYS.map(function (n, i) { return "<span style='left:" + i / 7 * 100 + "%'>" + n + "</span>"; }).join("") + D.incidents.map(function (i) { var s = i.title + ", " + by[i.at].name + ", " + when(i.start); return "<button data-t=" + i.start + " data-at='" + esc(i.at) + "' style='left:" + i.start / D.hours * 100 + "%' title='" + esc(s) + "' aria-label='" + esc(s) + "'></button>"; }).join("");
    $("about").innerHTML = "<h2 id=abouth>What is real here, and what is made up?</h2><p>Nothing here is a real company. “The world” is what supaverse generates and tests against; the rest was made up, from the same seed, to draw this map.</p><p><b>From the world:</b> each organisation’s kind and size, its time zone, its volume every hour, its average sale, who it runs on, its fallback, the infrastructure companies’ systems, and the outages.</p><p><b>Made up for the map:</b> street names, addresses, generated companies’ lines of business, names, owners and products, and who buys supplies from whom. An outage does not travel along a supply link. The cities and the coastlines are real; each city stands for its time zone. Coastlines: Natural Earth, public domain.</p><p><b>Several worlds, one week.</b> The example worlds start on different Mondays. They are lined up by weekday, and each is carried on to Sunday by the same generator. Trade figures are what was attempted, before outages. “$” stands for the world’s currency, which it does not name.</p><p><b>Movement is for the eye.</b> Traffic follows how busy each company is against its own average; one car is not one sale.</p><button id=bye>Close</button>";
    size(); wire(); directory(); panel(); playing(S.play); world(true);
    for (var i = 0; i < 400; i++) traffic(.1);
    requestAnimationFrame(frame);
    window.__city = { T: T, X0: X0, Y0: Y0, moll: moll, rel: rel, look: look, world: world, X: X, Y: Y, S: S, cam: cam, D: D, choose: choose, draw: draw, by: by, pos: function (id) { var c = by[id]; return [X(c.wx + c.w / 2, c.wy + c.d / 2), Y(c.wx + c.w / 2, c.wy + c.d / 2, c.top / 2)]; } };
  }).catch(function (e) { $("card").className = ""; $("card").innerHTML = "<h2>The map did not load</h2><p class=sub>" + esc(e.message) + "</p>"; });
})();
