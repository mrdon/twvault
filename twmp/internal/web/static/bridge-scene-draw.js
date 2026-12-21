// The scene's picture (bridge-scene.js runs it): builds the SVG for a
// laid-out document once, then moves it to a moment. Everything is in
// screen pixels, projected through the camera each frame, so text
// stays one crisp size while the map zooms. The beats' own marks (the
// avoided sector's cross, a dock's rings, the fog lifting) live in
// bridge-scene-marks.js, and the tactical dressing (grid, rings,
// reticle, readouts) in bridge-scene-tactical.js. The look is a ship's
// navigational display, not a window onto space: flat colour, thin
// lines, no glows.
//
// The CSP allows no inline style, so the look is SVG attributes set
// here and classes in bridge-scene.css, as the HUD's map does.
(function () {
	"use strict";
	const NS = "http://www.w3.org/2000/svg";
	const T = () => window.TwBridgeSceneTime;
	const C = { orange: "#f93", peach: "#fc6", lilac: "#c9c", blue: "#99f", red: "#f55", amber: "#fb4", dim: "#a3927a", ink: "#f0e0c8", wire: "#3b3328", wireOn: "#6b5638", off: "#6d5c48",
		// Past the explored map (a "guess"): the same marks, greyed and dashed.
		guess: "#8d8aa3", guessWire: "#3a3946" };
	let uid = 0;

	function mk(parent, tag, attrs, text) {
		const e = document.createElementNS(NS, tag);
		for (const k in attrs) if (attrs[k] !== undefined) e.setAttribute(k, attrs[k]);
		if (text !== undefined) e.textContent = text;
		if (parent) parent.append(e);
		return e;
	}
	const set = (e, attrs) => { for (const k in attrs) e.setAttribute(k, attrs[k]); };
	const up = (s) => String(s || "").toUpperCase();
	// Antonio is narrow: about half an em a character, plus the tracking.
	const textW = (s, fs) => String(s).length * fs * 0.58 + 2;

	// polyD is an SVG path through screen points; partD cuts the line at
	// a fraction of its length (the route drawing itself in).
	const polyD = (pts) => (pts.length ? "M" + pts.map((p) => p[0].toFixed(1) + "," + p[1].toFixed(1)).join(" L") : "");
	function partD(pts, frac) {
		if (frac >= 1 || pts.length < 2) return frac <= 0 ? "" : polyD(pts);
		let total = 0;
		const L = [];
		for (let i = 1; i < pts.length; i++) { const d = Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]); L.push(d); total += d; }
		let left = total * Math.max(0, frac);
		const out = [pts[0]];
		for (let i = 1; i < pts.length; i++) {
			if (left >= L[i - 1]) { out.push(pts[i]); left -= L[i - 1]; continue; }
			const k = L[i - 1] ? left / L[i - 1] : 0;
			out.push([pts[i - 1][0] + (pts[i][0] - pts[i - 1][0]) * k, pts[i - 1][1] + (pts[i][1] - pts[i - 1][1]) * k]);
			break;
		}
		return polyD(out);
	}

	// nodeLabel is a sector's number and what's there, as glyphs: port
	// diamond and its trade letters, StarDock's star, FedSpace, planets,
	// a hazard's cross. Returns the text element and its width estimate.
	function nodeLabel(g, x, onRoute) {
		const fs = onRoute ? 16 : 13;
		// A placeholder has no number: it is no real sector. A port of the
		// illustrative pair says only that it is one.
		if (x.guess) {
			const t = mk(g, "text", { class: "bsc-lab fog", "font-size": 12, fill: C.guess }, x.port ? "\u25C6 PORT ?" : "");
			return { el: t, w: x.port ? textW("\u25C6 PORT ?", 12) : 0, h: x.port ? 12 : 0 };
		}
		const t = mk(g, "text", { class: "bsc-lab" + (onRoute ? " on" : "") + (x.fog ? " fog" : ""), "font-size": fs });
		let chars = String(x.s);
		mk(t, "tspan", {}, String(x.s));
		const glyph = (s, fill) => { mk(t, "tspan", { fill, dx: 3 }, s); chars += " " + s; };
		if (x.stardock) glyph("STARDOCK", C.orange);
		else if (x.port) glyph(onRoute ? "\u25C6 " + up(x.port) : "\u25C6", C.blue);
		if (x.fed) glyph("\u25C7", C.blue);
		if (x.planets > 0) glyph("\u25D2", C.lilac);
		if (x.hazard) glyph("\u2715", C.red);
		return { el: t, w: textW(chars, fs), h: fs };
	}

	// stardock is the station's own icon, so it reads at a glance: a hub
	// in a ring with four spokes, in the carrot of the route.
	function stardock(g) {
		mk(g, "circle", { r: 10, fill: "#000", stroke: C.orange, "stroke-width": 1.6 });
		mk(g, "circle", { r: 3.5, fill: C.orange });
		for (let i = 0; i < 4; i++) {
			const a = (i * Math.PI) / 2 + Math.PI / 4;
			mk(g, "line", { x1: Math.cos(a) * 5, y1: Math.sin(a) * 5, x2: Math.cos(a) * 14, y2: Math.sin(a) * 14, stroke: C.orange, "stroke-width": 1.6 });
		}
	}

	class Draw {
		constructor(svg) {
			this.svg = svg;
			this.id = "bsc" + ++uid;
		}

		// build makes the elements for a document; marks come from
		// bridge-scene-marks.js, one set per beat.
		build(doc, lay, tl) {
			const svg = this.svg, id = this.id;
			svg.replaceChildren();
			this.doc = doc; this.lay = lay; this.tl = tl;
			this.g = {};
			for (const k of ["stars", "grid", "links", "plan", "trail", "under", "nodes", "over", "reticle", "ship", "labels", "hud"]) this.g[k] = mk(svg, "g", { class: "bsc-" + k });
			this.stars = [];
			for (let i = 0; i < 35; i++) {
				const r = Math.abs((Math.sin(i * 91.7) * 43758.5453) % 1), q = Math.abs((Math.sin(i * 12.9) * 9631.77) % 1);
				this.stars.push({ u: r, v: q, z: 0.3 + ((i * 37) % 10) / 10, el: mk(this.g.stars, "circle", { fill: "#fff" }) });
			}
			const onRoute = new Set(lay.route);
			for (const b of doc.beats || []) if (b.at) onRoute.add(b.at);
			onRoute.add(lay.here);
			this.onRoute = onRoute;
			const routeEdge = new Set();
			for (let i = 1; i < lay.route.length; i++) { const a = lay.route[i - 1], b = lay.route[i]; routeEdge.add(a < b ? a + ":" + b : b + ":" + a); }
			this.links = lay.edges.map(([a, b]) => {
				const on = routeEdge.has(a < b ? a + ":" + b : b + ":" + a);
				const fog = (lay.nodes.get(a) || {}).fog || (lay.nodes.get(b) || {}).fog;
				const guess = (lay.nodes.get(a) || {}).guess || (lay.nodes.get(b) || {}).guess;
				const l = { a, b, on, el: mk(this.g.links, "line", { stroke: guess ? C.guessWire : on ? C.wireOn : C.wire, "stroke-width": on && !guess ? 2 : 1.5, "stroke-dasharray": guess ? "2 6" : fog ? "3 5" : undefined }) };
				// A one-way warp carries a small arrowhead midway, pointing the way it goes.
				const ow = lay.oneway || new Set();
				if (ow.has(a + ">" + b) || ow.has(b + ">" + a)) {
					l.dir = ow.has(a + ">" + b) ? [a, b] : [b, a];
					l.arrow = mk(this.g.links, "path", { d: "M5 0 L-4 -4 L-4 4 Z", fill: on ? C.orange : "#8a7650" });
				}
				return l;
			});
			this.plan = mk(this.g.plan, "path", { fill: "none", stroke: C.orange, "stroke-width": 2, "stroke-linejoin": "round", "stroke-linecap": "round", "stroke-dasharray": "6 4", opacity: 0.7 });
			this.trail = mk(this.g.trail, "path", { fill: "none", stroke: C.peach, "stroke-width": 3, "stroke-linejoin": "round", "stroke-linecap": "round", opacity: 0.9 });
			// The plan and the trail past the explored map: dashed and grey,
			// an illustration of the search, not a course anyone knows.
			this.planGuess = mk(this.g.plan, "path", { fill: "none", stroke: C.guess, "stroke-width": 1.6, "stroke-dasharray": "3 5", opacity: 0.6 });
			this.trailGuess = mk(this.g.trail, "path", { fill: "none", stroke: C.guess, "stroke-width": 2.4, "stroke-linecap": "round", "stroke-dasharray": "6 5", opacity: 0.9 });
			const isGuess = (s) => (lay.nodes.get(s) || {}).guess;
			this.routeGuess = lay.route.map((s, i) => i > 0 && (isGuess(s) || isGuess(lay.route[i - 1])));
			this.nodes = new Map();
			for (const [s, x] of lay.nodes) {
				const on = onRoute.has(s);
				const g = mk(this.g.nodes, "g", {});
				const n = { s, x, on, g, routeIdx: Math.max(0, lay.route.indexOf(s)) };
				// Fog is a dotted, unlit circle with a question mark: the sensors
				// have nothing there.
				if (x.fog) n.cloud = mk(g, "circle", { r: x.guess ? 13 : 15, fill: x.guess ? "#0c0c12" : "#11131c", stroke: x.guess ? C.guessWire : "#6f7286", "stroke-width": 1.2, "stroke-dasharray": x.guess ? "2 3" : "1.5 3.5" });
				if (x.stardock) stardock(g);
				else if (x.fed) n.ring = mk(g, "circle", { r: 11, fill: "none", stroke: C.blue, "stroke-width": 1, "stroke-dasharray": "2 3" });
				// Fog and StarDock have no dot: their own marks are the sector.
				n.dot = mk(g, "circle", { r: x.fog || x.stardock ? 0 : on ? 6 : 3.5, fill: x.hazard ? C.red : on ? C.orange : C.off });
				if (x.fog && !x.stardock) n.q = mk(g, "text", { class: "bsc-q", "text-anchor": "middle", "font-size": x.guess ? 13 : 15, fill: x.guess ? C.guess : "#b8bccc" }, "?");
				n.base = x.guess ? 0.75 : 1; // a placeholder stays dimmer than the known map
				const lab = nodeLabel(this.g.labels, x, on);
				n.lab = lab.el; n.labW = lab.w; n.labH = lab.h;
				this.nodes.set(s, n);
			}
			this.marks = window.TwBridgeSceneMarks.build(this, doc, lay, tl);
			this.ship = mk(this.g.ship, "g", {});
			mk(this.ship, "circle", { r: 12, fill: "none", stroke: C.lilac, "stroke-width": 1, opacity: 0.6 });
			mk(this.ship, "path", { d: "M14 0 L-9 -9 L-4 0 L-9 9 Z", fill: C.lilac, stroke: "#000", "stroke-width": 1.5, "stroke-linejoin": "round" });
			this.tac = new window.TwBridgeSceneTac(this, doc);
			this.offsets = null;
		}

		// place lays the labels out for a W x H screen at the overview's
		// camera (bridge-scene-layout.js placeLabels).
		place(W, H) {
			const cam = T().fit(this.lay, null, W, H, null);
			const P = this.projector(cam, W, H);
			const labels = [], dots = [], segs = [];
			for (const n of this.nodes.values()) { const p = P(n.s); dots.push([p[0], p[1], n.on ? 9 : 5]); }
			for (const l of this.links) { const a = P(l.a), b = P(l.b); segs.push([a[0], a[1], b[0], b[1]]); }
			const ordered = [...this.nodes.values()].sort((a, b) => (b.on - a.on) || a.routeIdx - b.routeIdx);
			for (const n of ordered.filter((n) => n.on)) { const p = P(n.s); labels.push({ key: "n" + n.s, x: p[0], y: p[1], w: n.labW, h: n.labH, r: n.x.fog ? 16 : 8 }); }
			for (const m of this.marks) if (m.label) { const p = P(m.anchor); labels.push({ key: m.key, x: p[0], y: p[1], w: m.label.w, h: m.label.h, r: 12 }); }
			for (const n of ordered.filter((n) => !n.on)) { const p = P(n.s); labels.push({ key: "n" + n.s, x: p[0], y: p[1], w: n.labW, h: n.labH, r: n.x.fog ? 16 : 5 }); }
			this.offsets = window.TwBridgeSceneLayout.placeLabels(labels, dots, segs, W, H);
			this.W = W; this.H = H;
			this.tac.place(W, H);
		}

		// keepIn is a label's x, flipped to its anchor's other side when
		// the camera has pushed it off an edge of the screen.
		keepIn(px, dx, w) {
			const x = px + dx;
			if (x + w > this.W - 4 && dx >= 0) return Math.max(4, px - Math.abs(dx) - w + 4);
			if (x < 4 && dx < 0) return Math.min(this.W - w - 4, px + 10);
			return x;
		}

		projector(cam, W, H) {
			return (s) => {
				const p = typeof s === "number" ? this.lay.pos.get(s) : s;
				return [(p[0] - cam.x) * cam.s + W / 2, (p[1] - cam.y) * cam.s + H / 2];
			};
		}

		// frame draws one moment. st: {t, cam, ship, W, H, planFrac,
		// live, turns, total, tag, block, endK}.
		frame(st) {
			const { W, H, t } = st;
			const P = this.projector(st.cam, W, H);
			this.P = P;
			const seg = T().seg;
			this.drawStars(st);
			for (const l of this.links) {
				const a = P(l.a), b = P(l.b);
				const op = st.live ? 1 : seg(t, 0.2, 1.2);
				set(l.el, { x1: a[0], y1: a[1], x2: b[0], y2: b[1], opacity: op });
				if (l.arrow) {
					const p = P(l.dir[0]), q = P(l.dir[1]), ang = (Math.atan2(q[1] - p[1], q[0] - p[0]) * 180) / Math.PI;
					set(l.arrow, { transform: "translate(" + ((p[0] + q[0]) / 2).toFixed(1) + " " + ((p[1] + q[1]) / 2).toFixed(1) + ") rotate(" + ang.toFixed(1) + ")", opacity: op });
				}
			}
			const route = this.lay.route.map(P);
			this.drawPlan(route, st.planFrac);
			this.trail.setAttribute("d", st.ship.trail.filter((l) => !l.guess).map((line) => polyD(line.map(P))).join(" "));
			this.trailGuess.setAttribute("d", st.ship.trail.filter((l) => l.guess).map((line) => polyD(line.map(P))).join(" "));
			this.trailGuess.setAttribute("stroke-dashoffset", (-t * 14).toFixed(1));
			const visited = new Set(st.visited || []);
			for (const n of this.nodes.values()) {
				const p = P(n.s);
				const appear = st.live ? 1 : n.on ? seg(t, 0.12 * n.routeIdx, 0.12 * n.routeIdx + 0.5) : seg(t, 0.3, 1.3);
				n.g.setAttribute("transform", "translate(" + p[0].toFixed(1) + " " + p[1].toFixed(1) + ")");
				n.g.setAttribute("opacity", appear * (n.on ? 1 : 0.8) * n.base);
				// A fog sector the run has reached is fog no longer.
				if (n.q) { const seen = st.live && visited.has(n.s); set(n.q, { y: 5, opacity: seen ? 0 : 1 }); set(n.cloud, { opacity: seen ? 0.25 : 1 }); }
				const lit = n.on && visited.has(n.s);
				if (!n.x.fog && !n.x.hazard && !n.x.stardock) set(n.dot, { r: n.on ? (lit ? 7 : 6) : 3.5, fill: n.on ? (lit ? C.peach : C.orange) : C.off });
				const o = this.offsets && this.offsets.get("n" + n.s);
				const x = this.keepIn(p[0], o ? o.dx : 10, n.labW);
				set(n.lab, { x, y: p[1] + (o ? o.dy : -8), opacity: appear * (n.on ? 1 : 0.75) });
			}
			for (const m of this.marks) m.update(t, st, P);
			this.tac.frame(st, P);
			this.drawShip(st, P);
		}

		// drawPlan draws the planned route in as frac goes 0..1: solid
		// orange where the map is known, grey dashes past it.
		drawPlan(route, frac) {
			const n = route.length - 1;
			let known = "", guess = "";
			for (let i = 1; i <= n; i++) {
				const k = Math.max(0, Math.min(1, frac * n - (i - 1)));
				if (k <= 0) break;
				const piece = partD([route[i - 1], route[i]], k);
				if (this.routeGuess[i]) guess += piece; else known += piece;
			}
			this.plan.setAttribute("d", known);
			this.planGuess.setAttribute("d", guess);
		}

		// drawStars: few, faint, drifting slowly the one way. Stars that
		// streaked on a jump pulled the eye from the route (the player's
		// feedback), so they never stretch, whatever the ship does.
		drawStars(st) {
			const { W, H, t } = st;
			for (const s of this.stars) {
				const x = (((s.u * W - t * 3 * s.z) % W) + W) % W, y = s.v * H;
				set(s.el, { cx: x.toFixed(1), cy: y.toFixed(1), r: 0.5 + s.z * 0.5, opacity: 0.08 + s.z * 0.1 });
			}
		}

		drawShip(st, P) {
			const sh = st.ship, p = P(sh.pt);
			const k = st.live ? 1 : T().seg(st.t, 1.0, 1.6);
			set(this.ship, { transform: "translate(" + p[0].toFixed(1) + " " + p[1].toFixed(1) + ") rotate(" + sh.ang.toFixed(1) + ")", opacity: k });
		}
	}

	Draw.mk = mk;
	Draw.set = set;
	Draw.up = up;
	Draw.textW = textW;
	Draw.polyD = polyD;
	Draw.partD = partD;
	Draw.C = C;
	window.TwBridgeSceneDraw = Draw;
})();
