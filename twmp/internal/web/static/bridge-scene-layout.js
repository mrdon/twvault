// Where a scene's sectors go on the viewscreen (bridge-scene.js draws
// them). The scene document carries no coordinates (docs/bridge.md,
// "Scene interfaces"): the browser lays the world out itself, rings out
// from "here" along the warps, then lets the springs settle so warps
// read as lines and sectors don't sit on each other. Everything is
// deterministic, so the same document lays out the same way every
// time it arrives (Views come many times a second; a map that jumped
// would be unwatchable).
(function () {
	"use strict";

	const SPACING = 100; // world units between neighbours
	const ITER = 260; // relaxation steps: enough to settle 60 sectors

	// hash is a small string hash (FNV-1a), for the seeded jitter.
	function hash(s) {
		let h = 2166136261;
		for (let i = 0; i < s.length; i++) { h ^= s.charCodeAt(i); h = Math.imul(h, 16777619); }
		return h >>> 0;
	}
	// rand is a seeded generator (mulberry32): the same id, the same map.
	function rand(seed) {
		let a = seed || 1;
		return () => {
			a = (a + 0x6d2b79f5) | 0;
			let t = Math.imul(a ^ (a >>> 15), 1 | a);
			t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
			return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
		};
	}

	// routeOf is the sectors the plan flies through, in order, for the
	// orientation (the route reads left to right where it can).
	function routeOf(doc) {
		const out = [];
		for (const b of doc.beats || []) if (b.t === "move" && Array.isArray(b.path)) for (const s of b.path) if (out[out.length - 1] !== s) out.push(s);
		return out;
	}

	// sectorsOf is every sector the document names, with the world's
	// facts where it has them: a beat can name a sector the world left
	// out, and it must still have a place.
	function sectorsOf(doc) {
		const w = doc.world || {};
		const m = new Map();
		for (const x of w.sectors || []) m.set(x.s, x);
		// A placeholder past the explored map is a negative number ("guess").
		const add = (s) => { if (typeof s === "number" && s !== 0 && !m.has(s)) m.set(s, { s, explored: false }); };
		add(doc.here);
		for (const [a, b] of w.warps || []) { add(a); add(b); }
		for (const b of doc.beats || []) {
			add(b.at);
			for (const s of b.path || []) add(s);
			for (const s of b.instead || []) add(s);
		}
		return m;
	}

	// edgesOf is the warps without direction or repeats, plus each move
	// path's hops (a path may use a warp the world didn't list).
	function edgesOf(doc, nodes) {
		const seen = new Set(), out = [];
		const add = (a, b) => {
			if (a === b || !nodes.has(a) || !nodes.has(b)) return;
			const k = a < b ? a + ":" + b : b + ":" + a;
			if (seen.has(k)) return;
			seen.add(k);
			out.push([a, b]);
		};
		for (const [a, b] of (doc.world && doc.world.warps) || []) add(a, b);
		for (const b of doc.beats || []) {
			const p = b.path || [];
			for (let i = 1; i < p.length; i++) add(p[i - 1], p[i]);
			const q = b.instead || [];
			for (let i = 1; i < q.length; i++) add(q[i - 1], q[i]);
		}
		return out;
	}

	// onewayOf is the warps that go only one way, as "a>b": the
	// document lists a two-way warp both ways (docs/bridge.md), so a
	// pair listed once is one way. The layout ignores direction; the
	// drawing marks it.
	function onewayOf(doc) {
		const dir = new Set(((doc.world && doc.world.warps) || []).map(([a, b]) => a + ">" + b));
		const out = new Set();
		for (const k of dir) { const [a, b] = k.split(">"); if (!dir.has(b + ">" + a)) out.add(k); }
		return out;
	}

	// rings places each sector by its warp distance from here: a ring
	// a hop, each sector's children sharing its slice of the circle in
	// proportion to how many sectors lie past them (as the HUD's map
	// does), so a busy branch gets room.
	function rings(here, nodes, adj, rnd) {
		const parent = new Map([[here, null]]), depth = new Map([[here, 0]]), order = [here];
		for (let i = 0; i < order.length; i++) {
			const u = order[i];
			for (const v of [...(adj.get(u) || [])].sort((a, b) => a - b)) {
				if (depth.has(v)) continue;
				depth.set(v, depth.get(u) + 1);
				parent.set(v, u);
				order.push(v);
			}
		}
		const kids = new Map();
		for (const [v, p] of parent) if (p !== null) { if (!kids.has(p)) kids.set(p, []); kids.get(p).push(v); }
		const size = new Map();
		for (let i = order.length - 1; i >= 0; i--) {
			const u = order[i];
			size.set(u, 1 + (kids.get(u) || []).reduce((n, k) => n + size.get(k), 0));
		}
		const pos = new Map([[here, [0, 0]]]);
		const spread = (u, a0, a1) => {
			const ks = kids.get(u) || [];
			const total = ks.reduce((n, k) => n + size.get(k), 0);
			let a = a0;
			for (const k of ks) {
				const w = ((a1 - a0) * size.get(k)) / total;
				const mid = a + w / 2, r = depth.get(k) * SPACING;
				pos.set(k, [Math.cos(mid) * r, Math.sin(mid) * r]);
				spread(k, a, a + w);
				a += w;
			}
		};
		const turn = rnd() * Math.PI * 2;
		spread(here, turn, turn + Math.PI * 2);
		// Sectors no warp reaches go on an outer ring, spaced out.
		const far = (Math.max(0, ...depth.values()) + 1) * SPACING;
		let i = 0;
		for (const s of [...nodes.keys()].sort((a, b) => a - b)) {
			if (pos.has(s)) continue;
			const a = turn + 2.4 * i++;
			pos.set(s, [Math.cos(a) * far, Math.sin(a) * far]);
		}
		return pos;
	}

	// relax lets warps pull like springs and sectors push apart, with
	// here pinned at the centre.
	function relax(here, pos, edges) {
		const keys = [...pos.keys()];
		for (let it = 0; it < ITER; it++) {
			const cool = 1 - it / ITER;
			const f = new Map(keys.map((k) => [k, [0, 0]]));
			for (let i = 0; i < keys.length; i++) {
				const a = pos.get(keys[i]);
				for (let j = i + 1; j < keys.length; j++) {
					const b = pos.get(keys[j]);
					let dx = a[0] - b[0], dy = a[1] - b[1];
					let d2 = dx * dx + dy * dy;
					if (d2 < 1) { dx = 1; dy = 0; d2 = 1; }
					const d = Math.sqrt(d2);
					const push = (SPACING * SPACING * 0.9) / d2;
					const fi = f.get(keys[i]), fj = f.get(keys[j]);
					fi[0] += (dx / d) * push; fi[1] += (dy / d) * push;
					fj[0] -= (dx / d) * push; fj[1] -= (dy / d) * push;
				}
			}
			for (const [u, v] of edges) {
				const a = pos.get(u), b = pos.get(v);
				const dx = b[0] - a[0], dy = b[1] - a[1];
				const d = Math.max(1, Math.hypot(dx, dy));
				const pull = (d - SPACING) * 0.08;
				f.get(u)[0] += (dx / d) * pull; f.get(u)[1] += (dy / d) * pull;
				f.get(v)[0] -= (dx / d) * pull; f.get(v)[1] -= (dy / d) * pull;
			}
			for (const k of keys) {
				if (k === here) continue;
				const p = pos.get(k), d = f.get(k);
				d[1] -= p[1] * 0.006; // a pull toward one line: the screen is wide
				const m = Math.hypot(d[0], d[1]), cap = 12 * cool + 0.5;
				const s = m > cap ? cap / m : 1;
				p[0] += d[0] * s; p[1] += d[1] * s;
			}
		}
	}

	// orient turns the map so the route runs left to right: the
	// viewscreen is wide, and a journey reads best the way text does.
	function orient(here, pos, route) {
		// The route's farthest point from here, not its last: a round
		// trip ends where it began.
		let end = null;
		for (const s of route) { const p = pos.get(s); if (p && (!end || Math.hypot(p[0], p[1]) > Math.hypot(end[0], end[1]))) end = p; }
		let dir;
		if (end && Math.hypot(end[0], end[1]) > SPACING * 0.5) dir = Math.atan2(end[1], end[0]);
		else {
			// No route out (a loop home, or no move): the long axis of
			// the whole map, by its second moments.
			let sxx = 0, syy = 0, sxy = 0;
			for (const [x, y] of pos.values()) { sxx += x * x; syy += y * y; sxy += x * y; }
			dir = 0.5 * Math.atan2(2 * sxy, sxx - syy);
		}
		const c = Math.cos(-dir), s = Math.sin(-dir);
		for (const p of pos.values()) { const [x, y] = p; p[0] = x * c - y * s; p[1] = x * s + y * c; }
		// Keep the farthest-out sector's side of the route below, so
		// the same shape doesn't flip between documents for no reason.
		const route2 = route.slice(1, -1).map((s) => pos.get(s)[1]);
		const bias = route2.reduce((a, y) => a + y, 0);
		if (bias < 0) for (const p of pos.values()) p[1] = -p[1];
	}

	// layout is the world placed: {nodes, pos, edges, route, bbox}.
	function layout(doc) {
		const nodes = sectorsOf(doc);
		const edges = edgesOf(doc, nodes);
		const adj = new Map();
		for (const [a, b] of edges) {
			if (!adj.has(a)) adj.set(a, new Set());
			if (!adj.has(b)) adj.set(b, new Set());
			adj.get(a).add(b);
			adj.get(b).add(a);
		}
		const here = nodes.has(doc.here) ? doc.here : nodes.keys().next().value;
		const rnd = rand(hash(String(doc.id || "") + ":" + here));
		const pos = rings(here, nodes, adj, rnd);
		relax(here, pos, edges);
		const route = routeOf(doc);
		orient(here, pos, route);
		return { nodes, pos, edges, adj, route, here, oneway: onewayOf(doc), bbox: bboxOf([...pos.values()]) };
	}

	function bboxOf(pts) {
		const b = { x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity };
		for (const [x, y] of pts) { b.x0 = Math.min(b.x0, x); b.y0 = Math.min(b.y0, y); b.x1 = Math.max(b.x1, x); b.y1 = Math.max(b.y1, y); }
		return b;
	}

	// addNode places a sector the run reached off the predicted path:
	// one warp out from where it came, away from the crowd.
	function addNode(lay, from, s) {
		if (lay.pos.has(s)) return;
		const p = lay.pos.get(from) || [0, 0];
		let best = null;
		for (let k = 0; k < 12; k++) {
			const a = (k / 12) * Math.PI * 2;
			const q = [p[0] + Math.cos(a) * SPACING, p[1] + Math.sin(a) * SPACING];
			let near = Infinity;
			for (const o of lay.pos.values()) near = Math.min(near, Math.hypot(o[0] - q[0], o[1] - q[1]));
			if (!best || near > best[1]) best = [q, near];
		}
		lay.pos.set(s, best[0]);
		lay.nodes.set(s, { s, explored: true });
		lay.edges.push([from, s]);
		lay.bbox = bboxOf([...lay.pos.values()]);
	}

	// placeLabels picks, for each label, the spot around its anchor
	// that hits the fewest other labels, dots and warps. Boxes are
	// estimated (an Antonio digit about .5em wide), in screen pixels at
	// the overview's camera: zooming in only spreads them further apart.
	// labels: [{key, x, y, w, h, r}], dots: [[x, y, r]], segs: [[x1,y1,x2,y2]].
	function placeLabels(labels, dots, segs, W, H) {
		const DIRS = [[1, -1], [1, 1], [-1, -1], [-1, 1], [0, -1], [0, 1], [1, 0], [-1, 0]];
		const taken = [];
		const hitBox = (a, b) => a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1;
		const segHits = (b, s) => {
			// Sample along the segment: a cheap, good-enough test.
			for (let k = 0.1; k < 0.95; k += 0.1) {
				const x = s[0] + (s[2] - s[0]) * k, y = s[1] + (s[3] - s[1]) * k;
				if (x > b.x0 && x < b.x1 && y > b.y0 && y < b.y1) return true;
			}
			return false;
		};
		const out = new Map();
		for (const L of labels) {
			let best = null;
			for (let i = 0; i < DIRS.length; i++) {
				const [dx, dy] = DIRS[i];
				const gap = L.r + 3;
				const x0 = dx > 0 ? L.x + gap : dx < 0 ? L.x - gap - L.w : L.x - L.w / 2;
				const y0 = dy < 0 ? L.y - gap - L.h : dy > 0 ? L.y + gap : L.y - L.h / 2;
				const b = { x0, y0, x1: x0 + L.w, y1: y0 + L.h };
				let cost = i * 0.05; // prefer the first spots: up-right reads as "this one's"
				for (const t of taken) if (hitBox(b, t)) cost += 10;
				for (const d of dots) if (d[0] + d[2] > b.x0 && d[0] - d[2] < b.x1 && d[1] + d[2] > b.y0 && d[1] - d[2] < b.y1) cost += 6;
				for (const s of segs) if (segHits(b, s)) cost += 1.5;
				if (b.x0 < 2 || b.y0 < 2 || b.x1 > W - 2 || b.y1 > H - 2) cost += 25; // worse than a collision: it would be cut off
				if (!best || cost < best.cost) best = { cost, b };
			}
			taken.push(best.b);
			out.set(L.key, { dx: best.b.x0 - L.x, dy: best.b.y1 - L.y - L.h * 0.22 });
		}
		return out;
	}

	window.TwBridgeSceneLayout = { layout, addNode, placeLabels, bboxOf, SPACING };
})();
