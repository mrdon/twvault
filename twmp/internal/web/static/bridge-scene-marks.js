// The marks a scene's beats leave on the map (bridge-scene-draw.js
// draws the rest): the avoided sector's red cross and why, a dock's
// rings and what it trades, a scan's sweep, the fog lifting where the
// plan explores, a risk's amber triangle, a loop folding back on
// itself. One builder a beat type, so a new situation is a document,
// not new drawing code.
//
// A mark is {key, anchor, label?, update(t, st, P)}: anchor is the
// sector it hangs on, label (a width and height) asks the layout for
// a clear spot to keep its words in, and update moves it to t, where
// P projects a sector (or world point) to the screen. Reasons stay on
// the map once shown (the cross, the risk, the fog note, the loop);
// actions (a trade, a scan) come and go.
(function () {
	"use strict";
	const D = () => window.TwBridgeSceneDraw;
	const Pill = (parent, fill, fs) => window.TwBridgeSceneTac.pill(parent, fill, fs);
	const PW = (text, fs) => window.TwBridgeSceneTac.pillW(text, fs);
	// pillText is a reason in a pill's words: "mines (Bob's)" reads
	// "MINES · BOB'S".
	const pillText = (s) => D().up(s).replace(/\s*\(([^)]*)\)/g, " \u00B7 $1").trim();
	const T = () => window.TwBridgeSceneTime;

	// local is the block's own clock: seconds into it, and whether it
	// has been, is, or is yet to be.
	const local = (blk, t) => ({ p: t - blk.t0, past: t >= blk.t1, before: t < blk.t0, len: blk.t1 - blk.t0 });

	// quiet is how much a reason's words fade in live: watched beside
	// the terminal for a long run, the map keeps the marks and says the
	// words only near the ship.
	function quiet(draw, st, anchor) {
		if (!st.live) return 1;
		const a = draw.lay.pos.get(anchor), p = st.ship.pt;
		if (!a) return 0;
		const d = Math.hypot(a[0] - p[0], a[1] - p[1]) / window.TwBridgeSceneLayout.SPACING;
		return T().clamp(1.6 - d);
	}

	function labelAt(m, draw, P, fallback) {
		const o = draw.offsets && draw.offsets.get(m.key);
		const p = P(m.anchor);
		const d = o ? [o.dx, o.dy] : fallback;
		// A reason whose sector the camera has left says nothing: its
		// words would hang at the edge, cut off, pointing at nothing.
		m.off = p[0] < -4 || p[1] < -4 || p[0] > draw.W + 4 || p[1] > draw.H + 4;
		return [draw.keepIn(p[0], d[0], m.label ? m.label.w : 0), p[1] + d[1]];
	}

	function avoid(draw, b, blk) {
		const { mk, set, up, textW, polyD, partD, C } = D();
		const lay = draw.lay;
		const g = mk(draw.g.under, "g", {});
		// The warning: two thin red rings, a soft pulse between them, and
		// a cross in the inner one; no glow.
		const glow = mk(g, "circle", { fill: "none", stroke: C.red, "stroke-width": 1, opacity: 0 });
		const short = mk(g, "path", { fill: "none", stroke: C.red, "stroke-width": 2, "stroke-dasharray": "5 6", opacity: 0 });
		const detour = mk(g, "path", { fill: "none", stroke: C.blue, "stroke-width": 2, "stroke-dasharray": "2 5", "stroke-linecap": "round", opacity: 0 });
		const cross = mk(draw.g.over, "g", { opacity: 0 });
		mk(cross, "circle", { r: 13, fill: "#000", stroke: C.red, "stroke-width": 2 });
		mk(cross, "path", { d: "M-6 -6 L6 6 M6 -6 L-6 6", stroke: C.red, "stroke-width": 2.5, "stroke-linecap": "round" });
		const inst = (b.instead || []).filter((s) => lay.pos.has(s));
		// No way round (no "instead"): the helper refused the course, so
		// the line in stays drawn, blocked at the cross, and says so.
		const blocked = !inst.length;
		const text = (blocked ? "COURSE REFUSED \u00B7 " : "") + pillText(b.why || "hazard");
		const lab = Pill(draw.g.labels, C.red, 12);
		const m = { key: "m" + blk.i, anchor: b.at, label: { w: PW(text, 12), h: 18 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg;
			const from = blk.at, rejoin = inst.length ? inst[inst.length - 1] : null;
			short.setAttribute("d", polyD([P(from), P(b.at), ...(rejoin ? [P(rejoin)] : [])]));
			short.setAttribute("stroke-dashoffset", (-t * 20).toFixed(1));
			const det = [from, ...inst].map(P);
			detour.setAttribute("d", partD(det, seg(L.p, 1.5, 2.4)));
			const c = P(b.at);
			if (L.before) { for (const e of [glow, short, detour, cross]) e.setAttribute("opacity", 0); lab.show(0); return; }
			const pulse = 0.5 + 0.5 * Math.sin(t * 2);
			set(glow, { cx: c[0], cy: c[1], r: 20 + 5 * pulse, opacity: (L.past ? 0.4 : seg(L.p, 0.2, 0.8) * 0.8) * (0.5 + 0.5 * pulse) });
			set(short, { opacity: blocked ? (L.past ? 0.55 : seg(L.p, 0, 0.5)) : L.past ? 0 : seg(L.p, 0, 0.5) * (1 - 0.75 * seg(L.p, 1.6, 2.2)) });
			set(detour, { opacity: L.past ? 0 : 0.9 * (1 - seg(L.p, 2.2, 2.6)) });
			const xk = L.past ? 1 : seg(L.p, 0.8, 1.2);
			const sc = 1 + 0.8 * (1 - T().ease(xk));
			set(cross, { transform: "translate(" + c[0].toFixed(1) + " " + c[1].toFixed(1) + ") scale(" + sc.toFixed(2) + ")", opacity: L.past ? 0.9 : xk });
			const q = labelAt(m, draw, P, [16, 30]);
			lab.at(text, q[0], q[1]);
			lab.show((m.off ? 0 : 1) * (L.past ? quiet(draw, st, m.anchor) * 0.9 : seg(L.p, 1.2, 1.6)));
		};
		return m;
	}

	function dock(draw, b, blk) {
		const { mk, set, up, C } = D();
		const rings = [0, 1, 2].map(() => mk(draw.g.under, "circle", { fill: "none", stroke: b.guess ? C.guess : C.orange, "stroke-width": 1.2, "stroke-dasharray": b.guess ? "3 4" : undefined, opacity: 0 }));
		let text = up(b.label || (b.t === "buy" ? "Buy" : "Trade"));
		if (b.estimate && !text.includes("~")) text = "~ " + text;
		const pop = Pill(draw.g.labels, b.guess ? C.guess : C.peach, 15);
		const est = b.estimate ? mk(draw.g.labels, "text", { class: "bsc-est", "text-anchor": "middle", "font-size": 12, fill: C.dim, opacity: 0 }, "ESTIMATE FROM AN OLD PORT REPORT") : null;
		const m = { key: "m" + blk.i, anchor: b.at };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg, ease = T().ease;
			const c = P(b.at), on = !L.before && !L.past;
			rings.forEach((r, i) => {
				const ph = (((L.p * 0.9 + i / 3) % 1) + 1) % 1;
				set(r, { cx: c[0], cy: c[1], r: 10 + ph * 40, opacity: on ? (1 - ph) * 0.9 * (1 - seg(L.p, L.len - 0.4, L.len)) : 0 });
			});
			const k = seg(L.p, 0.3, 0.8), out = 1 - seg(L.p, L.len - 0.5, L.len);
			// The words keep inside the screen: a dock at the edge
			// still says what it does.
			const w = PW(text, 15) / 2;
			const x = Math.max(w + 8, Math.min(st.W - w - 8, c[0]));
			pop.at(text, x, c[1] - 30 - 12 * ease(k), "middle");
			pop.show(on ? k * out : 0);
			if (est) set(est, { x, y: c[1] - 26 - 14 * ease(k) + 17, opacity: on ? k * out * 0.9 : 0 });
		};
		return m;
	}

	function scan(draw, b, blk) {
		const { mk, set, up, C } = D();
		// A scan in the search past the map is a quick grey pulse with no
		// words: the HUD's tag says it is searching.
		const waves = [0, 1].map(() => mk(draw.g.under, "circle", { fill: "none", stroke: b.guess ? C.guess : C.blue, "stroke-width": 1.2, opacity: 0 }));
		const text = b.guess ? "" : up(b.label || "Scan");
		const lab = Pill(draw.g.labels, C.blue, 13);
		const m = { key: "m" + blk.i, anchor: b.at };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg, c = P(b.at), on = !L.before && !L.past;
			const reach = window.TwBridgeSceneLayout.SPACING * 1.6 * st.cam.s;
			waves.forEach((w, i) => {
				const k = b.guess ? seg(L.p, i * 0.2, 0.6 + i * 0.2) : seg(L.p, 0.1 + i * 0.5, 1.3 + i * 0.5);
				set(w, { cx: c[0], cy: c[1], r: 6 + reach * k, opacity: on && k > 0 ? (1 - k) * 0.9 : 0 });
			});
			lab.at(text, c[0], c[1] + 38, "middle");
			lab.show(on && text ? seg(L.p, 0.2, 0.6) * (1 - seg(L.p, L.len - 0.4, L.len)) : 0);
		};
		return m;
	}

	function explore(draw, b, blk) {
		const { mk, set, up, textW, C } = D();
		const n = draw.nodes.get(b.at);
		// A placeholder explored in the search says nothing: a grey ring
		// lights it as the ship looks in, and stays faint.
		const guess = !!b.guess, col = guess ? C.guess : C.amber;
		const text = guess ? "" : pillText(b.label || "Unexplored: may stop here");
		const lab = Pill(draw.g.labels, C.amber, 12);
		const ring = mk(draw.g.over, "circle", { fill: "none", stroke: col, "stroke-width": 1.2, "stroke-dasharray": "4 6", opacity: 0 });
		const m = { key: "m" + blk.i, anchor: b.at, label: guess ? undefined : { w: PW(text, 12), h: 18 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg, c = P(b.at);
			set(ring, { cx: c[0], cy: c[1], r: 24 + 6 * (1 - seg(L.p, 0, 0.8)), transform: "rotate(" + (t * 30).toFixed(1) + " " + c[0].toFixed(1) + " " + c[1].toFixed(1) + ")",
				opacity: L.before ? 0 : L.past ? (guess ? 0.25 : 0.55) : seg(L.p, 0, guess ? 0.3 : 0.6) });
			// The fog thins where the plan will look: not lifted (the
			// dry run can't see in), but marked as the place to watch.
			const k = L.before ? 0 : L.past ? 1 : seg(L.p, 0.2, 1.4);
			if (n && n.cloud && !(st.live && (st.visited || []).includes(b.at))) {
				set(n.cloud, { r: (guess ? 13 : 15) + 4 * k, stroke: k > 0 ? col : "#6f7286", opacity: 1 - 0.2 * k });
				set(n.q, { opacity: 1 - 0.5 * k, fill: k > 0 ? col : "#b8bccc" });
			}
			if (guess) { lab.show(0); return; }
			const q = labelAt(m, draw, P, [18, 30]);
			lab.at(text, q[0], q[1]);
			lab.show((m.off ? 0 : 1) * (L.past ? quiet(draw, st, m.anchor) * 0.9 : seg(L.p, 1.0, 1.5)));
		};
		return m;
	}

	function risk(draw, b, blk) {
		const { mk, set, up, textW, C } = D();
		// The triangle goes round the sector's dot, so it needs no room of its own.
		const tri = mk(draw.g.over, "path", { d: "M0 -19 L17 10 L-17 10 Z", fill: "none", stroke: C.amber, "stroke-width": 2.5, "stroke-linejoin": "round", opacity: 0 });
		const glow = mk(draw.g.under, "circle", { fill: "none", stroke: C.amber, "stroke-width": 1, opacity: 0 });
		const text = pillText(b.why || b.label || "Risk");
		const lab = Pill(draw.g.labels, C.amber, 12);
		const m = { key: "m" + blk.i, anchor: b.at, label: { w: PW(text, 12), h: 18 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg, c = P(b.at);
			const k = L.before ? 0 : L.past ? 1 : seg(L.p, 0.2, 0.6);
			const s = 1 + 0.6 * (1 - k);
			const tx = "translate(" + c[0].toFixed(1) + " " + (c[1] + 1).toFixed(1) + ") scale(" + s.toFixed(2) + ")";
			set(tri, { transform: tx, opacity: k });
			set(glow, { cx: c[0], cy: c[1], r: 27, opacity: L.before ? 0 : L.past ? 0.35 : 0.7 * k });
			const q = labelAt(m, draw, P, [16, 30]);
			lab.at(text, q[0], q[1]);
			lab.show((m.off ? 0 : 1) * (L.past ? quiet(draw, st, m.anchor) * 0.9 : seg(L.p, 0.6, 1.0)));
		};
		return m;
	}

	function loop(draw, b, blk) {
		const { mk, set, up, textW, C } = D();
		const arc = mk(draw.g.over, "path", { fill: "none", stroke: C.lilac, "stroke-width": 1.8, "stroke-dasharray": "6 5", "stroke-linecap": "round", opacity: 0 });
		const head = mk(draw.g.over, "path", { d: "M0 0 L-10 -5 L-10 5 Z", fill: C.lilac, opacity: 0 });
		const text = up(b.label || "x " + blk.times + " rounds");
		const lab = Pill(draw.g.labels, C.lilac, 13);
		const count = mk(draw.g.labels, "text", { class: "bsc-count", "font-size": 11, fill: C.lilac, opacity: 0 }, "");
		const m = { key: "m" + blk.i, anchor: blk.home, label: { w: PW(text, 13), h: 19 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg;
			const a = P(blk.at), z = P(blk.home);
			if (L.before) { for (const e of [arc, head, count]) e.setAttribute("opacity", 0); lab.show(0); return; }
			// The arc bows to one side, back to where the round began; a
			// round that ends where it began is a ring over the sector.
			const dx = z[0] - a[0], dy = z[1] - a[1];
			const d = Math.hypot(dx, dy);
			const k = L.past ? 1 : seg(L.p, 0.1, 1.0);
			let at;
			if (d < 4) {
				const R = 26;
				at = (u) => [a[0] + R * Math.sin(u * 6.2), a[1] - R + R * Math.cos(u * 6.2)];
			} else {
				const bow = Math.max(50, d * 0.45), nx = -dy / d, ny = dx / d;
				const mx = (a[0] + z[0]) / 2 + nx * bow, my = (a[1] + z[1]) / 2 + ny * bow;
				at = (u) => [(1 - u) * (1 - u) * a[0] + 2 * (1 - u) * u * mx + u * u * z[0], (1 - u) * (1 - u) * a[1] + 2 * (1 - u) * u * my + u * u * z[1]];
			}
			const qx = (u) => at(u)[0], qy = (u) => at(u)[1];
			const ny = d < 4 ? -1 : dx / d;
			const pts = [];
			for (let u = 0; u <= k + 1e-6; u += 0.04) pts.push(at(u));
			arc.setAttribute("d", D().polyD(pts));
			set(arc, { "stroke-dashoffset": (t * 18).toFixed(1), opacity: L.past ? 0.5 : 0.95 });
			const u = Math.max(0.02, k), tx = qx(u), ty = qy(u), px = qx(u - 0.02), py = qy(u - 0.02);
			const ang = (Math.atan2(ty - py, tx - px) * 180) / Math.PI;
			set(head, { transform: "translate(" + tx.toFixed(1) + " " + ty.toFixed(1) + ") rotate(" + ang.toFixed(1) + ")", opacity: L.past ? 0.5 : k });
			// The words take the spot the layout found by where the round starts.
			const [lx, ly] = labelAt(m, draw, P, [qx(0.5) - a[0] + 10, qy(0.5) - a[1] + (ny > 0 ? 20 : -8)]);
			lab.at(text, lx, ly);
			lab.show((m.off ? 0 : 1) * (L.past ? quiet(draw, st, m.anchor) * 0.9 : seg(L.p, 0.5, 0.9)));
			const r = Math.max(1, Math.round(blk.times * seg(L.p, 0.6, L.len - 0.4)));
			count.textContent = L.past ? "" : "ROUND " + r + " OF " + blk.times;
			// The round count rides beside the pill, clear of the sector's own label.
			set(count, { x: lx + PW(text, 13) + 6, y: ly, opacity: L.past ? 0 : seg(L.p, 0.6, 0.9) });
		};
		return m;
	}

	// act is any other action (land, deploy, a probe): a small lavender
	// diamond on the sector and the words in a pill, which stay, dimmed,
	// since they change what's there.
	function act(draw, b, blk) {
		const { mk, set, C } = D();
		const mark = mk(draw.g.over, "path", { d: "M0 -9 L9 0 L0 9 L-9 0 Z", fill: "#000", stroke: C.lilac, "stroke-width": 1.6, opacity: 0 });
		const text = pillText(b.label || "Action");
		const lab = Pill(draw.g.labels, C.lilac, 12);
		const m = { key: "m" + blk.i, anchor: b.at, label: { w: PW(text, 12), h: 18 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg, c = P(b.at);
			const k = L.before ? 0 : L.past ? 1 : seg(L.p, 0.2, 0.7);
			set(mark, { transform: "translate(" + c[0].toFixed(1) + " " + (c[1] + 16).toFixed(1) + ") scale(" + (1 + 0.5 * (1 - k)).toFixed(2) + ")", opacity: L.past ? 0.7 : k });
			const q = labelAt(m, draw, P, [16, 30]);
			lab.at(text, q[0], q[1]);
			lab.show((m.off ? 0 : 1) * (L.before ? 0 : L.past ? quiet(draw, st, m.anchor) * 0.6 : seg(L.p, 0.5, 0.9)));
		};
		return m;
	}

	// find is the search past the map turning something up (a pair):
	// two placeholders become ports, a dashed line joins them, and the
	// pill says it is an illustration. Their labels show from then on.
	function find(draw, b, blk) {
		const { mk, set, C } = D();
		const ends = (b.path || []).filter((s) => draw.lay.pos.has(s));
		const link = mk(draw.g.over, "path", { fill: "none", stroke: C.peach, "stroke-width": 1.6, "stroke-dasharray": "4 4", opacity: 0 });
		const marks = ends.map(() => mk(draw.g.over, "path", { d: "M0 -8 L8 0 L0 8 L-8 0 Z", fill: "#000", stroke: C.blue, "stroke-width": 1.6, opacity: 0 }));
		const text = pillText("Pair found (illustrative)");
		const lab = Pill(draw.g.labels, C.peach, 12);
		const m = { key: "m" + blk.i, anchor: b.at, label: { w: PW(text, 12), h: 18 } };
		m.update = (t, st, P) => {
			const L = local(blk, t), seg = T().seg;
			const k = st.live ? 1 : L.before ? 0 : L.past ? 1 : seg(L.p, 0.2, 0.9);
			ends.forEach((s, i) => {
				const c = P(s);
				set(marks[i], { transform: "translate(" + c[0].toFixed(1) + " " + c[1].toFixed(1) + ") scale(" + (1 + 0.8 * (1 - k)).toFixed(2) + ")", opacity: k * 0.8 });
				const n = draw.nodes.get(s);
				if (n) n.lab.setAttribute("opacity", k * 0.9);
			});
			if (ends.length === 2) {
				const a = P(ends[0]), c = P(ends[1]);
				link.setAttribute("d", D().partD([a, c], k));
				set(link, { "stroke-dashoffset": (-t * 12).toFixed(1), opacity: (L.past ? 0.5 : 0.9) * k });
			}
			const q = labelAt(m, draw, P, [16, 30]);
			lab.at(text, q[0], q[1]);
			lab.show((m.off ? 0 : 1) * (L.before ? 0 : L.past ? quiet(draw, st, m.anchor) * 0.8 : seg(L.p, 0.6, 1.0)));
		};
		return m;
	}

	const BUILD = { avoid, trade: dock, buy: dock, scan, explore, risk, loop, act, find };

	function build(draw, doc, lay, tl) {
		const out = [];
		for (const blk of tl.blocks) {
			const b = blk.beat;
			if (!b) continue;
			const f = BUILD[b.t];
			if (!f) continue;
			if (b.t !== "loop" && !lay.pos.has(b.at)) continue;
			out.push(f(draw, b, blk));
		}
		return out;
	}

	window.TwBridgeSceneMarks = { build };
})();
