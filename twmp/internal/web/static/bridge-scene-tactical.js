// The scene's tactical dressing (bridge-scene-draw.js draws the map):
// what makes the viewscreen read as a ship's navigational display and
// not a window onto space. A faint grid that pans with the map, range
// rings round the ship, now and then a slow sensor sweep, corner
// brackets on the frame, a reticle that locks onto the sector the plan
// is busy with, and LCARS readout pills (sector, course, turns, ETA)
// in place of loose text. Flat colour and thin lines; everything eased
// and slow, nothing that flashes.
(function () {
	"use strict";
	const D = () => window.TwBridgeSceneDraw;
	const T = () => window.TwBridgeSceneTime;
	const SP = () => window.TwBridgeSceneLayout.SPACING;

	// pillW is a pill's width for its words: Antonio's capitals with the
	// pills' tracking, plus the rounded ends.
	const pillW = (text, fs) => String(text).length * fs * 0.6 + fs + 6;

	// pill is an LCARS label: a rounded bar of colour with the words in
	// black on it. at(text, x, base, anchor) puts its baseline at base.
	function pill(parent, fill, fs, cls) {
		const { mk, set } = D();
		const g = mk(parent, "g", { class: "bsc-pill " + (cls || ""), opacity: 0 });
		const rect = mk(g, "rect", { fill, height: fs + 6, rx: (fs + 6) / 2 });
		const text = mk(g, "text", { "font-size": fs, fill: "#000" }, "");
		let last = "";
		return {
			g, fs,
			w: (s) => pillW(s, fs),
			at(s, x, base, anchor) {
				const w = pillW(s, fs), h = fs + 6;
				const x0 = anchor === "middle" ? x - w / 2 : anchor === "end" ? x - w : x;
				if (s !== last) { text.textContent = s; last = s; }
				set(rect, { x: x0, y: base - fs * 0.86 - 3, width: w });
				set(text, { x: x0 + h / 2, y: base });
			},
			show(k) { g.setAttribute("opacity", k); },
		};
	}

	// readout is a block of the top band: a coloured cap with its name
	// and the value in colour beside it ("SECTOR | 1203").
	function readout(parent, color, name) {
		const { mk, set } = D();
		const g = mk(parent, "g", {});
		const cap = mk(g, "rect", { height: 16, rx: 8, fill: color });
		const lab = mk(g, "text", { class: "bsc-rlab", "font-size": 10, fill: "#000" }, name);
		const val = mk(g, "text", { class: "bsc-rval", "font-size": 14, fill: color }, "");
		const capW = name.length * 10 * 0.62 + 16;
		return {
			// at returns the x after the block, for the next one.
			at(v, x, y) {
				if (!v) { g.setAttribute("opacity", 0); return x; }
				g.setAttribute("opacity", 1);
				set(cap, { x, y, width: capW });
				set(lab, { x: x + 8, y: y + 12 });
				val.textContent = v;
				set(val, { x: x + capW + 5, y: y + 13 });
				return x + capW + 5 + String(v).length * 14 * 0.55 + 14;
			},
		};
	}

	class Tac {
		constructor(draw, doc) {
			const { mk, up, C } = D();
			this.draw = draw;
			this.doc = doc;
			const g = draw.g;
			this.grid = mk(g.grid, "path", { fill: "none", stroke: C.blue, "stroke-width": 0.6, opacity: 0.09 });
			this.rings = [1, 2, 3].map((i) => mk(g.grid, "circle", { fill: "none", stroke: C.blue, "stroke-width": 0.8, opacity: 0.16 - i * 0.03 }));
			this.ticks = mk(g.grid, "circle", { fill: "none", stroke: C.blue, "stroke-width": 4, "stroke-dasharray": "1 11", opacity: 0.1 });
			this.sweep = mk(g.grid, "path", { fill: C.blue, opacity: 0 });
			this.sweepLine = mk(g.grid, "line", { stroke: C.blue, "stroke-width": 1, opacity: 0 });
			// The reticle: four bracket corners and a slow dashed ring.
			this.ret = mk(g.reticle, "g", { opacity: 0 });
			this.retCorners = [0, 1, 2, 3].map(() => mk(this.ret, "path", { fill: "none", "stroke-width": 2, "stroke-linecap": "square" }));
			this.retRing = mk(this.ret, "circle", { fill: "none", "stroke-width": 1, "stroke-dasharray": "6 5" });
			this.dest = mk(g.reticle, "g", {});
			this.destRing = mk(this.dest, "circle", { r: 17, fill: "none", stroke: C.lilac, "stroke-width": 1.2, "stroke-dasharray": "3 4" });
			this.destTicks = [0, 1, 2, 3].map(() => mk(this.dest, "line", { stroke: C.lilac, "stroke-width": 1.5 }));
			// The frame: corner brackets and a ruler along the foot.
			// A dark band under the readouts, so the map slides beneath them.
			this.band = mk(g.hud, "rect", { x: 0, y: 0, height: 58, fill: "#000", opacity: 0.72 });
			this.frameEls = [0, 1, 2, 3].map(() => mk(g.hud, "path", { fill: "none", stroke: C.peach, "stroke-width": 2, opacity: 0.7 }));
			this.ruler = mk(g.hud, "path", { fill: "none", stroke: C.peach, "stroke-width": 1, opacity: 0.3 });
			this.title = pill(g.hud, C.peach, 13, "bsc-ptitle");
			this.titleText = up(doc.title || (doc.kind === "move" ? "Course" : "Plan"));
			this.tag = pill(g.hud, C.lilac, 11);
			this.reads = { sector: readout(g.hud, C.orange, "SECTOR"), course: readout(g.hud, C.blue, "COURSE"),
				turns: readout(g.hud, C.lilac, "TURNS"), eta: readout(g.hud, C.peach, "ETA") };
			// How the plan ends sets the summary's colour: done orange,
			// stopped amber, failed red; a dry run cut short (no kind) dim.
			const end = (doc.beats || []).find((b) => b.t === "end") || {};
			const endFill = { done: C.orange, stopped: C.amber, failed: C.red }[end.kind] || C.dim;
			this.sum = pill(g.hud, endFill, 15, "bsc-psum");
			this.note = mk(g.hud, "text", { class: "bsc-note", "font-size": 12, fill: C.amber, opacity: 0 }, "");
		}

		place(W, H) { this.W = W; this.H = H; this.band.setAttribute("width", W); }

		frame(st, P) {
			this.drawGrid(st);
			this.drawRings(st, P);
			this.drawReticle(st, P);
			this.drawFrame(st);
			this.drawReadouts(st);
		}

		// drawGrid: world-fixed lines a sector-spacing apart, so the grid
		// pans and zooms with the map like a chart under it.
		drawGrid(st) {
			const { W, H, cam } = st, g = SP() * (cam.s < 0.5 ? 2 : 1), s = cam.s;
			const x0 = cam.x - W / 2 / s, x1 = cam.x + W / 2 / s, y0 = cam.y - H / 2 / s, y1 = cam.y + H / 2 / s;
			let d = "";
			for (let x = Math.ceil(x0 / g) * g; x <= x1; x += g) { const X = ((x - cam.x) * s + W / 2).toFixed(1); d += "M" + X + ",0 V" + H; }
			for (let y = Math.ceil(y0 / g) * g; y <= y1; y += g) { const Y = ((y - cam.y) * s + H / 2).toFixed(1); d += "M0," + Y + " H" + W; }
			this.grid.setAttribute("d", d);
		}

		// drawRings: range rings round the ship a warp apart, and every
		// fourteen seconds or so a slow sweep round them.
		drawRings(st, P) {
			const { set } = D(), p = P(st.ship.pt), r = SP() * st.cam.s;
			this.rings.forEach((c, i) => set(c, { cx: p[0], cy: p[1], r: r * (i + 1) }));
			set(this.ticks, { cx: p[0], cy: p[1], r: r * 3 + 4 });
			const t = st.t, period = 14, ph = ((t % period) + period) % period;
			const on = T().clamp(Math.min(ph / 1.5, (7 - ph) / 1.5)); // up for about seven seconds of fourteen
			const a = (t * 50 * Math.PI) / 180, R = r * 3, span = 0.35;
			const pt = (k) => [p[0] + Math.cos(a - k) * R, p[1] + Math.sin(a - k) * R];
			const [ax, ay] = pt(0), [bx, by] = pt(span);
			set(this.sweep, { d: "M" + p[0].toFixed(1) + "," + p[1].toFixed(1) + " L" + bx.toFixed(1) + "," + by.toFixed(1) +
				" A" + R.toFixed(1) + "," + R.toFixed(1) + " 0 0 1 " + ax.toFixed(1) + "," + ay.toFixed(1) + " Z", opacity: on * 0.035 });
			set(this.sweepLine, { x1: p[0], y1: p[1], x2: ax, y2: ay, opacity: on * 0.35 });
		}

		// target is the sector the plan is busy with at t, and the colour
		// of its business; the reticle closes on it as the block starts.
		target(st) {
			const { C } = D();
			if (st.live || !st.block) return null;
			const b = st.block, beat = b.beat || {};
			const col = { avoid: C.red, risk: C.amber, act: C.lilac, explore: C.amber, scan: C.blue, trade: C.peach, buy: C.peach, loop: C.lilac, find: C.peach };
			if (beat.guess && b.kind !== "find") Object.keys(col).forEach((k) => { col[k] = C.guess; });
			if (b.kind === "move" && b.path && b.path.length) return { s: b.path[b.path.length - 1], col: beat.guess ? C.guess : C.orange, t0: b.t0 };
			if (beat.at && col[b.kind]) return { s: beat.at, col: col[b.kind], t0: b.t0 };
			return null;
		}

		drawReticle(st, P) {
			const { set } = D(), tm = T();
			const tg = this.target(st);
			if (!tg || !this.draw.lay.pos.has(tg.s)) set(this.ret, { opacity: 0 });
			else {
				const p = P(tg.s), k = tm.ease(tm.seg(st.t, tg.t0, tg.t0 + 0.7));
				const h = 15 + 22 * (1 - k), L = 7;
				[[-1, -1], [1, -1], [1, 1], [-1, 1]].forEach(([sx, sy], i) => {
					const x = p[0] + sx * h, y = p[1] + sy * h;
					set(this.retCorners[i], { d: "M" + (x - sx * L) + "," + y + " L" + x + "," + y + " L" + x + "," + (y - sy * L), stroke: tg.col });
				});
				set(this.retRing, { cx: p[0], cy: p[1], r: h + 6, stroke: tg.col, opacity: 0.5,
					transform: "rotate(" + (st.t * 24).toFixed(1) + " " + p[0].toFixed(1) + " " + p[1].toFixed(1) + ")" });
				set(this.ret, { opacity: k });
			}
			// The destination keeps its own slow ring the whole way.
			const r = this.draw.lay.route, dest = r.length > 1 ? r[r.length - 1] === r[0] ? this.far(r) : r[r.length - 1] : 0;
			if (!dest) { set(this.dest, { opacity: 0 }); return; }
			const p = P(dest);
			set(this.dest, { opacity: st.live ? 0.9 : tm.seg(st.t, 1.2, 1.8) * 0.9,
				transform: "translate(" + p[0].toFixed(1) + " " + p[1].toFixed(1) + ") rotate(" + (-st.t * 15).toFixed(1) + ")" });
			this.destTicks.forEach((l, i) => { const a = (i * Math.PI) / 2; set(l, { x1: Math.cos(a) * 20, y1: Math.sin(a) * 20, x2: Math.cos(a) * 26, y2: Math.sin(a) * 26 }); });
		}

		// far is a round trip's turning point: its farthest sector out.
		far(route) {
			const pos = this.draw.lay.pos, h = pos.get(route[0]);
			let best = route[0], d = -1;
			for (const s of route) { const p = pos.get(s); const e = Math.hypot(p[0] - h[0], p[1] - h[1]); if (e > d) { d = e; best = s; } }
			return best;
		}

		drawFrame(st) {
			const { set } = D(), { W, H } = st, L = 18, m = 6;
			[[m, m, 1, 1], [W - m, m, -1, 1], [W - m, H - m, -1, -1], [m, H - m, 1, -1]].forEach(([x, y, sx, sy], i) =>
				set(this.frameEls[i], { d: "M" + x + "," + (y + sy * L) + " L" + x + "," + y + " L" + (x + sx * L) + "," + y }));
			let d = "";
			for (let x = 40, i = 0; x < W - 40; x += 12, i++) d += "M" + x + "," + (H - m) + " v" + (i % 5 ? -4 : -8);
			this.ruler.setAttribute("d", d);
		}

		// drawReadouts: the title pill and the mode's tag on top, then the
		// numbers as LCARS readout blocks; at the end, the summary.
		drawReadouts(st) {
			const { set, up } = D(), tm = T(), W = this.W;
			const tag = st.tag || "";
			const tagW = this.tag.w(tag);
			const room = Math.max(4, Math.floor((W - 44 - tagW - 30) / (13 * 0.6)));
			const title = this.titleText.length > room ? this.titleText.slice(0, room - 1) + "\u2026" : this.titleText;
			this.title.at(title, 16, 26, "start");
			this.title.show(1);
			this.tag.at(tag, W - 16, 25, "end");
			this.tag.show(tag ? 1 : 0);
			const sh = st.ship, r = this.draw.lay.route;
			// A round trip's course names where it turns, not where it ends.
			const from = this.draw.lay.here, to = r.length > 1 ? (r[r.length - 1] === r[0] ? this.far(r) : r[r.length - 1]) : 0;
			let x = 16;
			// A placeholder past the explored map has no number to show.
			const num = (s) => (s < 0 ? "?" : String(s));
			x = this.reads.sector.at(num(sh.sector || from), x, 38);
			x = this.reads.course.at(to && to !== from ? num(from) + " \u2192 " + num(to) : to ? num(from) + " \u21BA" : "", x, 38);
			if (x < W - 120) x = this.reads.turns.at(st.total ? st.turns + "/" + st.total : "", x, 38);
			else this.reads.turns.at("", 0, 0);
			if (x < W - 80) this.reads.eta.at(st.total && !st.live ? Math.max(0, st.total - st.turns) + " T" : "", x, 38);
			else this.reads.eta.at("", 0, 0);
			const k = st.endK || 0;
			const end = (this.doc.beats || []).find((b) => b.t === "end");
			const text = up((end ? end.label : "Plan complete") + (st.total ? " \u00B7 " + st.total + " turns" : ""));
			const note = this.doc.unknown ? up("Can't predict: " + this.doc.unknown) : "";
			const base = this.H - (note ? 40 : 24) + (1 - tm.ease(k)) * 10;
			this.sum.at(text, 16, base, "start");
			this.sum.show(k);
			this.note.textContent = note;
			set(this.note, { x: 24, y: base + 19, opacity: k });
		}
	}

	Tac.pill = pill;
	Tac.pillW = pillW;
	window.TwBridgeSceneTac = Tac;
})();
